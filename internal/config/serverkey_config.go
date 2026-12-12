package config

import (
	"fmt"
	"os"
	"path/filepath"
	"umbela-server/internal/crypto"
)

const serverKeyConfigName = "serverKey.bin"

type ServerKeyConfig struct {
	DataDir     string `json:"data_dir"`
	SK			[]byte `json:"SK"`
	PreSK		[]byte `json:"PreSK"`
}

// DefaultConfig returns the configuration with the user home paths.
func DefaultServerKeyConfig(userPath string) (*ServerKeyConfig, error) {
	if err := os.MkdirAll(userPath, 0700); err != nil {
		return nil, fmt.Errorf("creating user dir: %w", err)
	}

	info, err := os.Stat(userPath)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("path: %s exists but is not valid", userPath)
	}

	SK, err := crypto.RandomBytes(32)
	if err != nil {
		return nil, fmt.Errorf("creating SK: %w", err)
	}

	return &ServerKeyConfig{
			DataDir:   userPath,
			SK:		   SK,
		}, nil
}

func (k *ServerKeyConfig) Save(KEK []byte) error {
	path := filepath.Join(k.DataDir, serverKeyConfigName)
	return saveEncrypted(path, k, KEK)
}

func LoadServerKeyConfig(dataDir string, KEK []byte) (*ServerKeyConfig, error) {
	return readHelper[ServerKeyConfig](dataDir, serverKeyConfigName, KEK)
}