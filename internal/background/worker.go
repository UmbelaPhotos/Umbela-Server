// Package background runs the tasks the server leaves for later.
package background

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"umbela-server/internal/ai"
)

const idle = 30 * time.Second

// Kind is the type of a task.
type Kind int

const (
	KindTrash Kind = iota + 1
	KindAI
)

// Task is an entry of the queue.
type Task struct {
	Kind Kind
	Name string
	// A failed task waits until Version changes or Retry passes.
	Version string
	Retry   time.Duration

	ai ai.Task
}

// Worker runs the tasks one at a time. A new task needs a Kind, an entry in
// queue and a case in run.
type Worker struct {
	AI    *ai.Runner
	Trash Trash

	failed map[string]failure // by task name
	busy   atomic.Bool
}

type failure struct {
	version string
	at      time.Time
}

const purgeBatch = 20

// Run does the pending work until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) error {
	w.failed = map[string]failure{}
	w.busy.Store(true)
	defer w.busy.Store(false)
	w.AI.Start(ctx)
	defer w.AI.Close()

	for ctx.Err() == nil {
		busy, err := w.step(ctx)
		w.busy.Store(busy)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		if !busy {
			select {
			case <-ctx.Done():
			case <-time.After(idle):
			}
		}
	}
	return nil
}

// Busy tells if the last step found work.
func (w *Worker) Busy() bool { return w.busy.Load() }

// queue lists the tasks by priority.
func (w *Worker) queue(ctx context.Context) ([]Task, error) {
	tasks := []Task{{Kind: KindTrash, Name: "Trash", Retry: time.Hour}}

	models, err := w.AI.Tasks(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		tasks = append(tasks, Task{Kind: KindAI, Name: m.Name, Version: m.Model, ai: m})
	}
	return tasks, nil
}

// step runs the first task that has work.
func (w *Worker) step(ctx context.Context) (bool, error) {
	tasks, err := w.queue(ctx)
	if err != nil {
		return false, err
	}
	for _, t := range tasks {
		if w.setAside(t) {
			continue
		}
		worked, err := w.run(ctx, t)
		if err != nil && ctx.Err() == nil {
			fmt.Printf("%s is off: %v\n", t.Name, err)
			w.failed[t.Name] = failure{t.Version, time.Now()}
			return true, nil
		}
		if worked {
			return true, nil
		}
	}
	return false, nil
}

// run sends the task to its code and reports whether it had work.
func (w *Worker) run(ctx context.Context, t Task) (bool, error) {
	switch t.Kind {
	case KindTrash:
		n, err := w.Trash.Purge(ctx, purgeBatch)
		if n > 0 {
			fmt.Printf("Trash: %d photos erased\n", n)
		}
		return n > 0, err
	case KindAI:
		return w.AI.Step(ctx, t.ai)
	}
	return false, fmt.Errorf("unknown kind of task %d", t.Kind)
}

func (w *Worker) setAside(t Task) bool {
	f, ok := w.failed[t.Name]
	if !ok || f.version != t.Version {
		return false
	}
	return t.Retry == 0 || time.Since(f.at) < t.Retry
}
