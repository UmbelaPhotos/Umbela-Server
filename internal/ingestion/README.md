# ingestion

Turns files on disk into photos of the Vault. Used by `umbela-cli add` and by the phone backup (`UploadPhoto`).

## Steps

1. **Scan** (`scanner.go`): `ScanDirectory` extracts the ZIP files it finds, walks the folder and groups each image with its Google Takeout `.json`, if any. The name of the folder becomes the album, unless `--no-albums` is used. Supported files: `.jpg`, `.jpeg`, `.png`, `.heic`, `.webp`.
2. **Ingest** (`ingest.go`): eight workers process the groups in parallel, with a progress bar. For each image:
   1. SHA-256 of the file. If it is already in the Vault it is skipped, but still added to the album.
   2. Metadata from the Takeout `.json` or from the EXIF: date, place, title, description and author. For a phone upload without a date, the date the phone sends is used.
   3. libvips creates the thumbnail, the intermediate version and the blurhash ([internal/image](../image)).
   4. The original is encrypted with the DEK and saved with a random name.
   5. The photo is saved in the database. If that fails, the files written are removed.

`IngestFile` does the same for a single file and is what the phone backup uses.

## Temporary files

ZIP files are extracted into a temporary `umbela-extract-*` folder **inside the folder being imported**, and phone uploads are written to the system's temporary folder while they are processed. Both are deleted afterwards, but the content is in plaintext on disk for that time.
