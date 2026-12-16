package ingestion

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"umbela-server/internal/image"

	"github.com/schollz/progressbar/v3"
)

type Result struct {
	Group *FileGroup
	Added bool // false when the vault already had it
	Err   error
}

// Saver is where the processed photos end up.
type Saver interface {
	PhotoID(original []byte) string
	Has(ctx context.Context, id string) (bool, error)
	AddToAlbum(ctx context.Context, id, albumName string) error
	// AddPhoto returns false when the photo was already there.
	AddPhoto(ctx context.Context, id, albumName string, photo *NewPhoto) (bool, error)
}

// NewPhoto is what a Saver saves.
type NewPhoto struct {
	Filename string
	Metadata *image.EXIFData
	Versions *image.ProcessResult
	Original []byte
	AddedAt  int64
}

// IngestPhotos orchestrate the concurrent processing pipeline.
func IngestPhotos(ctx context.Context, groups []*FileGroup, processor *image.Processor, saver Saver, move bool) {
	fmt.Printf("\nStarting ingest\n")
	total := len(groups)
	jobs := make(chan *FileGroup, 100)
	results := make(chan Result, 100)

	var wg, inFlight sync.WaitGroup
	const numWorkers = 8

	for range numWorkers {
		wg.Go(func() {
			for group := range jobs {
				if ctx.Err() == nil {
					added, err := processGroup(ctx, group, processor, saver, move)
					results <- Result{Group: group, Added: added, Err: err}
				}
				inFlight.Done()
			}
		})
	}

	go func() {
		// The ones with a .json first, so a copy without it is the duplicate.
		for _, withJSON := range []bool{true, false} {
			for _, g := range groups {
				if (g.JSONPath != "") == withJSON {
					inFlight.Add(1)
					jobs <- g
				}
			}
			inFlight.Wait()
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
			errLogs = append(errLogs, fmt.Sprintf("error processing %s: %v", res.Group.ImagePath, res.Err))
			failed++
		} else if !res.Added {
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
func processGroup(ctx context.Context, group *FileGroup, processor *image.Processor, saver Saver, move bool) (bool, error) {
	imagePath := group.ImagePath
	if imagePath == "" {
		return false, nil
	}

	imageBytes, modTime, err := group.read(imagePath)
	if err != nil {
		return false, fmt.Errorf("reading image bytes: %w", err)
	}

	id := saver.PhotoID(imageBytes)

	exists, err := saver.Has(ctx, id)
	if err != nil {
		return false, fmt.Errorf("verificando duplicado: %w", err)
	}
	if exists {
		if group.Album != "" {
			return false, saver.AddToAlbum(ctx, id, group.Album)
		}
		return false, nil
	}

	var metadata *image.EXIFData
	var metaErr error
	if group.JSONPath != "" {
		var jsonBytes []byte
		if jsonBytes, _, metaErr = group.read(group.JSONPath); metaErr == nil {
			metadata, metaErr = image.ProcessMetadataJSON(group.JSONPath, jsonBytes)
		}
	} else {
		metadata, metaErr = image.ExtractEXIF(imagePath, imageBytes, modTime)
	}

	if metaErr != nil || metadata == nil {
		metadata = &image.EXIFData{Title: filepath.Base(imagePath)}
	}

	versions, err := processor.GenerateImageVersions(imageBytes)
	if err != nil {
		return false, fmt.Errorf("generating versions: %w", err)
	}

	added, err := saver.AddPhoto(ctx, id, group.Album, &NewPhoto{
		Filename: filepath.Base(imagePath),
		Metadata: metadata,
		Versions: versions,
		Original: imageBytes,
		AddedAt:  time.Now().Unix(),
	})
	if err != nil {
		return false, err
	}

	// Eliminate original if user choose move
	if added && move {
		os.Remove(imagePath)
	}

	return added, nil
}
