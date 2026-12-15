//go:build ai

package ai

import (
	"context"
	"errors"
	"fmt"
	"image"
	"uuid"

	"umbela-server/internal/crypto"
	"umbela-server/internal/models"
	"umbela-server/internal/search"
	"umbela-server/internal/storage"

	"github.com/uptrace/bun"
)

// ErrCancelled is returned when the user does not confirm a change.
var ErrCancelled = errors.New("cancelled")

// Confirm asks the user whether that many people can be deleted.
type Confirm func(people int) bool

// Add hashes a model file, checks that it works and saves it. There is only one
// face detector and one face embedder: a new one replaces the previous one and
// deletes all the people.
func Add(ctx context.Context, db *bun.DB, m *models.AIModel, confirm Confirm) error {
	var check func(*models.AIModel) error
	switch m.Type {
	case models.ModelFaceDetection, models.ModelFaceEmbedding:
		check = checkFaces
	case models.ModelSearch:
		if m.Threshold != 0 {
			return fmt.Errorf("search models have no threshold")
		}
		check = checkSearch
	case models.ModelDetection, models.ModelClassification:
		if m.IsDefault {
			return fmt.Errorf("every %s model runs, there is no default one", m.Type)
		}
		check = checkLabeler
		m.Enabled = true
	default:
		return fmt.Errorf("unknown model type %q", m.Type)
	}

	var err error
	if m.Hash, err = crypto.ComputeSHA256File(m.Path); err != nil {
		return err
	}
	if err := check(m); err != nil {
		return err
	}

	m.ID = uuid.NewV4().String()
	repo := storage.NewAIRepository(db)
	if m.Type != models.ModelFaceDetection && m.Type != models.ModelFaceEmbedding {
		return repo.SaveModel(ctx, m)
	}

	current, err := repo.DefaultModel(ctx, m.Type)
	if err != nil {
		return err
	}
	if current != nil && current.Hash == m.Hash {
		return fmt.Errorf("model %s is already that file", current.Name)
	}
	if err := confirmPeople(ctx, db, confirm); err != nil {
		return err
	}
	m.IsDefault = true
	return repo.ReplaceFaceModels(ctx, m, m.Type)
}

// ResetFaces goes back to the bundled face models, deleting all the people. It
// reports false when they were already in use.
func ResetFaces(ctx context.Context, db *bun.DB, confirm Confirm) (bool, error) {
	selection, err := SelectFaces(ctx, db)
	if err != nil {
		return false, err
	}
	if selection.Detector == nil && selection.Embedder == nil {
		return false, nil
	}
	if err := confirmPeople(ctx, db, confirm); err != nil {
		return false, err
	}
	err = storage.NewAIRepository(db).ReplaceFaceModels(ctx, nil, models.ModelFaceDetection, models.ModelFaceEmbedding)
	return err == nil, err
}

// confirmPeople asks before deleting people, if there is any.
func confirmPeople(ctx context.Context, db *bun.DB, confirm Confirm) error {
	people, err := storage.NewFaceRepository(db).CountPeople(ctx)
	if err != nil {
		return err
	}
	if people > 0 && !confirm(people) {
		return ErrCancelled
	}
	return nil
}

func checkFaces(m *models.AIModel) error {
	var selection FaceSelection
	if m.Type == models.ModelFaceDetection {
		selection.Detector = m
	} else {
		selection.Embedder = m
	}
	engine, err := selection.Load()
	if err != nil {
		return err
	}
	return engine.Close()
}

func checkSearch(m *models.AIModel) error {
	var err error
	if m.TokenizerHash, err = crypto.ComputeSHA256File(search.TokenizerPath(m.Path)); err != nil {
		return fmt.Errorf("a search model needs its tokenizer next to it: %w", err)
	}
	engine, err := LoadSearch(m)
	if err != nil {
		return err
	}
	defer engine.Close()
	return engine.Check()
}

// checkLabeler runs the model over a blank picture to validate its output.
func checkLabeler(m *models.AIModel) error {
	l, err := loadLabeler(m, nil)
	if err != nil {
		return err
	}
	defer l.Close()
	_, _, err = l.analyze(image.NewRGBA(image.Rect(0, 0, l.yolo.width, l.yolo.height)))
	return err
}
