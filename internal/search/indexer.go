//go:build ai

package search

import (
	"context"
	"image"

	"umbela-server/internal/faces"
	"umbela-server/internal/models"
	"umbela-server/internal/storage"
)

// Indexer saves the vector of photos, one at a time.
type Indexer struct {
	engine *Engine
	repo   *storage.SearchRepository
}

// NewIndexer shares the engine with the searches.
func NewIndexer(engine *Engine, repo *storage.SearchRepository) *Indexer {
	return &Indexer{engine: engine, repo: repo}
}

// Process saves the vector of a photo. A nil img is a photo that could not be
// read: it is saved without a vector so it is not retried forever.
func (x *Indexer) Process(ctx context.Context, photoID string, img image.Image) error {
	result := &models.PhotoVector{PhotoID: photoID, ModelHash: x.engine.ID}
	if img != nil {
		vector, err := x.engine.EncodeImage(img)
		if err != nil {
			return err
		}
		result.Vector = faces.EncodeEmbedding(vector)
	}
	return x.repo.SaveVector(ctx, result)
}

func (x *Indexer) Finish(context.Context) error { return nil }

// Close unloads the engine; it loads again if somebody still uses it.
func (x *Indexer) Close() {
	x.engine.Close()
}
