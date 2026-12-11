package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"umbela-server/internal/models"

	"github.com/uptrace/bun"
)

// AIRepository encapsulates the operations of the models added by the user.
type AIRepository struct {
	db *bun.DB
}

func NewAIRepository(db *bun.DB) *AIRepository {
	return &AIRepository{db: db}
}

// ModelResult is what a detection or classification model saw in a photo.
type ModelResult struct {
	Run             models.ModelRun
	Detections      []*models.PhotoDetection
	Classifications []*models.PhotoClassification
}

// SaveModel stores a model. If it is the default one, it replaces the previous
// default of its type.
func (r *AIRepository) SaveModel(ctx context.Context, m *models.AIModel) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if m.IsDefault {
			if _, err := tx.NewUpdate().Model((*models.AIModel)(nil)).
				Set("is_default = ?", false).
				Where("model_type = ?", m.Type).
				Exec(ctx); err != nil {
				return fmt.Errorf("replacing the default %s model: %w", m.Type, err)
			}
		}
		if _, err := tx.NewInsert().Model(m).Returning("").Exec(ctx); err != nil {
			return fmt.Errorf("saving model %s: %w", m.Name, err)
		}
		return nil
	})
}

// ReplaceFaceModels removes the user models of those types together with all
// the face data, and saves m unless it is nil.
func (r *AIRepository) ReplaceFaceModels(ctx context.Context, m *models.AIModel, types ...models.ModelType) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDelete().Model((*models.AIModel)(nil)).
			Where("model_type IN (?)", bun.In(types)).
			Exec(ctx); err != nil {
			return fmt.Errorf("removing face models: %w", err)
		}
		if err := deleteFaceData(ctx, tx); err != nil {
			return err
		}
		if m != nil {
			if _, err := tx.NewInsert().Model(m).Returning("").Exec(ctx); err != nil {
				return fmt.Errorf("saving model %s: %w", m.Name, err)
			}
		}
		return nil
	})
}

// DefaultModel returns the user model used for a type, or nil when the bundled
// one is used.
func (r *AIRepository) DefaultModel(ctx context.Context, t models.ModelType) (*models.AIModel, error) {
	var m models.AIModel
	err := r.db.NewSelect().Model(&m).Where("model_type = ? AND is_default = ?", t, true).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the default %s model: %w", t, err)
	}
	return &m, nil
}

// Models returns the user models of those types, oldest first.
func (r *AIRepository) Models(ctx context.Context, types ...models.ModelType) ([]*models.AIModel, error) {
	var found []*models.AIModel
	err := r.db.NewSelect().
		Model(&found).
		Where("model_type IN (?)", bun.In(types)).
		OrderExpr("created_at, id").
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing models: %w", err)
	}
	return found, nil
}

// PendingPhotos returns up to limit photos the model has not processed.
func (r *AIRepository) PendingPhotos(ctx context.Context, modelHash string, limit int) ([]*models.Photo, error) {
	var photos []*models.Photo
	err := r.db.NewSelect().
		Model(&photos).
		Column("id", "file_path").
		Where("NOT EXISTS (SELECT 1 FROM model_runs mr WHERE mr.photo_id = p.id AND mr.model_hash = ?)", modelHash).
		Where("deleted_at IS NULL").
		OrderExpr("created_at, id").
		Limit(int64(limit)).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing photos pending a model: %w", err)
	}
	return photos, nil
}

// SaveResult stores a result and marks the photo as processed.
func (r *AIRepository) SaveResult(ctx context.Context, result ModelResult) error {
	photoID, modelHash := result.Run.PhotoID, result.Run.ModelHash
	for _, d := range result.Detections {
		d.PhotoID, d.ModelHash = photoID, modelHash
	}
	for _, c := range result.Classifications {
		c.PhotoID, c.ModelHash = photoID, modelHash
	}

	err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&result.Run).Returning("").Exec(ctx); err != nil {
			return err
		}
		if len(result.Detections) > 0 {
			if _, err := tx.NewInsert().Model(&result.Detections).Returning("").Exec(ctx); err != nil {
				return err
			}
		}
		if len(result.Classifications) > 0 {
			if _, err := tx.NewInsert().Model(&result.Classifications).Returning("").Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("saving the result of photo %s: %w", photoID, err)
	}
	return nil
}

// Select makes the model the default one of its type; an empty id goes back to
// the bundled one. It reports whether the model exists.
func (r *AIRepository) Select(ctx context.Context, t models.ModelType, id string) (bool, error) {
	found := true
	err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if id != "" {
			var err error
			found, err = tx.NewSelect().Model((*models.AIModel)(nil)).Where("id = ? AND model_type = ?", id, t).Exists(ctx)
			if err != nil || !found {
				return err
			}
		}
		if _, err := tx.NewUpdate().Model((*models.AIModel)(nil)).
			Set("is_default = ?", false).
			Where("model_type = ?", t).
			Exec(ctx); err != nil {
			return err
		}
		_, err := tx.NewUpdate().Model((*models.AIModel)(nil)).
			Set("is_default = ?", true).
			Where("id = ?", id).
			Exec(ctx)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("selecting the %s model: %w", t, err)
	}
	return found, nil
}

// SetEnabled turns a model on or off. It reports whether the model exists.
func (r *AIRepository) SetEnabled(ctx context.Context, t models.ModelType, id string, enabled bool) (bool, error) {
	res, err := r.db.NewUpdate().Model((*models.AIModel)(nil)).
		Set("enabled = ?", enabled).
		Where("id = ? AND model_type = ?", id, t).
		Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("updating model %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Result returns what a model saw in a photo. Processed is false while the
// model has not run on it.
func (r *AIRepository) Result(ctx context.Context, photoID, modelHash string) (result ModelResult, processed bool, err error) {
	const where = "photo_id = ? AND model_hash = ?"
	processed, err = r.db.NewSelect().Model((*models.ModelRun)(nil)).Where(where, photoID, modelHash).Exists(ctx)
	if err != nil {
		return result, false, fmt.Errorf("reading the results of photo %s: %w", photoID, err)
	}
	err = r.db.NewSelect().Model(&result.Detections).Where(where, photoID, modelHash).OrderExpr("number").Scan(ctx)
	if err != nil {
		return result, false, fmt.Errorf("reading the detections of photo %s: %w", photoID, err)
	}
	err = r.db.NewSelect().Model(&result.Classifications).Where(where, photoID, modelHash).OrderExpr("confidence DESC").Scan(ctx)
	if err != nil {
		return result, false, fmt.Errorf("reading the classes of photo %s: %w", photoID, err)
	}
	return result, processed, nil
}
