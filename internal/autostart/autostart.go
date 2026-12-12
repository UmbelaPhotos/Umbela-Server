// Package autostart makes the server start every time the user logs in. The key it
// needs lives in the operating system keyring, never in a file of the user folder.
package autostart

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"github.com/zalando/go-keyring"
)

const service = "umbela-server"

// id names the startup program of a user folder, so every user has its own.
func id(userFolder string) string {
	sum := sha256.Sum256([]byte(userFolder))
	return hex.EncodeToString(sum[:6])
}

// Enable saves secret in the keyring and registers the program that runs at login:
// umbela-cli startup --boot userFolder.
func Enable(userFolder string, secret []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding executable: %w", err)
	}

	if err := keyring.Set(service, userFolder, base64.StdEncoding.EncodeToString(secret)); err != nil {
		return fmt.Errorf("saving key in the keyring: %w", err)
	}
	if err := register(id(userFolder), exe, userFolder); err != nil {
		keyring.Delete(service, userFolder)
		return fmt.Errorf("registering startup program: %w", err)
	}
	return nil
}

// Secret returns what Enable saved in the keyring.
func Secret(userFolder string) ([]byte, error) {
	encoded, err := keyring.Get(service, userFolder)
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(encoded)
}

// Disable removes the startup program and the key. It does nothing if there are none.
func Disable(userFolder string) error {
	if !registered(id(userFolder)) {
		keyring.Delete(service, userFolder) // a leftover key, if any
		return nil
	}

	var errs []error
	if err := unregister(id(userFolder)); err != nil {
		errs = append(errs, fmt.Errorf("removing startup program: %w", err))
	}
	if err := keyring.Delete(service, userFolder); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		errs = append(errs, fmt.Errorf("removing key from the keyring: %w", err))
	}
	return errors.Join(errs...)
}
