package ai

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"

	"umbela-server/internal/models"

	"golang.org/x/image/draw"
)

const (
	classificationThreshold = 0.1
	maxClasses              = 5
)

// classify returns the most likely classes of a photo, best first.
func (y *yolo) classify(img image.Image) ([]*models.PhotoClassification, error) {
	// The center of the photo, with the aspect ratio of the input, fills it.
	b := img.Bounds()
	scale := math.Max(float64(y.width)/float64(b.Dx()), float64(y.height)/float64(b.Dy()))
	w := max(1, int(math.Round(float64(y.width)/scale)))
	h := max(1, int(math.Round(float64(y.height)/scale)))
	corner := b.Min.Add(image.Pt((b.Dx()-w)/2, (b.Dy()-h)/2))

	picture := image.NewRGBA(image.Rect(0, 0, y.width, y.height))
	draw.BiLinear.Scale(picture, picture.Bounds(), img, image.Rectangle{corner, corner.Add(image.Pt(w, h))}, draw.Src, nil)

	// The export already returns probabilities.
	out, shape, err := y.run(picture)
	if err != nil {
		return nil, err
	}
	if len(shape) != 2 || shape[1] != int64(len(y.names)) {
		return nil, fmt.Errorf("model output has shape %v, expected 1x%d", shape, len(y.names))
	}

	var classes []*models.PhotoClassification
	for i, p := range out {
		if p >= y.threshold {
			classes = append(classes, &models.PhotoClassification{ClassID: i, Label: y.names[i], Confidence: float64(p)})
		}
	}
	slices.SortStableFunc(classes, func(a, b *models.PhotoClassification) int { return cmp.Compare(b.Confidence, a.Confidence) })
	return classes[:min(len(classes), maxClasses)], nil
}
