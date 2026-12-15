package search

import (
	"fmt"
	"image"
	"sync"

	"umbela-server/internal/faces"

	ort "github.com/yalue/onnxruntime_go"
	"golang.org/x/image/draw"
)

const clipSize = 224

// What CLIP was trained with, per RGB channel.
var (
	clipMean = [3]float32{0.48145466, 0.4578275, 0.40821073}
	clipStd  = [3]float32{0.26862954, 0.26130258, 0.27577711}
)

// ImageEncoder is the image half of CLIP ViT-B/32. The sentences are turned
// into vectors by the app. It is safe for concurrent use.
type ImageEncoder struct {
	mu      sync.Mutex
	session *ort.DynamicAdvancedSession
}

// NewImageEncoder loads the model, after checking it is the expected file.
func NewImageEncoder(path string) (*ImageEncoder, error) {
	model, err := ReadModel(path, ImageModelHash)
	if err != nil {
		return nil, err
	}
	if err := faces.InitRuntime(faces.LibraryPath()); err != nil {
		return nil, err
	}
	options, err := faces.SessionOptions()
	if err != nil {
		return nil, err
	}
	defer options.Destroy()
	session, err := ort.NewDynamicAdvancedSessionWithONNXData(
		model, []string{"pixel_values"}, []string{"image_embeds"}, options)
	if err != nil {
		return nil, fmt.Errorf("loading the search model: %w", err)
	}
	return &ImageEncoder{session: session}, nil
}

func (e *ImageEncoder) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.session.Destroy()
}

// Encode returns the L2-normalized vector of a photo.
func (e *ImageEncoder) Encode(img image.Image) ([]float32, error) {
	pixels, err := ort.NewTensor(ort.NewShape(1, 3, clipSize, clipSize), clipPixels(img))
	if err != nil {
		return nil, fmt.Errorf("creating image tensor: %w", err)
	}
	defer pixels.Destroy()

	e.mu.Lock()
	defer e.mu.Unlock()
	outputs := []ort.Value{nil}
	if err := e.session.Run([]ort.Value{pixels}, outputs); err != nil {
		return nil, fmt.Errorf("running the search model: %w", err)
	}
	defer outputs[0].Destroy()

	tensor, ok := outputs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("the search model did not return float vectors")
	}
	return normalize(tensor.GetData())
}

// clipPixels is the middle square of the photo at 224 pixels, planar RGB.
func clipPixels(img image.Image) []float32 {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x, y := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	square := image.NewRGBA(image.Rect(0, 0, clipSize, clipSize))
	draw.CatmullRom.Scale(square, square.Bounds(), img, image.Rect(x, y, x+side, y+side), draw.Src, nil)

	const plane = clipSize * clipSize
	out := make([]float32, 3*plane)
	for i := range plane {
		for c := range 3 {
			out[c*plane+i] = (float32(square.Pix[4*i+c])/255 - clipMean[c]) / clipStd[c]
		}
	}
	return out
}
