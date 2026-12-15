# background

> **Not running in this version:** the server cannot read the library. The app empties the old trash itself, with the same `TrashRetention`.

## Files

| File | Responsibility |
|---|---|
| `trash.go` | `Trash`: erases photos for good (the row and the three encrypted files), those whose time is over (`Purge`) or all of them (`Empty`). |
