# db

Opens `<uuid>.db`, the SQLite database of a Vault, and creates its table. The rows are read and written by [internal/vault](../vault).

The file is not encrypted: what matters is inside `data`, which the app and `umbela-cli add` encrypt before it gets here ([internal/crypto](../crypto)).

- **WAL** mode, a 5-second busy timeout, a single open connection and immediate transactions, because `add` and the server can write at the same time.
- [Bun](https://bun.uptrace.dev) as the ORM.
- `Close` copies the WAL into the main file (`wal_checkpoint(TRUNCATE)`) before closing, so no `-wal` or `-shm` file is left next to it.

## The `items` table

One row per photo or album.

| Column | Contents |
|---|---|
| `seq` | `INTEGER PRIMARY KEY AUTOINCREMENT`: every write takes a new, never reused number. The app asks for what changed after the last one it saw. |
| `id` | Unique. |
| `deleted` | A deleted row stays, without data, so the other devices learn about it. |
| `data` | The encrypted `Item` of `item.proto`. |
| `ai_faces`, `ai_search`, `ai_labels` | `NULL` if it is not a photo, 0 while a kind of model has not processed it. |

There are no migrations: Umbela has no users to keep data for yet, so an old test Vault has to be created again after a schema change.
