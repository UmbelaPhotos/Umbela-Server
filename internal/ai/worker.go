package ai

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"time"

	"umbela-server/internal/faces"
	"umbela-server/internal/models"
	"umbela-server/internal/search"
	"umbela-server/internal/storage"

	"github.com/uptrace/bun"
)

const (
	batchSize = 20
	idle      = 30 * time.Second
)

// processor runs one model over photos, one at a time.
type processor interface {
	Process(ctx context.Context, photoID string, img image.Image) error
	// Finish is called when no photo is left after processing some.
	Finish(ctx context.Context) error
	Close()
}

// task is an entry of the queue: some work and the model that does it.
type task struct {
	name    string
	model   string // changes when another model is selected
	pending func(ctx context.Context, limit int) ([]*models.Photo, error)
	load    func() (processor, error)
}

type loaded struct {
	processor
	model  string
	worked bool
}

// Worker runs every background task in a single goroutine.
type Worker struct {
	DB *bun.DB
	// Open decrypts and decodes a photo.
	Open func(*models.Photo) (image.Image, error)
	// Search returns the search engine, shared with the search requests.
	Search func(context.Context) (*search.Engine, error)

	loaded map[string]*loaded // by task name
	failed map[string]string  // task name -> model that failed
}

// Run processes the pending photos until ctx is cancelled, also those added
// while it runs. A task whose model fails is reported and set aside until
// another model is selected. It only returns an error when the database fails.
func (w *Worker) Run(ctx context.Context) error {
	w.loaded, w.failed = map[string]*loaded{}, map[string]string{}
	defer func() {
		for _, p := range w.loaded {
			p.Close()
		}
	}()

	// People split by earlier scans (or by older thresholds) are joined first.
	if selection, err := SelectFaces(ctx, w.DB); err == nil {
		_ = faces.MergeSimilarPeople(ctx, storage.NewFaceRepository(w.DB), selection.Thresholds().Match)
	}

	for ctx.Err() == nil {
		busy, err := w.step(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		if !busy {
			select {
			case <-ctx.Done():
			case <-time.After(idle):
			}
		}
	}
	return nil
}

// queue lists the tasks by priority, with the models selected right now.
func (w *Worker) queue(ctx context.Context) ([]task, error) {
	selection, err := SelectFaces(ctx, w.DB)
	if err != nil {
		return nil, err
	}
	ids := selection.IDs()
	faceRepo := storage.NewFaceRepository(w.DB)

	tasks := []task{{
		name:    "Face recognition",
		model:   strings.Join(ids, "/"),
		pending: faceRepo.PendingPhotos,
		load: func() (processor, error) {
			engine, err := selection.Load()
			if err != nil {
				return nil, err
			}
			return faces.NewScanner(engine, faceRepo, ids), nil
		},
	}}

	engine, err := w.Search(ctx)
	if err != nil {
		if w.failed["Search"] != err.Error() {
			fmt.Printf("Search is off: %v\n", err)
			w.failed["Search"] = err.Error()
		}
	} else {
		searchRepo := storage.NewSearchRepository(w.DB)
		tasks = append(tasks, task{
			name:  "Search",
			model: engine.ID,
			pending: func(ctx context.Context, limit int) ([]*models.Photo, error) {
				return searchRepo.PendingPhotos(ctx, engine.ID, limit)
			},
			load: func() (processor, error) {
				return search.NewIndexer(engine, searchRepo), nil
			},
		})
	}

	repo := storage.NewAIRepository(w.DB)
	labelers, err := repo.Models(ctx, models.ModelDetection, models.ModelClassification)
	if err != nil {
		return nil, err
	}
	for _, m := range labelers {
		tasks = append(tasks, task{
			name:  fmt.Sprintf("Model %q", m.Name),
			model: m.Hash,
			pending: func(ctx context.Context, limit int) ([]*models.Photo, error) {
				return repo.PendingPhotos(ctx, m.Hash, limit)
			},
			load: func() (processor, error) {
				l, err := loadLabeler(m, repo)
				if err != nil {
					return nil, err
				}
				return l, nil
			},
		})
	}
	return tasks, nil
}

// step processes one batch of the first task with pending photos. It reports
// whether there may be more work.
func (w *Worker) step(ctx context.Context) (bool, error) {
	tasks, err := w.queue(ctx)
	if err != nil {
		return false, err
	}
	for _, t := range tasks {
		if model, ok := w.failed[t.name]; ok && model == t.model {
			continue
		}
		pending, err := t.pending(ctx, batchSize)
		if err != nil {
			return false, err
		}
		p := w.loaded[t.name]
		if len(pending) == 0 {
			if p != nil && p.worked && p.model == t.model {
				p.worked = false
				_ = p.Finish(ctx)
			}
			continue
		}
		err = w.process(ctx, t, pending)
		if errors.Is(err, storage.ErrFaceModelsChanged) {
			// The next step loads the new models.
			w.loaded[t.name].Close()
			delete(w.loaded, t.name)
			return true, nil
		}
		if err != nil && ctx.Err() == nil {
			fmt.Printf("%s is off: %v\n", t.name, err)
			w.failed[t.name] = t.model
		}
		return true, nil
	}
	return false, nil
}

func (w *Worker) process(ctx context.Context, t task, photos []*models.Photo) error {
	p := w.loaded[t.name]
	if p == nil || p.model != t.model {
		if p != nil {
			p.Close()
			delete(w.loaded, t.name)
		}
		created, err := t.load()
		if err != nil {
			return err
		}
		p = &loaded{processor: created, model: t.model}
		w.loaded[t.name] = p
	}

	for _, photo := range photos {
		if ctx.Err() != nil {
			return nil
		}
		img, err := w.Open(photo)
		if err != nil {
			img = nil
		}
		if err := p.Process(ctx, photo.ID, img); err != nil {
			return err
		}
		p.worked = true
	}
	return nil
}
