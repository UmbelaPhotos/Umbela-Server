package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"umbela-server/internal/crypto"
)
func readHelper[T any](dataDir string, name string, KEK []byte) (*T, error) {
	configPath := filepath.Join(dataDir, name)
	fileBytes, err := os.ReadFile(configPath)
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