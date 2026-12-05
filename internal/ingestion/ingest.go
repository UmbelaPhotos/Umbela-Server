package ingestion

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"uuid"

	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/image"
	"umbela-server/internal/models"
	"umbela-server/internal/storage"

	"github.com/schollz/progressbar/v3"
)

type Result struct {
	Group *FileGroup
	Photo *models.Photo
	Err   error
}

// IngestPhotos orchestrate the concurrent processing pipeline.
func IngestPhotos(ctx context.Context, groups []*FileGroup, processor *image.Processor, repo *storage.PhotoRepository, albums *storage.AlbumRepository, config *config.VaultConfig, dryRun bool, move bool) {
	fmt.Printf("\nStarting ingest\n")
	total := len(groups)
	jobs := make(chan *FileGroup, 100)
	results := make(chan Result, 100)

	var wg sync.WaitGroup
	const numWorkers = 8

	for range numWorkers {
		wg.Go(func() {
			for group := range jobs {
				if ctx.Err() != nil {
					return
				}
				photo, err := processGroup(ctx, group, processor, repo, albums, config.ImageDir, dryRun, move, config.DEK)
				results <- Result{Group: group, Photo: photo, Err: err}
			}
		})
	}

	go func() {
		for _, g := range groups {
			jobs <- g
		}
		close(jobs)
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	bar := progressbar.NewOptions(total,
		progressbar.OptionEnableColorCodes(true),
		progressbar.OptionShowCount(),
		progressbar.OptionShowIts(),
		progressbar.OptionSetItsString("photos"),
		progressbar.OptionSetPredictTime(true),
		progressbar.OptionSetWidth(20),
		progressbar.OptionSetDescription("Ingesting photos"),
		progressbar.OptionSetTheme(progressbar.Theme{
			Saucer:        "[magenta]=[reset]",
			SaucerHead:    "[magenta]>[reset]",
			SaucerPadding: " ",
			BarStart:      "[",
			BarEnd:        "]",
		}))

	var processed, skipped, failed int
	var errLogs []string
	for res := range results {
		_ = bar.Add(1)
		if res.Err != nil {
			errLogs = append(errLogs, fmt.Sprintf("error processing %s: %v", res.Group.ImagePaths[0], res.Err))
			failed++
		} else if res.Photo == nil {
			skipped++
		} else {
			processed++
		}
		bar.Describe(fmt.Sprintf("[white]Ingesting[reset] ([green]%dP[reset]/[dark_gray]%dS[reset]/[light_red]%dF[reset])", processed, skipped, failed))
	}

	fmt.Print("\n\n")

	if len(errLogs) > 0 {
		for _, errStr := range errLogs {
			fmt.Printf("%s\n", errStr)
		}
	}

	fmt.Printf("Ingest finalized: %d Processed, %d Duplicates/Skip, %d Errors\n", processed, skipped, failed)
}

// processGroup life cycle of a photo being processed
func processGroup(ctx context.Context, group *FileGroup, processor *image.Processor, repo *storage.PhotoRepository, albums *storage.AlbumRepository, imagesDir string, dryRun, move bool, DEK []byte) (*models.Photo, error) {
	imagePath := group.ImagePaths[0]
	if imagePath == "" {
		return nil, nil
	}

	imageBytes := group.Data
	if imageBytes == nil {
		var err error
		imageBytes, err = os.ReadFile(imagePath)
		if err != nil {
			return nil, fmt.Errorf("reading image bytes: %w", err)
		}
	}

	hash := crypto.ComputeSHA256Bytes(imageBytes)

	existing, err := repo.GetByHash(ctx, hash)
	if err != nil {
		return nil, fmt.Errorf("verificando duplicado: %w", err)
	}
	if existing != nil {
		if group.Album != "" && !dryRun {
			if err := albums.AddPhotoToNamedAlbum(ctx, existing.ID, group.Album); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}

	var metadata *image.EXIFData
	var metaErr error
	if group.JSONPath != "" {
		metadata, metaErr = image.ProcessMetadataJSON(group.JSONPath)
	} else if group.Data != nil {
		metadata = image.ExtractEXIFFromBytes(imageBytes, filepath.Base(imagePath))
	} else {
		metadata, metaErr = image.ExtractEXIF(imagePath)
	}

	if metaErr != nil || metadata == nil {
		metadata = &image.EXIFData{Title: filepath.Base(imagePath)}
	}

	if metadata.CapturedAt == 0 {
		metadata.CapturedAt = group.CapturedAt
	}

	randomFileName := uuid.NewV4().String()
	destPath := filepath.Join(imagesDir, randomFileName+".umb")

	photo := &models.Photo{
		Hash:        hash,
		Title:       metadata.Title,
		Description: metadata.Description,
		Artist:      metadata.Artist,
		CapturedAt:  metadata.CapturedAt,
		Latitude:    metadata.Latitude,
		Longitude:   metadata.Longitude,
		FilePath:    destPath,
	}

	if !dryRun {
		if err := os.MkdirAll(imagesDir, 0700); err != nil {
			return nil, fmt.Errorf("dreating target directory: %w", err)
		}

		versions, err := processor.GenerateImageVersions(imageBytes, DEK)
		if err != nil {
			return nil, fmt.Errorf("generating versions: %w", err)
		}
		photo.ThumbPath = versions.ThumbPath
		photo.InterPath = versions.InterPath
		photo.Blurhash = versions.Blurhash
		photo.Width = versions.Width
		photo.Height = versions.Height

		// The files are removed if the photo does not end up in the DB.
		saved := false
		defer func() {
			if !saved {
				os.Remove(versions.ThumbPath)
				os.Remove(versions.InterPath)
				os.Remove(destPath)
			}
		}()

		if err := processor.SaveImage(destPath, imageBytes, DEK); err != nil {
			return nil, fmt.Errorf("saving encrypted original image: %w", err)
		}

		// Saves to db
		inserted, err := repo.Save(ctx, photo)
		if err != nil {
			return nil, fmt.Errorf("guardando en BD: %w", err)
		}
		if !inserted {
			// Another worker saved the same photo first.
			existing, err := repo.GetByHash(ctx, hash)
			if err != nil {
				return nil, fmt.Errorf("verifying duplicate: %w", err)
			}
			if existing != nil && group.Album != "" {
				if err := albums.AddPhotoToNamedAlbum(ctx, existing.ID, group.Album); err != nil {
					return nil, err
				}
			}
			return nil, nil
		}
		saved = true

		// Eliminate original if user choose move
		if move {
			os.Remove(imagePath)
		}

		if group.Album != "" {
			if err := albums.AddPhotoToNamedAlbum(ctx, photo.ID, group.Album); err != nil {
				return nil, err
			}
		}
	}

	return photo, nil
}

// IngestBytes stores one image already in memory (a phone upload) and returns
// its photo. The photo is nil when the vault already had it.
func IngestBytes(ctx context.Context, data []byte, filename string, capturedAt int64, processor *image.Processor, repo *storage.PhotoRepository, albums *storage.AlbumRepository, config *config.VaultConfig) (*models.Photo, error) {
	if capturedAt == 0 {
		capturedAt = time.Now().Unix()
	}
	group := &FileGroup{ImagePaths: []string{filename}, CapturedAt: capturedAt, Data: data}
	return processGroup(ctx, group, processor, repo, albums, config.ImageDir, false, false, config.DEK)
}
