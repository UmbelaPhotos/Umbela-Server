package background

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"

	"umbela-server/internal/models"
	"umbela-server/internal/storage"

	"github.com/uptrace/bun"
)

// TrashRetention is how long a photo stays in the trash before it is erased.
const TrashRetention = 30 * 24 * time.Hour

// Trash erases photos for good.
type Trash struct {
	DB *bun.DB
}

// Purge erases up to limit photos past TrashRetention.
func (t Trash) Purge(ctx context.Context, limit int) (int, error) {
	before := time.Now().Add(-TrashRetention).Unix()
	rows, err := storage.NewPhotoRepository(t.DB).ExpiredTrash(ctx, before, int64(limit))
	if err != nil {
		return 0, err
	}
	for i, p := range rows {
		if err := t.Erase(ctx, p); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return i, err
		}
	}
	return len(rows), nil
}

// Empty erases every photo in the trash.
func (t Trash) Empty(ctx context.Context) (int, error) {
	rows, err := storage.NewPhotoRepository(t.DB).ListTrash(ctx)
	if err != nil {
		return 0, err
	}
	for i, p := range rows {
		if err := t.Erase(ctx, p); err != nil {
			return i, err
		}
	}
	return len(rows), nil
}

// Erase deletes the photo and its files.
func (t Trash) Erase(ctx context.Context, photo *models.Photo) error {
	if err := storage.NewPhotoRepository(t.DB).Delete(ctx, photo.ID); err != nil {
		return err
	}

	for _, path := range []string{photo.FilePath, photo.InterPath, photo.ThumbPath} {
		if path == "" {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
