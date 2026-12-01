package faces

import (
	"cmp"
	"context"
	"errors"
	"image"
	"math"
	"sort"
	"uuid"

	"umbela-server/internal/models"
	"umbela-server/internal/storage"
)

const (
	// A face joins an existing person when it is at least this similar to the
	// person's centroid. It is the value SFace recommends to tell if two faces
	// are the same person; a stricter one split people between photos taken
	// with different light, age or angle.
	faceMatchThreshold = SuggestThreshold

	// Two people whose centroids are at least this similar are merged into
	// one. Centroids average many faces, so they are less noisy than a single
	// face, but a merge cannot be undone, hence a bit above the match value.
	personMergeThreshold = 0.363
)

// person is a group of faces of the same individual, as kept in memory.
type person struct {
	id       string
	name     string
	centroid []float32
	samples  int
}

func loadPeople(ctx context.Context, repo *storage.FaceRepository) ([]*person, error) {
	stored, err := repo.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	people := make([]*person, 0, len(stored))
	for _, f := range stored {
		emb, err := DecodeEmbedding(f.Embedding)
		if err != nil || len(emb) == 0 {
			continue
		}
		people = append(people, &person{id: f.ID, name: f.PersonName, centroid: emb, samples: f.Samples})
	}
	return people, nil
}

// scanPhoto detects the faces of a photo and decides which person each one is.
// It does not touch the database or the in-memory people: it returns what has
// to be saved.
func scanPhoto(engine *Engine, people []*person, photoID string, img image.Image) (storage.ScanResult, error) {
	var result storage.ScanResult

	found, err := engine.Analyze(img)
	if err != nil {
		return result, err
	}

	bounds := img.Bounds()
	w, h := float64(bounds.Dx()), float64(bounds.Dy())

	// A person cannot appear twice in the same photo, so once a face took a
	// person, the next faces have to look for somebody else.
	taken := map[string]bool{}
	for _, f := range found {
		match, sim := bestPerson(people, f.Embedding, taken)

		var personID string
		if match != nil && sim >= cmp.Or(engine.thresholds.Match, faceMatchThreshold) {
			personID = match.id
			taken[personID] = true
			result.UpdatedPeople = append(result.UpdatedPeople, &models.Face{
				ID:        match.id,
				Embedding: EncodeEmbedding(Merge(match.centroid, match.samples, f.Embedding)),
				Samples:   match.samples + 1,
			})
		} else {
			personID = uuid.NewV7().String()
			result.NewPeople = append(result.NewPeople, &models.Face{
				ID:        personID,
				Embedding: EncodeEmbedding(f.Embedding),
				Samples:   1,
			})
		}

		result.Links = append(result.Links, &models.PhotoFace{
			PhotoID:    photoID,
			FaceID:     personID,
			BBoxMinX:   float64(clamp01(f.Box.X1 / float32(w))),
			BBoxMinY:   float64(clamp01(f.Box.Y1 / float32(h))),
			BBoxMaxX:   float64(clamp01(f.Box.X2 / float32(w))),
			BBoxMaxY:   float64(clamp01(f.Box.Y2 / float32(h))),
			Confidence: float64(f.Score),
			Embedding:  EncodeEmbedding(f.Embedding),
		})
	}
	return result, nil
}

// bestPerson returns the most similar person that is not in skip.
func bestPerson(people []*person, emb []float32, skip map[string]bool) (*person, float32) {
	var best *person
	var bestSim float32 = -2
	for _, p := range people {
		if skip[p.id] {
			continue
		}
		if s := Similarity(p.centroid, emb); s > bestSim {
			best, bestSim = p, s
		}
	}
	return best, bestSim
}

// applyToPeople brings the in-memory people up to date with a saved scan.
func applyToPeople(people []*person, r storage.ScanResult) []*person {
	for _, u := range r.UpdatedPeople {
		emb, err := DecodeEmbedding(u.Embedding)
		if err != nil {
			continue
		}
		for _, p := range people {
			if p.id == u.ID {
				p.centroid, p.samples = emb, u.Samples
				break
			}
		}
	}
	for _, n := range r.NewPeople {
		emb, err := DecodeEmbedding(n.Embedding)
		if err != nil {
			continue
		}
		people = append(people, &person{id: n.ID, centroid: emb, samples: n.Samples})
	}
	return people
}

// MergeSimilarPeople joins the people that are the same individual: the
// bigger group keeps its id and takes the other's photos. People that appear
// together in a photo, or that have different names, are never merged.
func MergeSimilarPeople(ctx context.Context, repo *storage.FaceRepository, threshold float32) error {
	people, err := loadPeople(ctx, repo)
	if err != nil {
		return err
	}
	// Biggest first, so the best known centroid absorbs the small ones.
	sort.SliceStable(people, func(i, j int) bool { return people[i].samples > people[j].samples })

	gone := make([]bool, len(people))
	merged := 0
	for i, a := range people {
		if gone[i] {
			continue
		}
		for j := i + 1; j < len(people); j++ {
			b := people[j]
			if gone[j] {
				continue
			}
			sim := Similarity(a.centroid, b.centroid)
			if sim < cmp.Or(threshold, personMergeThreshold) {
				continue
			}
			if a.name != "" && b.name != "" && a.name != b.name {
				continue // the user told them apart
			}
			centroid := weightedCentroid(a, b)
			err := repo.MergePeople(ctx, a.id, b.id, EncodeEmbedding(centroid), a.samples+b.samples)
			if errors.Is(err, storage.ErrPeopleShareAPhoto) {
				continue
			}
			if err != nil {
				return err
			}
			a.centroid, a.samples = centroid, a.samples+b.samples
			if a.name == "" {
				a.name = b.name
			}
			gone[j] = true
			merged++
		}
	}
	return nil
}

// weightedCentroid is the normalized mean of the faces of two groups.
func weightedCentroid(a, b *person) []float32 {
	out := make([]float32, len(a.centroid))
	var norm float64
	for i := range out {
		out[i] = a.centroid[i]*float32(a.samples) + b.centroid[i]*float32(b.samples)
		norm += float64(out[i]) * float64(out[i])
	}
	if norm = math.Sqrt(norm); norm > 0 {
		for i := range out {
			out[i] = float32(float64(out[i]) / norm)
		}
	}
	return out
}
