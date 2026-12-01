package vault

import (
	"context"
	"fmt"
	"image"
	"os"

	"umbela-server/internal/ai"
	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/crypto"
	"umbela-server/internal/db"
	imageproc "umbela-server/internal/image"
	"umbela-server/internal/models"
	"umbela-server/internal/search"
	"umbela-server/internal/storage"

	"github.com/uptrace/bun"
)

// Photos are decoded at this size at most for the models. They work on smaller
// pictures anyway; this keeps enough detail to crop each face.
const aiMaxSide = 1920

// RunAIWorker runs the models over the photos until ctx is cancelled. The
// vault must be set up before.
func (v *Vault) RunAIWorker(ctx context.Context) error {
	worker := &ai.Worker{DB: v.db, Open: v.openPhoto, Search: v.searchEngine}
	return worker.Run(ctx)
}

// AddModel opens the database and registers a user model.
func (v *Vault) AddModel(ctx context.Context, m *models.AIModel, confirm ai.Confirm) error {
	return v.withDB(func(database *bun.DB) error {
		return ai.Add(ctx, database, m, confirm)
	})
}

// ResetFaceModels opens the database and goes back to the bundled face models.
func (v *Vault) ResetFaceModels(ctx context.Context, confirm ai.Confirm) (reset bool, err error) {
	err = v.withDB(func(database *bun.DB) error {
		reset, err = ai.ResetFaces(ctx, database, confirm)
		return err
	})
	return reset, err
}

// withDB runs f with the database open, for commands without a server.
func (v *Vault) withDB(f func(*bun.DB) error) error {
	database, err := db.InitDB(v.path, v.config.DEK)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(database); err != nil {
			fmt.Printf("closing vault: %v\n", err)
		}
	}()
	return f(database)
}

// ListModels returns the user models and which ones are in use.
func (v *Vault) ListModels(ctx context.Context) ([]*pb.AIModelSummary, error) {
	found, err := storage.NewAIRepository(v.db).Models(ctx,
		models.ModelFaceDetection, models.ModelFaceEmbedding, models.ModelSearch,
		models.ModelDetection, models.ModelClassification,
	)
	if err != nil {
		return nil, err
	}
	summaries := make([]*pb.AIModelSummary, 0, len(found))
	for _, m := range found {
		summaries = append(summaries, &pb.AIModelSummary{
			Id:     m.ID,
			Name:   m.Name,
			Type:   string(m.Type),
			Active: m.IsDefault || m.Enabled,
		})
	}
	return summaries, nil
}

// SetModel selects a search model, or turns a detection or classification model
// on or off. Face models are only replaced from the command line.
func (v *Vault) SetModel(ctx context.Context, t models.ModelType, id string, active bool) ([]*pb.AIModelSummary, error) {
	repo := storage.NewAIRepository(v.db)
	var found bool
	var err error
	switch t {
	case models.ModelSearch:
		found, err = repo.Select(ctx, t, id)
	case models.ModelDetection, models.ModelClassification:
		found, err = repo.SetEnabled(ctx, t, id, active)
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrModelNotFound
	}
	return v.ListModels(ctx)
}

// modelResults returns what the models that are on saw in a photo.
func (v *Vault) modelResults(ctx context.Context, photoID string) ([]*pb.ModelResults, error) {
	repo := storage.NewAIRepository(v.db)
	found, err := repo.Models(ctx, models.ModelDetection, models.ModelClassification)
	if err != nil {
		return nil, err
	}
	var results []*pb.ModelResults
	for _, m := range found {
		if !m.Enabled {
			continue
		}
		result, processed, err := repo.Result(ctx, photoID, m.Hash)
		if err != nil {
			return nil, err
		}
		out := &pb.ModelResults{ModelName: m.Name, Type: string(m.Type), Pending: !processed}
		for _, d := range result.Detections {
			out.Detections = append(out.Detections, &pb.Detection{
				Label:      d.Label,
				Confidence: float32(d.Confidence),
				MinX:       float32(d.BBoxMinX),
				MinY:       float32(d.BBoxMinY),
				MaxX:       float32(d.BBoxMaxX),
				MaxY:       float32(d.BBoxMaxY),
			})
		}
		for _, c := range result.Classifications {
			out.Classifications = append(out.Classifications, &pb.Classification{
				Label:      c.Label,
				Confidence: float32(c.Confidence),
			})
		}
		results = append(results, out)
	}
	return results, nil
}

// openPhoto decrypts and decodes a photo.
func (v *Vault) openPhoto(photo *models.Photo) (image.Image, error) {
	encrypted, err := os.ReadFile(photo.FilePath)
	if err != nil {
		return nil, fmt.Errorf("reading photo: %w", err)
	}
	plain, err := crypto.DecryptGCM(encrypted, v.config.DEK)
	if err != nil {
		return nil, fmt.Errorf("decrypting photo: %w", err)
	}
	defer crypto.CleanBytes(plain)

	return imageproc.Decode(plain, aiMaxSide)
}

// searchEngine returns the engine shared by the worker and the searches. It
// changes when another search model is selected.
func (v *Vault) searchEngine(ctx context.Context) (*search.Engine, error) {
	model, err := ai.SelectSearch(ctx, v.db)
	if err != nil {
		return nil, err
	}
	var hash string
	if model != nil {
		hash = model.Hash
	}

	v.searchMu.Lock()
	defer v.searchMu.Unlock()
	if v.search != nil && v.searchModel == hash {
		return v.search, nil
	}
	engine, err := ai.LoadSearch(model)
	if err != nil {
		return nil, err
	}
	if v.search != nil {
		v.search.Close()
	}
	v.search, v.searchModel = engine, hash
	return v.search, nil
}

func (v *Vault) closeSearchEngine() {
	v.searchMu.Lock()
	defer v.searchMu.Unlock()
	if v.search != nil {
		v.search.Close()
		v.search = nil
	}
}
