//go:build ai

package ai

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"umbela-server/internal/crypto"
	"umbela-server/internal/faces"
	"umbela-server/internal/models"
	"umbela-server/internal/search"
	"umbela-server/internal/storage"

	"github.com/uptrace/bun"
)

// FaceSelection is the pair of face models in use; nil is the bundled one.
type FaceSelection struct {
	Detector, Embedder *models.AIModel
}

func SelectFaces(ctx context.Context, db *bun.DB) (FaceSelection, error) {
	repo := storage.NewAIRepository(db)
	var s FaceSelection
	var err error
	if s.Detector, err = repo.DefaultModel(ctx, models.ModelFaceDetection); err != nil {
		return s, err
	}
	s.Embedder, err = repo.DefaultModel(ctx, models.ModelFaceEmbedding)
	return s, err
}

// IDs returns the ids of the user models in use, sorted.
func (s FaceSelection) IDs() []string {
	var ids []string
	for _, m := range []*models.AIModel{s.Detector, s.Embedder} {
		if m != nil {
			ids = append(ids, m.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

func (s FaceSelection) Thresholds() faces.Thresholds {
	var t faces.Thresholds
	if s.Detector != nil {
		t.Detection = float32(s.Detector.Threshold)
	}
	if s.Embedder != nil {
		t.Match = float32(s.Embedder.Threshold)
	}
	return t
}

// Load starts an engine with the selected models.
func (s FaceSelection) Load() (*faces.Engine, error) {
	detector, err := readModel(s.Detector)
	if err != nil {
		return nil, err
	}
	embedder, err := readModel(s.Embedder)
	if err != nil {
		return nil, err
	}
	return faces.NewEngineWith(faces.LibraryPath(), detector, embedder, s.Thresholds())
}

// SelectSearch returns the search model in use; nil is the bundled one.
func SelectSearch(ctx context.Context, db *bun.DB) (*models.AIModel, error) {
	return storage.NewAIRepository(db).DefaultModel(ctx, models.ModelSearch)
}

// LoadSearch returns an engine of the model; nil means the bundled one.
func LoadSearch(m *models.AIModel) (*search.Engine, error) {
	if m == nil {
		dir, err := search.ModelsDir()
		if err != nil {
			return nil, err
		}
		return search.NewEngine(filepath.Join(dir, search.ModelFile))
	}

	if err := checkHash(m.Name, search.TokenizerPath(m.Path), m.TokenizerHash); err != nil {
		return nil, err
	}
	engine, err := search.NewEngine(m.Path)
	if err != nil {
		return nil, err
	}
	if engine.ID != m.Hash {
		return nil, changedError(m.Name, m.Path)
	}
	return engine, nil
}

// readModel returns the file of a model, checking it is still the one the user
// added. It returns nil for the bundled model.
func readModel(m *models.AIModel) ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	if err := checkHash(m.Name, m.Path, m.Hash); err != nil {
		return nil, err
	}
	return os.ReadFile(m.Path)
}

func checkHash(name, path, want string) error {
	hash, err := crypto.ComputeSHA256File(path)
	if err != nil {
		return fmt.Errorf("reading model %s: %w", name, err)
	}
	if hash != want {
		return changedError(name, path)
	}
	return nil
}

func changedError(name, path string) error {
	return fmt.Errorf("model %s changed since it was added: %s", name, path)
}
