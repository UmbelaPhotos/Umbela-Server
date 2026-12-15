# ingestion

Turns files on disk into encrypted photos of the Vault. Used by `umbela-cli add`; photos from the phone are encrypted by the app and never pass through here.

## Steps

1. **Scan** (`scanner.go`): `ScanDirectory` extracts the ZIP files it finds, walks the folder and groups each image with its Google Takeout `.json`, if any. The name of the folder becomes the album, unless `--no-albums` is used. Supported files: `.jpg`, `.jpeg`, `.png`, `.heic`, `.webp`.
2. **Ingest** (`ingest.go`): eight workers process the groups in parallel, with a progress bar. For each image:
   1. Its id, from the SHA-256 of the file. If the Vault already has it, it is skipped, but still added to the album.
   2. Metadata from the Takeout `.json` or from the EXIF: date, place, title, description and author.
   3. libvips creates the thumbnail (WebP, 320 px wide), the 1080 px version (JPEG) and the blurhash ([internal/image](../image)).
3. **Save** ([internal/vault](../vault), `add_photos.go`): `ingestion` hands each photo to a `Saver`, which the vault implements. The three files are encrypted and written with random names, and then the row with the metadata. If the row cannot be written, the files are removed. Albums are rows too, and each photo lists the ones it is in.

## Temporary files

ZIP files are extracted into a temporary `umbela-extract-*` folder **inside the folder being imported**. It is deleted afterwards, but the content is in plaintext on disk for that time.
