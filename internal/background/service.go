package background

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Service keeps one Worker running while the vault is open.
type Service struct {
	// New builds the worker each time it starts.
	New func() *Worker

	mu     sync.Mutex
	parent context.Context
	cancel context.CancelFunc
	done   chan struct{}
	worker *Worker
}

// Attach sets the context the worker runs under.
func (s *Service) Attach(parent context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parent = parent
}

// Busy tells if the worker still has work.
func (s *Service) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.worker != nil && s.worker.Busy()
}

// Resume starts the worker if it is not running.
func (s *Service) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.startLocked()
}

func (s *Service) startLocked() {
	if s.done != nil || s.parent == nil || s.New == nil {
		return
	}
	ctx, cancel := context.WithCancel(s.parent)
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	worker := s.New()
	s.worker = worker

	go func() {
		defer close(done)
		if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
			fmt.Printf("The background worker stopped: %v\n", err)
		}
	}()
}

// Stop stops the worker and waits for it.
func (s *Service) Stop() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.cancel, s.done, s.worker = nil, nil, nil
	s.mu.Unlock()

	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
}
