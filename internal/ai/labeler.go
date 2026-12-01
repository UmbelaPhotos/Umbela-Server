package ai

import (
	"cmp"
	"context"
	"image"
	"time"

	"umbela-server/internal/models"
	"umbela-server/internal/storage"
)

// labeler runs a detection or classification model over photos, one at a time.
type labeler struct {
	yolo  *yolo
	model *models.AIModel
	repo  *storage.AIRepository
}

// loadLabeler loads a detection or classification model.
func loadLabeler(m *models.AIModel, repo *storage.AIRepository) (*labeler, error) {
	task, threshold := "detect", float32(detectionThreshold)
	if m.Type == models.ModelClassification {
		task, threshold = "classify", classificationThreshold
	}
	data, err := readModel(m)
	if err != nil {
		return nil, err
	}
	y, err := loadYolo(data, task)
	if err != nil {
		return nil, err
	}
	y.threshold = cmp.Or(float32(m.Threshold), threshold)
	return &labeler{yolo: y, model: m, repo: repo}, nil
}

// Process saves what the model sees in a photo. A nil img is a photo that could
// not be read: it is only marked, so it is not retried forever.
func (l *labeler) Process(ctx context.Context, photoID string, img image.Image) error {
	result := storage.ModelResult{
		Run: models.ModelRun{PhotoID: photoID, ModelHash: l.model.Hash, RanAt: time.Now().Unix()},
	}
	if img != nil {
		var err error
		if result.Detections, result.Classifications, err = l.analyze(img); err != nil {
			return err
		}
	}
	return l.repo.SaveResult(ctx, result)
}

func (l *labeler) analyze(img image.Image) (d []*models.PhotoDetection, c []*models.PhotoClassification, err error) {
	if l.model.Type == models.ModelDetection {
		d, err = l.yolo.detect(img)
	} else {
		c, err = l.yolo.classify(img)
	}
	return d, c, err
}

func (l *labeler) Finish(context.Context) error { return nil }

func (l *labeler) Close() {
	l.yolo.close()
}
