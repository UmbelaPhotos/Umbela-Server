// Package search turns photos and sentences into vectors with SigLIP 2 and
// finds the photos closest to a sentence.
package search

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

const (
	ModelFile     = "model_uint8.onnx"
	tokenizerFile = "tokenizer.json"
)

// TokenizerPath is where the tokenizer of a model has to be.
func TokenizerPath(model string) string {
	return filepath.Join(filepath.Dir(model), tokenizerFile)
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
		_, modelErr := os.Stat(filepath.Join(dir, ModelFile))
		_, tokenizerErr := os.Stat(filepath.Join(dir, tokenizerFile))
		if modelErr == nil && tokenizerErr == nil {
			return dir, nil
		}
	}
	return "", errors.New("search model not found, set UMBELA_SEARCH_MODELS to its folder")
}
