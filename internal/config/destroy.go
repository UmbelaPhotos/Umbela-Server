package config

import (
	"errors"
	"os"
	"path/filepath"
)

// DestroyKeys wipes vault.bin and serverKey.bin. Without the DEK the photos are lost for good.
func DestroyKeys(dataDir string) error {
	var errs []error
	for _, name := range []string{vaultConfigName, serverKeyConfigName} {
		path := filepath.Join(dataDir, name)
		errs = append(errs, wipeFile(path), wipeFile(path+".tmp"))
	}
	return errors.Join(errs...)
}

// wipeFile overwrites the file with zeros before removing it.
func wipeFile(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(make([]byte, info.Size()))
	err = errors.Join(err, file.Sync(), file.Close())
	return errors.Join(err, os.Remove(path))
}
