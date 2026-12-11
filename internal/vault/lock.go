package vault

import (
	"fmt"

	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/db"
)

// Acquire marks the start of a request that uses the vault. While the returned
// release function has not been called, Lock waits, so the database is never
// closed in the middle of a query or a stream. It returns ErrLocked if the
// vault is locked.
func (v *Vault) Acquire() (release func(), err error) {
	v.mu.RLock()
	if v.db == nil {
		v.mu.RUnlock()
		return nil, ErrLocked
	}
	return v.mu.RUnlock, nil
}

// Lock stops the worker, closes the database and zeroes the DEK.
func (v *Vault) Lock() error {
	v.StopBackgroundWorker()

	v.mu.Lock()
	defer v.mu.Unlock()

	if v.db == nil {
		return nil
	}
	v.closeSearchEngine()
	err := db.Close(v.db)
	v.db = nil
	crypto.CleanBytes(v.config.DEK)
	v.config.DEK = nil
	return err
}

// Unlocked tells if the database is open.
func (v *Vault) Unlocked() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.db != nil
}

// Unlock opens the vault with the KEK, which is not kept.
func (v *Vault) Unlock(kek []byte) error {
	cfg, err := config.LoadVaultConfig(v.path, kek)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPassword, err)
	}

	v.mu.Lock()
	if v.db != nil { // already open: the KEK was valid, nothing else to do
		v.mu.Unlock()
		crypto.CleanBytes(cfg.DEK)
		return nil
	}
	database, err := db.InitDB(v.path, cfg.DEK)
	if err != nil {
		v.mu.Unlock()
		crypto.CleanBytes(cfg.DEK)
		return err
	}
	v.db = database
	v.config = cfg
	v.mu.Unlock()

	v.background.Resume()
	return nil
}
