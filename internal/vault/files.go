package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"uuid"
)

// path only accepts a UUID as a name, so it cannot leave the files folder.
func (v *Vault) path(name string) (string, error) {
	id, err := uuid.Parse(name)
	if err != nil || id.String() != name {
		return "", ErrInvalidName
	}
	return filepath.Join(v.files, name+".umb"), nil
}

// find returns where the file of a path is: the files folder or a previous one.
func (v *Vault) find(path string) (string, bool) {
	for _, dir := range append([]string{v.files}, v.old...) {
		found := filepath.Join(dir, filepath.Base(path))
		if _, err := os.Stat(found); err == nil {
			return found, true
		}
	}
	return path, false
}

// CheckName tells if a name can be used for a file.
func (v *Vault) CheckName(name string) error {
	_, err := v.path(name)
	return err
}

// WriteFile stores an already encrypted file. It never overwrites.
func (v *Vault) WriteFile(name string, data []byte) error {
	path, err := v.path(name)
	if err != nil {
		return err
	}
	if _, ok := v.find(path); ok {
		return ErrFileExists
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("writing file: %w", err)
	}
	return os.Rename(tmp, path)
}

func (v *Vault) ReadFile(name string) ([]byte, error) {
	path, err := v.path(name)
	if err != nil {
		return nil, err
	}
	path, _ = v.find(path)
	return os.ReadFile(path)
}

// RemoveFile erases a file; one that is not there is not an error.
func (v *Vault) RemoveFile(name string) error {
	path, err := v.path(name)
	if err != nil {
		return err
	}
	path, _ = v.find(path)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
