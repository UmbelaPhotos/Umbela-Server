package search

import (
	"errors"
	"fmt"
	"image"
	"math"
	"sync"

	"umbela-server/internal/crypto"
	"umbela-server/internal/faces"

	ort "github.com/yalue/onnxruntime_go"
	"golang.org/x/image/draw"
)

const imageSize = 224

// Engine runs the search model. It is loaded on first use and is safe for
// concurrent use.
type Engine struct {
	path string
	// ID is the hash of the model file: vectors of other models are ignored.
	ID string

	mu        sync.Mutex
	session   *ort.DynamicAdvancedSession
	tokenizer *tokenizer
}

// NewEngine takes a model file that has its tokenizer next to it.
func NewEngine(path string) (*Engine, error) {
	id, err := crypto.ComputeSHA256File(path)
	if err != nil {
		return nil, fmt.Errorf("hashing the search model: %w", err)
	}
	return &Engine{path: path, ID: id}, nil
}

// Check loads the model and runs both of its halves once.
func (e *Engine) Check() error {
	picture, err := e.EncodeImage(image.NewRGBA(image.Rect(0, 0, imageSize, imageSize)))
	if err != nil {
		return err
	}
	text, err := e.EncodeText("photo")
	if err != nil {
		return err
	}
	if len(picture) != len(text) {
		return fmt.Errorf("the image vector has %d values and the text one %d", len(picture), len(text))
	}
	return nil
}

func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != nil {
		e.session.Destroy()
		e.session = nil
	}
	e.tokenizer = nil
}

// EncodeImage returns the L2-normalized vector of a photo.
func (e *Engine) EncodeImage(img image.Image) ([]float32, error) {
	scaled := image.NewRGBA(image.Rect(0, 0, imageSize, imageSize))
	draw.BiLinear.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)

	// RGB, planar, from -1 to 1.
	const plane = imageSize * imageSize
	pixels := make([]float32, 3*plane)
	for i := range plane {
		for c := range 3 {
			pixels[c*plane+i] = float32(scaled.Pix[4*i+c])/127.5 - 1
		}
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.load(); err != nil {
		return nil, err
	}
	// The model takes both inputs; an empty batch skips the text half.
	return e.run(ort.NewShape(0, maxTokens), nil, ort.NewShape(1, 3, imageSize, imageSize), pixels, 1)
}

// EncodeText returns the L2-normalized vector of a sentence.
func (e *Engine) EncodeText(text string) ([]float32, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.load(); err != nil {
		return nil, err
	}
	return e.run(ort.NewShape(1, maxTokens), e.tokenizer.encode(text), ort.NewShape(0, 3, imageSize, imageSize), nil, 0)
}

func (e *Engine) load() error {
	if e.session != nil {
		return nil
	}
	if err := faces.InitRuntime(faces.LibraryPath()); err != nil {
		return err
	}
	tok, err := loadTokenizer(TokenizerPath(e.path))
	if err != nil {
		return err
	}
	session, err := ort.NewDynamicAdvancedSession(
		e.path,
		[]string{"input_ids", "pixel_values"},
		[]string{"text_embeds", "image_embeds"},
		nil,
	)
	if err != nil {
		return fmt.Errorf("loading the search model: %w", err)
	}
	e.session, e.tokenizer = session, tok
	return nil
}

// run executes the model and returns the output number want, normalized.
func (e *Engine) run(textShape ort.Shape, ids []int64, imageShape ort.Shape, pixels []float32, want int) ([]float32, error) {
	text, err := ort.NewTensor(textShape, ids)
	if err != nil {
		return nil, fmt.Errorf("creating text tensor: %w", err)
	}
	defer text.Destroy()
	picture, err := ort.NewTensor(imageShape, pixels)
	if err != nil {
		return nil, fmt.Errorf("creating image tensor: %w", err)
	}
	defer picture.Destroy()

	outputs := []ort.Value{nil, nil}
	if err := e.session.Run([]ort.Value{text, picture}, outputs); err != nil {
		return nil, fmt.Errorf("running the search model: %w", err)
	}
	defer func() {
		for _, o := range outputs {
			o.Destroy()
		}
	}()

	tensor, ok := outputs[want].(*ort.Tensor[float32])
	if !ok {
		return nil, errors.New("the search model did not return float vectors")
	}
	return normalize(tensor.GetData())
}

func normalize(v []float32) ([]float32, error) {
	var norm float64
	for _, x := range v {
		norm += float64(x) * float64(x)
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return nil, errors.New("the search model returned a zero vector")
	}
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(float64(x) / norm)
	}
	return out, nil
}
