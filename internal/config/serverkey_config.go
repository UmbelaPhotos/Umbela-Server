package config

import (
	"fmt"
	"os"
	"path/filepath"
	"uuid"
	"umbela-server/internal/crypto"
)

const serverKeyConfigExt = ".bin"

type ServerKeyConfig struct {
	// Path of the user files without extension: ~/.umbela/<uuid>.
	DataDir     string `json:"data_dir"`
	// Where server.bin is.
	ServerPath  string `json:"server_path"`
	SK			[]byte `json:"SK"`
	PreSK		[]byte `json:"PreSK"`
}

// DefaultConfig returns the configuration with the user home paths.
func DefaultServerKeyConfig(userPath string) (*ServerKeyConfig, error) {
	if err := os.MkdirAll(filepath.Dir(userPath), 0700); err != nil {
		return nil, fmt.Errorf("creating user dir: %w", err)
	}

	SK, err := crypto.RandomBytes(32)
	if err != nil {
		return nil, fmt.Errorf("creating SK: %w", err)
	}

	return &ServerKeyConfig{
			DataDir:   userPath,
			ServerPath: filepath.Join(serverDir(userPath), uuid.NewV4().String()+".bin"),
			SK:		   SK,
		}, nil
}

func (k *ServerKeyConfig) Save(KEK []byte) error {
	return saveEncrypted(k.DataDir+serverKeyConfigExt, k, KEK)
}

func LoadServerKeyConfig(userPath string, KEK []byte) (*ServerKeyConfig, error) {
	return readHelper[ServerKeyConfig](userPath+serverKeyConfigExt, KEK)
}