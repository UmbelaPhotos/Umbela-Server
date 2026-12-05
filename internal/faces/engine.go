// Package faces detects faces in photos and turns them into embeddings, using
// YuNet (detection) and AdaFace (recognition) through ONNX Runtime.
//
// The models are embedded in the binary. ONNX Runtime itself is a shared
// library that must be available at run time.
package faces

import (
	"cmp"
	_ "embed"
	"fmt"
	"image"
)

//go:embed models/yunet/yunet.onnx
var yunetModel []byte

//go:embed models/AdaFace/adaface_ir_18.onnx
var adafaceModel []byte

// Engine holds the loaded models. It is safe for concurrent use, although
// calls to the same model are serialized.
type Engine struct {
	detector   *detector
	embedder   *embedder
	thresholds Thresholds
}

// Thresholds replace the default ones; 0 keeps the default.
type Thresholds struct {
	// Detection is the minimum score of a face.
	Detection float32
	// Match is the minimum similarity of two faces of the same person.
	Match float32
}

// NewEngine loads the bundled models. ortLibPath is the path to the ONNX
// Runtime shared library (libonnxruntime.so, .dylib or onnxruntime.dll). If
// empty, the library is looked up by its default name.
func NewEngine(ortLibPath string) (*Engine, error) {
	return NewEngineWith(ortLibPath, nil, nil, Thresholds{})
}

// NewEngineWith is NewEngine with other models; nil means the bundled one. A
// detector needs the outputs of YuNet and an embedder the input of AdaFace.
func NewEngineWith(ortLibPath string, detectorModel, embedderModel []byte, thresholds Thresholds) (*Engine, error) {
	if detectorModel == nil {
		detectorModel = yunetModel
	}
	if embedderModel == nil {
		embedderModel = adafaceModel
	}
	if err := InitRuntime(ortLibPath); err != nil {
		return nil, err
	}

	det, err := newDetector(detectorModel, cmp.Or(thresholds.Detection, scoreThreshold))
	if err != nil {
		return nil, fmt.Errorf("loading face detector: %w", err)
	}
	emb, err := newEmbedder(embedderModel)
	if err != nil {
		det.close()
		return nil, fmt.Errorf("loading face embedder: %w", err)
	}
	return &Engine{detector: det, embedder: emb, thresholds: thresholds}, nil
}

// Close frees the models. The ONNX Runtime stays up, other models use it.
func (e *Engine) Close() error {
	e.detector.close()
	e.embedder.close()
	return nil
}

// Detect returns the faces found in img, best score first.
func (e *Engine) Detect(img image.Image) ([]Detection, error) {
	return e.detector.detect(img)
}

// Embed aligns the detected face and returns its embedding.
func (e *Engine) Embed(img image.Image, d Detection) ([]float32, error) {
	return e.embedder.embed(alignFace(img, d.Landmarks))
}

// Analyze detects every face in img and computes its embedding.
func (e *Engine) Analyze(img image.Image) ([]Face, error) {
	dets, err := e.Detect(img)
	if err != nil {
		return nil, err
	}
	faces := make([]Face, 0, len(dets))
	for _, d := range dets {
		emb, err := e.Embed(img, d)
		if err != nil {
			return nil, err
		}
		faces = append(faces, Face{Detection: d, Embedding: emb})
	}
	return faces, nil
}
