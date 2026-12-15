//go:build ai

package search

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
)

const (
	maxTokens = 64 // the length the model was trained with
	eosID     = 1
)

// tokenizer is the byte-fallback BPE tokenizer of Gemma that SigLIP 2 uses.
type tokenizer struct {
	vocab map[string]int64
	ranks map[[2]string]int
}

func loadTokenizer(path string) (*tokenizer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading tokenizer: %w", err)
	}
	var file struct {
		Model struct {
			Vocab  map[string]int64 `json:"vocab"`
			Merges []mergePair      `json:"merges"`
		} `json:"model"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parsing tokenizer: %w", err)
	}
	if len(file.Model.Vocab) == 0 || len(file.Model.Merges) == 0 {
		return nil, fmt.Errorf("%s is not a Gemma tokenizer", path)
	}
	t := &tokenizer{vocab: file.Model.Vocab, ranks: make(map[[2]string]int, len(file.Model.Merges))}
	for i, m := range file.Model.Merges {
		t.ranks[m] = i
	}
	return t, nil
}

// mergePair reads a merge written as ["a", "b"] or as "a b".
type mergePair [2]string

func (m *mergePair) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '[' {
		return json.Unmarshal(data, (*[2]string)(m))
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	m[0], m[1], _ = strings.Cut(s, " ")
	return nil
}

// encode returns exactly maxTokens ids: the sentence, the end mark and padding.
func (t *tokenizer) encode(text string) []int64 {
	// The model was trained with lowercase text.
	text = strings.Join(strings.Fields(strings.ToLower(text)), " ")
	text = strings.ReplaceAll(text, " ", "▁")

	var parts []string
	for _, r := range text {
		s := string(r)
		if _, ok := t.vocab[s]; ok {
			parts = append(parts, s)
			continue
		}
		for _, b := range []byte(s) {
			parts = append(parts, fmt.Sprintf("<0x%02X>", b))
		}
	}

	// Join the pair with the best rank until no pair can be joined.
	for len(parts) > 1 {
		best, at := math.MaxInt, -1
		for i := 0; i < len(parts)-1; i++ {
			if rank, ok := t.ranks[[2]string{parts[i], parts[i+1]}]; ok && rank < best {
				best, at = rank, i
			}
		}
		if at < 0 {
			break
		}
		parts[at] += parts[at+1]
		parts = slices.Delete(parts, at+1, at+2)
	}

	ids := make([]int64, maxTokens) // padded with 0
	n := min(len(parts), maxTokens-1)
	for i, p := range parts[:n] {
		ids[i] = t.vocab[p]
	}
	ids[n] = eosID
	return ids
}
