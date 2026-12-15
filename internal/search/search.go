//go:build ai

package search

import (
	"cmp"
	"context"
	"slices"

	"umbela-server/internal/faces"
	"umbela-server/internal/storage"
)

const batchSize = 1000

// Hit is a photo and how close it is to the sentence.
type Hit struct {
	PhotoID string
	Score   float32
}

// Find returns the limit photos closest to the sentence, best first, among
// those where every one of personIDs appears.
func Find(ctx context.Context, engine *Engine, repo *storage.SearchRepository, query string, personIDs []string, limit int) ([]Hit, error) {
	target, err := engine.EncodeText(query)
	if err != nil {
		return nil, err
	}

	var best []Hit
	after := ""
	for {
		vectors, err := repo.Vectors(ctx, engine.ID, personIDs, after, batchSize)
		if err != nil {
			return nil, err
		}
		for _, v := range vectors {
			vector, err := faces.DecodeEmbedding(v.Vector)
			if err != nil {
				continue
			}
			best = append(best, Hit{v.PhotoID, faces.Similarity(target, vector)})
		}
		slices.SortStableFunc(best, func(a, b Hit) int { return cmp.Compare(b.Score, a.Score) })
		best = best[:min(len(best), limit)]

		if len(vectors) < batchSize {
			return best, nil
		}
		after = vectors[len(vectors)-1].PhotoID
	}
}
