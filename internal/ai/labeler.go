// Package ai runs the detection and classification models the user adds.
package ai

import (
	"errors"
	"image"

	pb "umbela-server/internal/api/pb"
)

// Labeler runs one of those models over photos.
type Labeler struct {
	yolo      *yolo
	detection bool
}

// NewLabeler loads an Ultralytics detection or classification model exported
// to ONNX. A zero threshold means the usual one of its kind.
func NewLabeler(model []byte, detection bool, threshold float32) (*Labeler, error) {
	task, usual := "classify", float32(classificationThreshold)
	if detection {
		task, usual = "detect", detectionThreshold
	}
	y, err := loadYolo(model, task)
	if err != nil {
		return nil, err
	}
	if y.threshold = threshold; threshold == 0 {
		y.threshold = usual
	}
	return &Labeler{yolo: y, detection: detection}, nil
}

// Item describes the model, without its file.
func (l *Labeler) Item() *pb.ModelItem {
	return &pb.ModelItem{
		Detection:   l.detection,
		Threshold:   l.yolo.threshold,
		InputWidth:  int32(l.yolo.width),
		InputHeight: int32(l.yolo.height),
		Labels:      l.yolo.names,
	}
}

// Check runs the model over a blank picture to validate its output.
func (l *Labeler) Check() error {
	if l.yolo.width <= 0 || l.yolo.height <= 0 {
		return errors.New("the model has no input size")
	}
	_, err := l.Analyze(image.NewRGBA(image.Rect(0, 0, l.yolo.width, l.yolo.height)))
	return err
}

// Analyze returns what the model sees in a photo.
func (l *Labeler) Analyze(img image.Image) (*pb.ModelResult, error) {
	result := &pb.ModelResult{}
	var err error
	if l.detection {
		result.Objects, err = l.yolo.detect(img)
	} else {
		result.Classes, err = l.yolo.classify(img)
	}
	return result, err
}

func (l *Labeler) Close() {
	l.yolo.close()
}
