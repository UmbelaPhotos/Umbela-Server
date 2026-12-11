package vault

import (
	"context"

	"umbela-server/internal/ai"
	"umbela-server/internal/background"
)

// AttachBackgroundWorker lets Unlock start the tasks left for later, until
// parent is cancelled or the vault is locked.
func (v *Vault) AttachBackgroundWorker(parent context.Context) {
	v.background.New = v.newBackgroundWorker
	v.background.Attach(parent)
}

// BackgroundBusy tells if the background worker still has something to do.
func (v *Vault) BackgroundBusy() bool { return v.background.Busy() }

// StopBackgroundWorker stops the worker and waits for it.
func (v *Vault) StopBackgroundWorker() { v.background.Stop() }

// RunBackgroundWorker runs the worker in the caller's goroutine until ctx is
// cancelled. The vault must be set up before.
func (v *Vault) RunBackgroundWorker(ctx context.Context) error {
	return v.newBackgroundWorker().Run(ctx)
}

func (v *Vault) newBackgroundWorker() *background.Worker {
	return &background.Worker{
		AI:    &ai.Runner{DB: v.db, Open: v.openPhoto, Search: v.searchEngine},
		Trash: background.Trash{DB: v.db},
	}
}
