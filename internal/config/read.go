package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"umbela-server/internal/crypto"
)
func readHelper[T any](path string, KEK []byte) (*T, error) {
	name := filepath.Base(path)
	fileBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", name, err)
	}

	if len(fileBytes) < 12 {
		return nil, fmt.Errorf("insufficient number of bytes in %s", name)
	}

	decryptedBytes, err := crypto.DecryptGCM(fileBytes, KEK)
	if err != nil {
		return nil, fmt.Errorf("decrypting %s: %w", name, err)
	}
	defer crypto.CleanBytes(decryptedBytes)

	var cfg T
	if err := json.Unmarshal(decryptedBytes, &cfg); err != nil {
		return nil, fmt.Errorf("%s json unmarshal: %w", name, err)
	}

	return &cfg, nil
}