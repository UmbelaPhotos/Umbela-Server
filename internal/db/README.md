# db

Opens the encrypted database of a Vault and creates its tables. The structs of each table are in `internal/models`, and the queries in `internal/storage` (one repository per area: photos, albums, faces, search, AI).

## The database

- **SQLCipher** (`go-sqlcipher`) with the DEK as the raw key and 4096-byte pages: the whole file, `database.db`, is encrypted.
- **WAL** mode, foreign keys on, a 5-second busy timeout and a single open connection.
- [Bun](https://bun.uptrace.dev) as the ORM.
- `Close` copies the WAL into the main file (`wal_checkpoint(TRUNCATE)`) before closing, so no `-wal` or `-shm` file is left next to it.

## Tables

`runMigrations` creates the tables that do not exist yet. There are no migrations for changed tables: Umbela has no users to keep data for yet, so an old test Vault has to be created again after a schema change.

| Table | Purpose |
|---|---|
| `photos` | One row per photo: SHA-256 (unique), paths of the three encrypted versions, capture date (Unix UTC), coordinates, size, blurhash, EXIF fields, favorite and `faces_scanned_at` (0 = not scanned yet). |
| `faces` | One row per **person**: optional name, cover photo, the centroid of their faces and how many faces it averages. |
| `photo_faces` | Where each person appears: the box (relative, from 0 to 1), the confidence and the vector of that face. |
| `albums`, `album_photos` | Albums with an optional cover, and which photos each one has. |
| `photo_vectors` | The search vector of each photo, by model. |
| `ai_models` | Models added with `add-ai-model`: path, SHA-256, type, threshold, whether it replaces the bundled one, whether its results are shown, and an optional album to limit it to. |
| `model_runs` | Which photos each model already processed, even when it found nothing. |
| `photo_detections`, `photo_classifications` | Results of the detection and classification models. |

```mermaid
erDiagram
    PHOTOS ||--o{ PHOTO_FACES : contains
    FACES  ||--o{ PHOTO_FACES : appears_in
    PHOTOS ||--o{ ALBUM_PHOTOS : belongs_to
    ALBUMS ||--o{ ALBUM_PHOTOS : groups
    PHOTOS ||--o{ PHOTO_VECTORS : indexed_as
    PHOTOS ||--o{ MODEL_RUNS : processed_by
    PHOTOS ||--o{ PHOTO_DETECTIONS : has
    PHOTOS ||--o{ PHOTO_CLASSIFICATIONS : has
    ALBUMS |o--o{ AI_MODELS : limits
```

Deleting a photo (`PhotoRepository.Delete`) removes it from albums and people and clears it as a cover in one transaction; its vectors and AI results go with it through `ON DELETE CASCADE`, and the Vault then deletes its three files. Vectors and AI results carry the hash of the model that produced them, so the search ignores vectors of a model that is no longer selected.
