package search

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
)

// The files of CLIP ViT-B/32 that packaging/fetch-models.sh downloads. The
// image half runs here and in the app; the rest, the multilingual text half,
// only in the app, which gets all of them from the server.
const (
	ImageModelFile = "clip_vision.onnx"
	TextModelFile  = "clip_text.onnx"
	TextDenseFile  = "clip_dense.safetensors"
	VocabFile      = "clip_vocab.txt"

	ImageModelHash = "b95448754a6ae56964ec80c570c80bb9863787ee85f51b664abed8c0e5f22a7a"
)

// ReadModel returns a model file, checking its SHA-256.
func ReadModel(path, hash string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading model: %w", err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != hash {
		return nil, fmt.Errorf("%s is not the expected model", path)
	}
	return data, nil
}

// ModelsDir finds the folder of the search model. It looks, in order, at:
//
//  1. the UMBELA_SEARCH_MODELS environment variable,
//  2. a models folder next to the executable,
//  3. /usr/lib/umbela/models and /usr/local/lib/umbela/models.
func ModelsDir() (string, error) {
	var dirs []string
	if dir := os.Getenv("UMBELA_SEARCH_MODELS"); dir != "" {
		dirs = []string{dir}
	} else {
		if exe, err := os.Executable(); err == nil {
			dirs = append(dirs, filepath.Join(filepath.Dir(exe), "models"))
		}
		if runtime.GOOS != "windows" {
			dirs = append(dirs, "/usr/lib/umbela/models", "/usr/local/lib/umbela/models")
		}
	}

	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, ImageModelFile)); err == nil {
			return dir, nil
		}
	}
	return "", errors.New("search model not found, set UMBELA_SEARCH_MODELS to its folder")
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
