# vault

A Vault is one user's library: an encrypted folder in `~/.umbela/<uuid>/` and everything that can be done with it. The API handlers only call methods of `Vault`; they never touch the database or the files directly.

## Lifecycle

```text
FindUserFolder(KEK) ──▶ NewVault ──▶ SetUp ──▶ (serving) ──▶ ShutDown
                                       ▲          │
                                    Unlock ◀── Lock
```

- `FindUserFolder` tries the KEK on the `config.bin` of each folder. That is how a Vault is found without storing the username anywhere.
- `SetUp` starts libvips and opens the database with the DEK.
- `Lock` stops the AI worker, waits for the requests in progress, closes the database and zeroes the DEK. libvips stays up, because it cannot be restarted reliably.
- `Unlock` decrypts `config.bin` with the KEK (an invalid KEK fails here), reopens the database and starts the AI worker again.

## Concurrency

`mu` guards the database and the DEK. Every request calls `Acquire`, which takes it for reading and returns `ErrLocked` if the Vault is locked; `Lock` and `Unlock` take it for writing. This is what keeps the database from being closed in the middle of a query or a stream.

The AI worker runs in its own goroutine (`StartAIWorker` / `StopAIWorker`); see [internal/ai](../ai/README.md).

## Files

| File | Responsibility |
|---|---|
| `vault.go` | The `Vault` type, `SetUp` and `ShutDown`. |
| `find.go` | `FindUserFolder`. |
| `lock.go` | `Acquire`, `Lock`, `Unlock` and the AI worker lifecycle. |
| `add_photos.go` | `umbela-cli add`: scans a folder or ZIP and ingests it. |
| `upload.go` | Phone backup: `MissingHashes` (which photos the server lacks) and `UploadPhoto`. |
| `stream.go` | Decrypts a thumbnail, intermediate or original and sends it in chunks. Also favorites. |
| `timeline.go` | Timeline pages with a cursor (`captured_at` + id) and the month buckets. |
| `albums.go`, `people.go`, `details.go` | Albums, people and the details of a photo. |
| `search.go`, `ai.go` | Text search and the AI models (list, switch, results of a photo). |
| `errors.go` | Errors that the API turns into status codes. |

Each image is stored three times, all encrypted with the DEK: the original in `images/`, a JPEG 1080 px wide (quality 80) in `inters/` and a WebP 320 px wide (quality 50) in `thumbs/`. The app shows the thumbnail in the grids and the intermediate in the viewer, and asks for the original only when it is needed.
