package server

import (
	"context"
	"fmt"
	"sync"
	"time"

	"umbela-server/internal/auth"
	"umbela-server/internal/vault"
)

const lockCheckEvery = 5 * time.Second

// autolock locks the vault when no session is valid and the worker is idle.
type autolock struct {
	v        *vault.Vault
	sessions *auth.SessionStore
	mu       sync.Mutex
}

// unlock opens the vault and creates a session.
func (a *autolock) unlock(kek []byte) (string, time.Time, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.v.Unlock(kek); err != nil {
		return "", time.Time{}, err
	}
	return a.sessions.Create(auth.SessionTTL)
}

// run checks the lock until ctx is cancelled.
func (a *autolock) run(ctx context.Context) {
	ticker := time.NewTicker(lockCheckEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.check()
		}
	}
}

func (a *autolock) check() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.v.Unlocked() || a.sessions.HasActiveSessions() || a.v.BackgroundBusy() {
		return
	}
	if err := a.v.Lock(); err != nil {
		fmt.Printf("locking the vault: %v\n", err)
	}
}
