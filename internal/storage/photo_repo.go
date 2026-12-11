// Package storage manages the data access (CRUD) for the models of the domain.
// Every file in this package has a repository for the specific model.
// This repositories are the only ones that talk to bun
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"umbela-server/internal/models"

	"github.com/uptrace/bun"
)

// PhotoRepository encapsulates all the operations of the photo model.
type PhotoRepository struct {
	db *bun.DB
}

// NewPhotoRepository creates a new instance of the Photo repository.
//
// Input:  *bun.DB — connection to the database
// Output: *PhotoRepository ready to use
func NewPhotoRepository(db *bun.DB) *PhotoRepository {
	return &PhotoRepository{db: db}
}

// Save saves a new Photo in the DB. If there already exists a photo with the same
// Hash (deduplication), nothing is inserted and inserted is false.
//
// Input:  ctx context.Context, photo *models.Photo with all required fields
// Output: inserted, and error if the insert fails for another unexpected reason
func (r *PhotoRepository) Save(ctx context.Context, photo *models.Photo) (inserted bool, err error) {
	if photo.ID == "" {
        id := uuid.NewV4()
        photo.ID = id.String()
    }
	res, err := r.db.NewInsert().
		Model(photo).
		Returning("").
		On("CONFLICT (hash) DO NOTHING").
		Exec(ctx)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// GetByID searches a Photo by its id.
//
// Input:  ctx context.Context, id string
// Output: *models.Photo found, or error if it doesnt exists / error in the BD
func (r *PhotoRepository) GetByID(ctx context.Context, id string) (*models.Photo, error) {
	photo := new(models.Photo)
	err := r.db.NewSelect().Model(photo).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) { 
			return nil, fmt.Errorf("photo with id %s not found: %w", id, err)
		}
		return nil, fmt.Errorf("trying to get the image by id: %w", err)
	}
	return photo, nil
}

// GetByHash searchs an image by its SHA256 (for deduplication).
//
// Input:  ctx context.Context, hash string — SHA256 hexadecimal of the original image
// Output: *models.Photo if it exists, nil and nil if it doesnt
func (r *PhotoRepository) GetByHash(ctx context.Context, hash string) (*models.Photo, error) {
	photo := new(models.Photo)
	err := r.db.NewSelect().Model(photo).Where("hash = ?", hash).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return photo, nil
}

// ListPaginated returns a page of photos with descending order.
//
// Input:  ctx, limit int (Photos per page), offset int (skip)
// Output: slice de fotos, total of photos in the BD, error
func (r *PhotoRepository) ListPaginated(ctx context.Context, limit int64, offset int64) ([]*models.Photo, int64, error) {
	photos := []*models.Photo{}
	total, err := r.db.NewSelect().Model(&photos).OrderExpr("captured_at DESC").Limit(limit).Offset(offset).ScanAndCount(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("getting paginated images: %w", err)
	}
	return photos, total, nil
}

// ErrNotInTrash is returned when a photo has to be in the trash and is not.
var ErrNotInTrash = errors.New("the photo is not in the trash")

// MoveToTrash marks a photo as deleted at the given unix time. Its files and
// its links to albums and people stay, so it can be restored. It returns
// sql.ErrNoRows when the photo does not exist or is already in the trash.
func (r *PhotoRepository) MoveToTrash(ctx context.Context, id string, at int64) error {
	res, err := r.db.NewUpdate().Model((*models.Photo)(nil)).
		Set("deleted_at = ?", at).
		Where("id = ?", id).Where("deleted_at IS NULL").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("moving photo %s to the trash: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Restore takes a photo out of the trash. It returns ErrNotInTrash when the
// photo is not there and sql.ErrNoRows when it does not exist.
func (r *PhotoRepository) Restore(ctx context.Context, id string) error {
	res, err := r.db.NewUpdate().Model((*models.Photo)(nil)).
		Set("deleted_at = NULL").
		Where("id = ?", id).Where("deleted_at IS NOT NULL").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("restoring photo %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := r.GetByID(ctx, id); err != nil {
			return sql.ErrNoRows
		}
		return ErrNotInTrash
	}
	return nil
}

// ListTrash returns the photos in the trash, the most recently deleted first.
func (r *PhotoRepository) ListTrash(ctx context.Context) ([]*models.Photo, error) {
	var photos []*models.Photo
	err := r.db.NewSelect().Model(&photos).
		Where("p.deleted_at IS NOT NULL").
		Order("deleted_at DESC", "id DESC").
		Scan(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("listing the trash: %w", err)
	}
	return photos, nil
}

// ExpiredTrash returns up to limit photos trashed at or before the given unix time.
func (r *PhotoRepository) ExpiredTrash(ctx context.Context, before int64, limit int64) ([]*models.Photo, error) {
	var photos []*models.Photo
	err := r.db.NewSelect().Model(&photos).
		Where("p.deleted_at IS NOT NULL").Where("p.deleted_at <= ?", before).
		Order("deleted_at ASC", "id ASC").
		Limit(limit).
		Scan(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("listing the expired trash: %w", err)
	}
	return photos, nil
}

// Delete a photo from the DB by its ID, together with its album memberships.
// An album or person that used the photo as cover is left without cover.
// NOTE: It doesnt delete the file; that is responsability of the caller.
//
// Input:  ctx, id string
// Output: error if it doesnt exists or crash in the BD
func (r *PhotoRepository) Delete(ctx context.Context, id string) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDelete().Model((*models.AlbumPhoto)(nil)).Where("photo_id = ?", id).Exec(ctx); err != nil {
			return fmt.Errorf("removing photo %s from albums: %w", id, err)
		}
		if _, err := tx.NewDelete().Model((*models.PhotoFace)(nil)).Where("photo_id = ?", id).Exec(ctx); err != nil {
			return fmt.Errorf("removing the faces of photo %s: %w", id, err)
		}
		if _, err := tx.NewUpdate().Model((*models.Album)(nil)).Set("cover_photo_id = NULL").Where("cover_photo_id = ?", id).Exec(ctx); err != nil {
			return fmt.Errorf("clearing covers of photo %s: %w", id, err)
		}
		if _, err := tx.NewUpdate().Model((*models.Face)(nil)).Set("cover_photo_id = NULL").Where("cover_photo_id = ?", id).Exec(ctx); err != nil {
			return fmt.Errorf("clearing person covers of photo %s: %w", id, err)
		}
		result, err := tx.NewDelete().Model((*models.Photo)(nil)).Where("id = ?", id).Exec(ctx)
		if err != nil {
			return fmt.Errorf("deleting photo %s: %w", id, err)
		}
		rows, _ := result.RowsAffected()
		if rows == 0 {
			return fmt.Errorf("photo %s not found: %w", id, sql.ErrNoRows)
		}
		return nil
	})
}
