package vault

import (
	"context"
	"fmt"
	"time"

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

// Lock stops the AI worker, waits for the requests in progress, flushes and
// closes the database and zeroes the DEK in memory. The image processor stays
// up (libvips cannot be restarted reliably). Unlock brings the vault back.
func (v *Vault) Lock() error {
	v.StopAIWorker()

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

// Unlock checks the KEK by decrypting the config file with it, which also gives
// back the DEK, and reopens the database and the AI worker if the vault was
// locked. It returns ErrInvalidPassword when the KEK is wrong.
func (v *Vault) Unlock(kek []byte) error {
	cfg, err := config.Read(v.path, kek)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPassword, err)
	}
	dek := cfg.Vault.DEK

	v.mu.Lock()
	if v.db != nil { // already open: the KEK was valid, nothing else to do
		v.mu.Unlock()
		crypto.CleanBytes(dek)
		return nil
	}
	database, err := db.InitDB(v.path, dek)
	if err != nil {
		v.mu.Unlock()
		crypto.CleanBytes(dek)
		return err
	}
	v.db = database
	v.config.DEK = dek
	v.mu.Unlock()

	v.workerMu.Lock()
	v.startWorkerLocked()
	v.workerMu.Unlock()
	return nil
}

// StartAIWorker runs RunAIWorker in the background until parent is
// cancelled or the vault is locked. Unlock starts it again.
func (v *Vault) StartAIWorker(parent context.Context) {
	v.workerMu.Lock()
	defer v.workerMu.Unlock()
	v.workerParent = parent
	v.startWorkerLocked()
}

func (v *Vault) startWorkerLocked() {
	if v.workerDone != nil || v.workerParent == nil {
		return
	}
	ctx, cancel := context.WithCancel(v.workerParent)
	done := make(chan struct{})
	v.workerCancel, v.workerDone = cancel, done

	go func() {
		defer close(done)
		if err := v.RunAIWorker(ctx); err != nil && ctx.Err() == nil {
			fmt.Printf("The AI worker stopped: %v\n", err)
		}
	}()
}

// StopAIWorker stops the worker and waits up to 10 seconds for it.
func (v *Vault) StopAIWorker() {
	v.workerMu.Lock()
	cancel, done := v.workerCancel, v.workerDone
	v.workerCancel, v.workerDone = nil, nil
	v.workerMu.Unlock()

	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
}
