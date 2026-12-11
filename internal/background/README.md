# background

The worker that does, one task at a time, what the server leaves for later. The Vault starts it when it is unlocked and stops it on `Lock` (see [internal/vault](../vault/README.md)).

## How it works

`Worker.Run` is a loop in a single goroutine. On every step it builds the queue, takes the first task that has work, does one batch and starts again. When nothing is left it waits **30 seconds**. There is no job table: each kind of task asks the database what is pending, so a restart loses nothing.

`run` sends each task to its code with a `switch` on its `Kind`:

| Kind | Does | Priority |
|---|---|---|
| `KindTrash` | Erases up to 20 photos whose `deleted_at` is older than `TrashRetention` (30 days): the row and the three encrypted files. | First |
| `KindAI` | One batch of a model ([internal/ai](../ai/README.md)): faces, search, detection and classification. | After |

A task that fails is reported and set aside until its `Version` changes (for AI, another model is selected) or until its `Retry` passes (the trash retries after an hour). The other tasks continue.

## Files

| File | Responsibility |
|---|---|
| `worker.go` | The queue, the loop and the `switch` on `Kind`. |
| `trash.go` | `Trash`: erases photos for good (the row and the three encrypted files), those whose time is over (`Purge`) or all of them (`Empty`). The Vault uses it for the manual deletes too. |
| `service.go` | `Service`: starts the worker when the Vault is unlocked and stops it on `Lock`. |

## Adding a task

1. Add a `Kind` in `worker.go`.
2. Put its tasks in `queue`, with a `Name` and, if it can be fixed by a change, a `Version` or a `Retry`.
3. Add a `case` in `run` that does one batch and reports whether there was work.

If it needs something of the Vault, pass it as a field of `Worker`, like `Trash` or `AI`. A task with a lot of code gets its own file, like `trash.go`.
