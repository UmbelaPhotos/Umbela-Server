package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"umbela-server/internal/models"

	"github.com/uptrace/bun"
)

// SearchRepository encapsulates the operations of the photo vectors.
type SearchRepository struct {
	db *bun.DB
}

func NewSearchRepository(db *bun.DB) *SearchRepository {
	return &SearchRepository{db: db}
}

// PendingPhotos returns up to limit photos without a vector of that model.
func (r *SearchRepository) PendingPhotos(ctx context.Context, modelHash string, limit int) ([]*models.Photo, error) {
	var photos []*models.Photo
	err := r.db.NewSelect().
		Model(&photos).
		Column("id", "file_path").
		Where("NOT EXISTS (SELECT 1 FROM photo_vectors pv WHERE pv.photo_id = p.id AND pv.model_hash = ?)", modelHash).
		Where("deleted_at IS NULL").
		OrderExpr("created_at, id").
		Limit(int64(limit)).
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing photos pending a vector: %w", err)
	}
	return photos, nil
}

func (r *SearchRepository) SaveVector(ctx context.Context, v *models.PhotoVector) error {
	if _, err := r.db.NewInsert().Model(v).On("CONFLICT (photo_id, model_hash) DO NOTHING").Returning("").Exec(ctx); err != nil {
		return fmt.Errorf("saving the vector of photo %s: %w", v.PhotoID, err)
	}
	return nil
}

// Vectors returns, in photo id order, up to limit vectors after the photo
// afterID, only of photos where every one of personIDs appears.
func (r *SearchRepository) Vectors(ctx context.Context, modelHash string, personIDs []string, afterID string, limit int) ([]*models.PhotoVector, error) {
	var vectors []*models.PhotoVector
	q := r.db.NewSelect().
		Model(&vectors).
		Where("pv.model_hash = ?", modelHash).
		Where("pv.vector IS NOT NULL").
		Where("pv.photo_id > ?", afterID).
		OrderExpr("pv.photo_id").
		Limit(int64(limit))
	for _, id := range personIDs {
		q = q.Where("pv.photo_id IN (SELECT photo_id FROM photo_faces WHERE face_id = ?)", id)
	}
	if err := q.Scan(ctx); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("listing photo vectors: %w", err)
	}
	return vectors, nil
}
