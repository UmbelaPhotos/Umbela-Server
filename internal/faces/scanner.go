package faces

import (
	"context"
	"image"
	"time"

	"umbela-server/internal/storage"
)

// Scanner finds the people in photos, one at a time, and saves them.
type Scanner struct {
	engine *Engine
	repo   *storage.FaceRepository
	models []string  // ids of the user face models of the engine
	people []*person // nil until loaded
}

// NewScanner takes ownership of the engine: Close closes it.
func NewScanner(engine *Engine, repo *storage.FaceRepository, models []string) *Scanner {
	return &Scanner{engine: engine, repo: repo, models: models}
}

// Process scans a photo and marks it as scanned. A nil img is a photo that
// could not be read.
func (s *Scanner) Process(ctx context.Context, photoID string, img image.Image) error {
	if s.people == nil {
		people, err := loadPeople(ctx, s.repo)
		if err != nil {
			return err
		}
		s.people = people
	}

	var result storage.ScanResult
	if img != nil {
		var err error
		result, err = scanPhoto(s.engine, s.people, photoID, img)
		if err != nil {
			// Mark it as scanned so a damaged file is not retried forever.
			result = storage.ScanResult{}
		}
	}
	result.PhotoID = photoID
	result.ScannedAt = time.Now().Unix()
	result.ModelIDs = s.models

	if err := s.repo.SaveScan(ctx, result); err != nil {
		return err
	}
	// Only after the database accepted it, the memory follows.
	s.people = applyToPeople(s.people, result)
	return nil
}

// Finish joins the people split during the scan.
func (s *Scanner) Finish(ctx context.Context) error {
	s.people = nil // merged people are gone: reload before the next scan
	return MergeSimilarPeople(ctx, s.repo, s.engine.thresholds.Match)
}

func (s *Scanner) Close() {
	s.engine.Close()
}
