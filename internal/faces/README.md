# faces

> **Not running in this version**, see [internal/ai](../ai/README.md).

Finds the faces in a photo and groups them by person. Everything runs locally with [ONNX Runtime](https://onnxruntime.ai) through `onnxruntime_go`.

## Pipeline

```text
photo ──▶ detector (YuNet) ──▶ 5 landmarks ──▶ align to 112×112 ──▶ embedder (AdaFace) ──▶ vector ──▶ person
```

| File | Step |
|---|---|
| `detector.go` | Runs YuNet and keeps the faces with a score of at least 0.9. |
| `align.go` | Moves the five landmarks (eyes, nose, mouth corners) onto the ArcFace template with a similarity transform. |
| `embedder.go` | Turns the aligned face into a normalized vector. |
| `engine.go` | `Engine` joins both models; `Analyze(img)` returns the boxes and vectors. |
| `people.go` | Matches each face with a person and merges people that are the same individual. |
| `scanner.go` | `Scanner`, the processor that the background worker calls photo by photo. |
| `runtime.go`, `library.go` | Starts ONNX Runtime once and finds its shared library. |
| `types.go` | Boxes, faces and the vector helpers (`Similarity`, `Merge`, encoding). |

YuNet and AdaFace IR-18 are embedded in the binary (`models/yunet` and `models/AdaFace`, each with its license). AdaFace alone weighs 92 MB, most of the size of the executable. Other models with the same inputs and outputs can replace them with `umbela-cli add-ai-model` (see [docs/ai-models.md](../../docs/ai-models.md)). Because they are aligned to the same template, ArcFace models work as embedders too.

AdaFace takes the aligned face in BGR with values from -1 to 1 and returns a vector of 512 values. The normalization is done in `embedder.go`, not in the model.

## How people are formed

Each person is a **centroid**: the mean of the vectors of their faces.

1. A face joins the most similar person if the cosine similarity with the centroid is at least **0.4** (a user model brings its own with `-t`). The centroid moves toward the new face.
2. Otherwise it starts a new person.
3. The same person cannot appear twice in one photo, so once a face takes a person, the other faces of that photo look for somebody else.
4. When the worker starts, and when there are no photos left to scan, `MergeSimilarPeople` joins people whose centroids are at least as similar as the threshold. The bigger group keeps its id. People that appear together in a photo, or that the user gave different names, are never merged.

Merging cannot be undone, which is why it only runs between centroids, which are less noisy than single faces.

The library path is taken from `UMBELA_ORT_LIB`, then next to the executable, then `/usr/lib/umbela` and `/usr/local/lib/umbela`. Without it, face recognition is turned off and the rest of the server keeps working. ONNX Runtime must be version 1.31.0, the one `onnxruntime_go` is built for.
