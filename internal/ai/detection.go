package ai

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"umbela-server/internal/faces"
	"umbela-server/internal/models"

	"golang.org/x/image/draw"
)

const (
	detectionThreshold = 0.5
	overlapThreshold   = 0.45
)

type object struct {
	box   faces.Rect // in the input of the model
	class int
	score float32
}

// detect returns the objects of a photo, best score first.
func (y *yolo) detect(img image.Image) ([]*models.PhotoDetection, error) {
	// The photo goes centered, keeping its aspect ratio, over gray.
	b := img.Bounds()
	scale := math.Min(float64(y.width)/float64(b.Dx()), float64(y.height)/float64(b.Dy()))
	w := max(1, int(math.Round(float64(b.Dx())*scale)))
	h := max(1, int(math.Round(float64(b.Dy())*scale)))
	left, top := (y.width-w)/2, (y.height-h)/2

	picture := image.NewRGBA(image.Rect(0, 0, y.width, y.height))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(color.Gray{Y: 114}), image.Point{}, draw.Src)
	draw.BiLinear.Scale(picture, image.Rect(left, top, left+w, top+h), img, b, draw.Src, nil)

	out, shape, err := y.run(picture)
	if err != nil {
		return nil, err
	}
	// One column per candidate: center, size and the score of every class.
	rows := 4 + len(y.names)
	if len(shape) != 3 || shape[1] != int64(rows) {
		return nil, fmt.Errorf("model output has shape %v, expected 1x%dxN", shape, rows)
	}
	n := int(shape[2])

	var found []object
	for i := range n {
		class, score := 0, float32(0)
		for c := range y.names {
			if s := out[(4+c)*n+i]; s > score {
				class, score = c, s
			}
		}
		if score < y.threshold {
			continue
		}
		cx, cy, bw, bh := out[i], out[n+i], out[2*n+i], out[3*n+i]
		found = append(found, object{faces.Rect{X1: cx - bw/2, Y1: cy - bh/2, X2: cx + bw/2, Y2: cy + bh/2}, class, score})
	}

	relative := func(v float32, offset, size int) float64 {
		return max(0, min(1, float64(v-float32(offset))/float64(size)))
	}
	var detections []*models.PhotoDetection
	for i, o := range suppress(found) {
		detections = append(detections, &models.PhotoDetection{
			Number:     i,
			Label:      y.names[o.class],
			BBoxMinX:   relative(o.box.X1, left, w),
			BBoxMinY:   relative(o.box.Y1, top, h),
			BBoxMaxX:   relative(o.box.X2, left, w),
			BBoxMaxY:   relative(o.box.Y2, top, h),
			Confidence: float64(o.score),
		})
	}
	return detections, nil
}

// suppress keeps the best object of every group of overlapping boxes of a class.
func suppress(found []object) []object {
	slices.SortStableFunc(found, func(a, b object) int { return cmp.Compare(b.score, a.score) })
	var keep []object
	for _, o := range found {
		overlaps := slices.ContainsFunc(keep, func(k object) bool {
			return k.class == o.class && faces.IoU(k.box, o.box) > overlapThreshold
		})
		if !overlaps {
			keep = append(keep, o)
		}
	}
	return keep
}
