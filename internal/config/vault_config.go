package config

import (
	"fmt"
	"os"
	"path/filepath"
	"umbela-server/internal/crypto"
)

const vaultConfigName = "vault.bin"

type VaultConfig struct {
	DataDir     string `json:"data_dir"`
	DEK         []byte `json:"encrypted_dek"`
	ImageDir    string `json:"image_dir"`
	ThumbsDir   string `json:"thumbs_dir"`
	IntersDir	string `json:"inters_dir"`
	DBPath      string `json:"db_path"`
	ThumbWidth  int    `json:"thumb_width"`
	ThumbHeight int    `json:"thumb_height"`
}

// DefaultConfig returns the configuration with the user home paths.
func DefaultVaultConfig(userPath string) (*VaultConfig, error) {
	if err := os.MkdirAll(userPath, 0700); err != nil {
		return nil, fmt.Errorf("creating user dir: %w", err)
	}

	info, err := os.Stat(userPath)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("path: %s exists but is not valid", userPath)
	}

	DEK, err := crypto.RandomBytes(32)
	if err != nil {
		return nil, fmt.Errorf("creating DEK: %w", err)
	}

	return &VaultConfig{
			DEK:       DEK,
			DataDir:   userPath,
			ImageDir:  filepath.Join(userPath, "images"),
			ThumbsDir: filepath.Join(userPath, "thumbs"),
			IntersDir: filepath.Join(userPath, "inters"),
			DBPath:    filepath.Join(userPath, "umbela.db"),
		}, nil
}

func (v *VaultConfig) Save(KEK []byte) error {
	path := filepath.Join(v.DataDir, vaultConfigName)
	return saveEncrypted(path, v, KEK)
}

func LoadVaultConfig(dataDir string, KEK []byte) (*VaultConfig, error) {
	return readHelper[VaultConfig](dataDir, vaultConfigName, KEK)
}