# ai

The detection and classification models the user adds with `umbela-cli add-ai-model` ([format](../../docs/ai-models.md)). `umbela-cli add` and `apply-ai` run them here; the app does the same on the phone ([what goes where](../vault)).

`Labeler` loads an Ultralytics model exported to ONNX and returns the boxes or classes it sees in a photo.

`add.go`, `runner.go` and `selector.go` are from before the library was encrypted end to end, and are left out behind the `ai` build tag.
