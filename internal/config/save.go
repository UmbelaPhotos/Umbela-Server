package config

import (
	"encoding/json"
	"fmt"
	"os"
	"umbela-server/internal/crypto"
)

func saveEncrypted(targetPath string, data any, KEK []byte) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encoding json: %w", err)
	}
	defer crypto.CleanBytes(jsonData)

	encryptedBytes, err := crypto.EncryptGCM(jsonData, KEK)
	if err != nil {
		return fmt.Errorf("encrypting config: %w", err)
	}
	defer crypto.CleanBytes(encryptedBytes)

	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, encryptedBytes, 0600); err != nil {
		return err
	}
	return os.Rename(tmpPath, targetPath)
}