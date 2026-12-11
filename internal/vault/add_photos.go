package vault

import (
	"context"
	"fmt"
	"os"
	"umbela-server/internal/ingestion"
	"umbela-server/internal/storage"
)

func (v *Vault) AddPhotos(ctx context.Context, addImagesPath string, lastDirIsAlbum bool) error {
	if err := v.SetUp(); err != nil {
		v.ShutDown()
		return err
	}
	defer func() {
		if err := v.ShutDown(); err != nil {
			fmt.Printf("closing vault: %v\n", err)
		}
	}()

	extractDir, err := os.MkdirTemp(addImagesPath, "umbela-extract-*")
	if err != nil {
		return fmt.Errorf("creating directory: %w", err)
	}
	defer os.RemoveAll(extractDir)

	directoryFileGroups, err := ingestion.ScanDirectory(addImagesPath, extractDir, lastDirIsAlbum)
	if err != nil {
		return err
	}

	processor, err := v.processor()
	if err != nil {
		return err
	}
	photoRepo := storage.NewPhotoRepository(v.db)
	albumRepo := storage.NewAlbumRepository(v.db)

	ingestion.IngestPhotos(
		ctx,
		directoryFileGroups,
		processor,
		photoRepo,
		albumRepo,
		v.config,
		false,
		false,
	)
	return nil
}
