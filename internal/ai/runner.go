//go:build ai

package ai

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"

	"umbela-server/internal/faces"
	"umbela-server/internal/models"
	"umbela-server/internal/search"
	"umbela-server/internal/storage"

	"github.com/uptrace/bun"
)

const batchSize = 20

// processor runs one model over photos, one at a time.
type processor interface {
	Process(ctx context.Context, photoID string, img image.Image) error
	// Finish is called when no photo is left after processing some.
	Finish(ctx context.Context) error
	Close()
}

// Task is a model and the photos it has not seen yet.
type Task struct {
	Name  string
	Model string // changes when another model is selected

	pending func(ctx context.Context, limit int) ([]*models.Photo, error)
	load    func() (processor, error)
}

type loaded struct {
	processor
	model  string
	worked bool
}

// Runner runs the models over the photos.
type Runner struct {
	DB *bun.DB
	// Open decrypts and decodes a photo.
	Open func(*models.Photo) (image.Image, error)
	// Search returns the search engine, shared with the search requests.
	Search func(context.Context) (*search.Engine, error)

	loaded    map[string]*loaded // by task name
	searchOff string             // last reason the search engine is off
}

// Start prepares the runner and joins similar people.
func (r *Runner) Start(ctx context.Context) {
	r.loaded = map[string]*loaded{}
	if selection, err := SelectFaces(ctx, r.DB); err == nil {
		_ = faces.MergeSimilarPeople(ctx, storage.NewFaceRepository(r.DB), selection.Thresholds().Match)
	}
}

// Close frees the models.
func (r *Runner) Close() {
	for name, p := range r.loaded {
		p.Close()
		delete(r.loaded, name)
	}
}

// Tasks lists the models by priority.
func (r *Runner) Tasks(ctx context.Context) ([]Task, error) {
	selection, err := SelectFaces(ctx, r.DB)
	if err != nil {
		return nil, err
	}
	ids := selection.IDs()
	faceRepo := storage.NewFaceRepository(r.DB)

	tasks := []Task{{
		Name:    "Face recognition",
		Model:   strings.Join(ids, "/"),
		pending: faceRepo.PendingPhotos,
		load: func() (processor, error) {
			engine, err := selection.Load()
			if err != nil {
				return nil, err
			}
			return faces.NewScanner(engine, faceRepo, ids), nil
		},
	}}

	engine, err := r.Search(ctx)
	if err != nil {
		if r.searchOff != err.Error() {
			fmt.Printf("Search is off: %v\n", err)
			r.searchOff = err.Error()
		}
	} else {
		searchRepo := storage.NewSearchRepository(r.DB)
		tasks = append(tasks, Task{
			Name:  "Search",
			Model: engine.ID,
			pending: func(ctx context.Context, limit int) ([]*models.Photo, error) {
				return searchRepo.PendingPhotos(ctx, engine.ID, limit)
			},
			load: func() (processor, error) {
				return search.NewIndexer(engine, searchRepo), nil
			},
		})
	}

	repo := storage.NewAIRepository(r.DB)
	labelers, err := repo.Models(ctx, models.ModelDetection, models.ModelClassification)
	if err != nil {
		return nil, err
	}
	for _, m := range labelers {
		tasks = append(tasks, Task{
			Name:  fmt.Sprintf("Model %q", m.Name),
			Model: m.Hash,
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

// Step processes one batch and reports whether there was any photo.
func (r *Runner) Step(ctx context.Context, t Task) (bool, error) {
	pending, err := t.pending(ctx, batchSize)
	if err != nil {
		return false, err
	}
	p := r.loaded[t.Name]
	if len(pending) == 0 {
		if p != nil && p.worked && p.model == t.Model {
			p.worked = false
			_ = p.Finish(ctx)
		}
		return false, nil
	}

	err = r.process(ctx, t, pending)
	if errors.Is(err, storage.ErrFaceModelsChanged) {
		// The next step loads the new models.
		r.loaded[t.Name].Close()
		delete(r.loaded, t.Name)
		return true, nil
	}
	return true, err
}

func (r *Runner) process(ctx context.Context, t Task, photos []*models.Photo) error {
	p := r.loaded[t.Name]
	if p == nil || p.model != t.Model {
		if p != nil {
			p.Close()
			delete(r.loaded, t.Name)
		}
		created, err := t.load()
		if err != nil {
			return err
		}
		p = &loaded{processor: created, model: t.Model}
		r.loaded[t.Name] = p
	}

	for _, photo := range photos {
		if ctx.Err() != nil {
			return nil
		}
		img, err := r.Open(photo)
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
