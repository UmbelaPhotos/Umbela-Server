# ai

The runner that applies every AI model to the library, and the code to add your own models.

## The runner

`Runner` runs the models; the [background worker](../background/README.md) decides when. `Tasks` lists one task per model with the models selected right now, in this order:

1. **Face recognition** ([internal/faces](../faces/README.md)).
2. **Search**: the vector of each photo for text search ([internal/search](../search)).
3. **Detection and classification**: every model added with `add-ai-model`.

`Step` processes a batch of **20** photos of a task, one at a time. Photos added while it runs are picked up on the next step, so uploads from the phone are analyzed without restarting anything.

- Each task remembers which model produced its results (by hash). If you select another model, its photos become pending again.
- A model that fails to load or run is reported once and set aside until another model is selected; the other tasks continue.
- A photo that cannot be read is marked as processed, so it is not retried forever.

## Files

| File | Responsibility |
|---|---|
| `runner.go` | The tasks and the batches described above. |
| `selector.go` | Which face models are in use (bundled or yours) and their thresholds. Reads model files and checks their SHA-256. |
| `add.go` | `umbela-cli add-ai-model`: checks that a model works and saves it. Replacing a face model deletes the people, after asking. |
| `yolo.go` | Loads an Ultralytics model and reads its task, classes and input size from the metadata. |
| `detection.go` | Letterbox, boxes above the threshold and suppression of overlapping boxes of a class. |
| `classification.go` | Center crop and the most likely classes (up to 5). |
| `labeler.go` | Saves the boxes and labels of a detection or classification model. |

Model files stay where you added them: Umbela stores the path and the hash, and refuses a file whose content changed.

## Search

`internal/search` turns photos and sentences into vectors with SigLIP 2 and compares them by cosine similarity. A search goes through the vectors of the selected model in batches and keeps the best ones; when people are chosen, only photos where all of them appear are compared. There is no vector index: this is fast enough for a personal library, and the vectors stay inside the encrypted database.

The model formats are in [docs/ai-models.md](../../docs/ai-models.md).
