package vault

import (
	"path/filepath"
	"strings"
	"umbela-server/internal/config"
)

// FindUser returns the path, without extension, of the key file that opens with
// the KEK.
func FindUser(KEK []byte) (string, error) {
	umbelaDir, err := config.UmbelaDir()
	if err != nil {
		return "", err
	}

	paths, err := filepath.Glob(filepath.Join(umbelaDir, "*.bin"))
	if err != nil {
		return "", err
	}

	for _, path := range paths {
		userPath := strings.TrimSuffix(path, ".bin")
		if _, err := config.LoadServerKeyConfig(userPath, KEK); err != nil {
			continue
		}
		return userPath, nil
	}

	return "", ErrUserNotFound
}
