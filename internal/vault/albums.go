package vault

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/models"
	"umbela-server/internal/storage"
)

// ListAlbums returns every album with its photo count and cover.
func (v *Vault) ListAlbums(ctx context.Context) ([]*pb.AlbumSummary, error) {
	rows, err := storage.NewAlbumRepository(v.db).ListWithCounts(ctx)
	if err != nil {
		return nil, err
	}
	albums := make([]*pb.AlbumSummary, 0, len(rows))
	for _, r := range rows {
		albums = append(albums, &pb.AlbumSummary{
			Id:           r.ID,
			Name:         r.Name,
			PhotoCount:   int32(r.PhotoCount),
			CoverPhotoId: r.CoverPhotoID,
		})
	}
	return albums, nil
}

// CreateAlbum makes an empty album. Albums only group photos; no file moves.
func (v *Vault) CreateAlbum(ctx context.Context, name string) (*pb.AlbumSummary, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidAlbumName
	}
	album := &models.Album{Name: name}
	if err := storage.NewAlbumRepository(v.db).Save(ctx, album); err != nil {
		return nil, err
	}
	return &pb.AlbumSummary{Id: album.ID, Name: album.Name}, nil
}

// AddPhotoToAlbum links an existing photo to an existing album.
func (v *Vault) AddPhotoToAlbum(ctx context.Context, photoID, albumID string) error {
	photos := storage.NewPhotoRepository(v.db)
	albums := storage.NewAlbumRepository(v.db)

	if _, err := albums.GetByID(ctx, albumID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAlbumNotFound
		}
		return err
	}
	photo, err := photos.GetByID(ctx, photoID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPhotoNotFound
		}
		return err
	}
	if photo.DeletedAt != 0 {
		return ErrPhotoNotFound
	}
	return albums.AddPhoto(ctx, albumID, photoID)
}

// DeletePhoto sends the photo to the trash. Nothing is erased: it can be
// restored until it is deleted for good.
func (v *Vault) DeletePhoto(ctx context.Context, photoID string) error {
	err := storage.NewPhotoRepository(v.db).MoveToTrash(ctx, photoID, time.Now().Unix())
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPhotoNotFound
	}
	return err
}

// RestorePhoto takes the photo out of the trash.
func (v *Vault) RestorePhoto(ctx context.Context, photoID string) error {
	err := storage.NewPhotoRepository(v.db).Restore(ctx, photoID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrPhotoNotFound
	case errors.Is(err, storage.ErrNotInTrash):
		return ErrPhotoNotInTrash
	}
	return err
}

// ListTrash returns the photos in the trash, the most recently deleted first.
func (v *Vault) ListTrash(ctx context.Context) ([]*pb.TrashedPhoto, error) {
	rows, err := storage.NewPhotoRepository(v.db).ListTrash(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.TrashedPhoto, 0, len(rows))
	for _, p := range rows {
		out = append(out, &pb.TrashedPhoto{Photo: photoSummary(p), DeletedAtUnix: p.DeletedAt})
	}
	return out, nil
}

// DeletePhotoPermanently erases a photo that is in the trash: its row, and its
// encrypted original, intermediate and thumbnail from disk.
func (v *Vault) DeletePhotoPermanently(ctx context.Context, photoID string) error {
	photos := storage.NewPhotoRepository(v.db)

	photo, err := photos.GetByID(ctx, photoID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPhotoNotFound
		}
		return err
	}
	if photo.DeletedAt == 0 {
		return ErrPhotoNotInTrash
	}
	return v.erase(ctx, photo)
}

// EmptyTrash erases every photo in the trash and returns how many there were.
func (v *Vault) EmptyTrash(ctx context.Context) (int, error) {
	rows, err := storage.NewPhotoRepository(v.db).ListTrash(ctx)
	if err != nil {
		return 0, err
	}
	for i, p := range rows {
		if err := v.erase(ctx, p); err != nil {
			return i, err
		}
	}
	return len(rows), nil
}

func (v *Vault) erase(ctx context.Context, photo *models.Photo) error {
	if err := storage.NewPhotoRepository(v.db).Delete(ctx, photo.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPhotoNotFound
		}
		return err
	}

	// The row is gone; a file that is already missing is not a failure.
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

// SetAlbumCover picks the photo that represents the album. It has to be in it.
func (v *Vault) SetAlbumCover(ctx context.Context, albumID, photoID string) (*pb.AlbumSummary, error) {
	albums := storage.NewAlbumRepository(v.db)
	if err := albums.SetCover(ctx, albumID, photoID); err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, ErrAlbumNotFound
		case errors.Is(err, storage.ErrPhotoNotInAlbum):
			return nil, ErrPhotoNotInAlbum
		}
		return nil, err
	}
	rows, err := albums.ListWithCounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.ID == albumID {
			return &pb.AlbumSummary{
				Id:           r.ID,
				Name:         r.Name,
				PhotoCount:   int32(r.PhotoCount),
				CoverPhotoId: r.CoverPhotoID,
			}, nil
		}
	}
	return nil, ErrAlbumNotFound
}
