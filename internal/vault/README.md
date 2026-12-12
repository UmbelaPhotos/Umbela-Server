# vault

A Vault is one user's library: an encrypted folder in `~/.umbela/<uuid>/` and everything that can be done with it. The API handlers only call methods of `Vault`; they never touch the database or the files directly.

## Lifecycle

```text
FindUserFolder(KEK) ──▶ NewVault ──▶ Unlock ◀──▶ Lock ──▶ ShutDown
                           (locked)    (serving)
```

- `FindUserFolder` tries the KEK on the `serverKey.bin` of each folder (it holds no DEK). That is how a Vault is found without storing the username anywhere.
- `NewVault` with no config (the server) starts locked. The CLI commands pass the config and call `SetUp`, which opens the database.
- `Lock` stops the background worker, waits for the requests in progress, closes the database and zeroes the DEK. libvips is started with the first image (upload or `add`) and stays up, because it cannot be restarted reliably.
- `Unlock` decrypts `vault.bin` with the KEK (an invalid KEK fails here), opens the database and starts the background worker. The KEK is not kept.
- The server locks the Vault when no session is valid and the background worker has nothing left to do (`autolock` in `internal/api/server`).

## Concurrency

`mu` guards the database and the DEK. Every request calls `Acquire`, which takes it for reading and returns `ErrLocked` if the Vault is locked; `Lock` and `Unlock` take it for writing. This is what keeps the database from being closed in the middle of a query or a stream.

The background worker runs in its own goroutine (`background.go`, run by `background.Service`); see [internal/background](../background/README.md). Photos stay in the trash for `TrashRetention` (30 days), then the worker erases them.

## Files

| File | Responsibility |
|---|---|
| `vault.go` | The `Vault` type, `SetUp` and `ShutDown`. |
| `find.go` | `FindUserFolder`. |
| `lock.go` | `Acquire`, `Lock` and `Unlock`. |
| `background.go` | Builds the background worker with what it needs from the Vault and starts or stops it. |
| `add_photos.go` | `umbela-cli add`: scans a folder or ZIP and ingests it. |
| `upload.go` | Phone backup: `MissingHashes` (which photos the server lacks) and `UploadPhoto`. |
| `stream.go` | Decrypts a thumbnail, intermediate or original and sends it in chunks. Also favorites. |
| `timeline.go` | Timeline pages with a cursor (`captured_at` + id) and the month buckets. |
| `albums.go`, `people.go`, `details.go` | Albums, people and the details of a photo. |
| `search.go`, `ai.go` | Text search and the AI models (list, switch, results of a photo). |
| `errors.go` | Errors that the API turns into status codes. |

Each image is stored three times, all encrypted with the DEK: the original in `images/`, a JPEG 1080 px wide (quality 80) in `inters/` and a WebP 320 px wide (quality 50) in `thumbs/`. The app shows the thumbnail in the grids and the intermediate in the viewer, and asks for the original only when it is needed.
