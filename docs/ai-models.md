# AI Models

Umbela runs every model on your server with ONNX Runtime. You can add your own in ONNX format:

```bash
umbela-cli add-ai-model <model.onnx> --type <type> [--name <name>] [-t <threshold>]
```

| Type | Bundled | How your models are used |
|---|---|---|
| `face_detection` | YuNet | Only one. A new one replaces it and **deletes all the people**, after asking you. |
| `face_embedding` | AdaFace IR-18 | Only one, with the same rule. |
| `search` | SigLIP 2 (see [Search](#search-search)) | You can add several and use one at a time: add it with `--default` or select it in the app. |
| `detection` | None | All of them run. You turn their results on or off in the app. |
| `classification` | None | All of them run. You turn their results on or off in the app. |

- `-t`, `--threshold` replaces the default threshold of the model (greater than 0 and at most 1). Search models have none.
- `add-ai-model --set-defaults` goes back to the bundled face models.
- Keep the file where it was: Umbela reads it from that path and rejects it if its content changes.
- All tensors are `float32` (except the token IDs of the search model) and images are planar (`NCHW`). Half precision inputs or outputs are not supported.

## Face detection (`face_detection`)

The model must be [YuNet](https://github.com/opencv/opencv_zoo/tree/main/models/face_detection_yunet) or have its same inputs and outputs.

| | Format |
|---|---|
| Input | One tensor `[1, 3, H, W]`, **BGR**, values from 0 to 255. `H` and `W` are multiples of 32; 640×640 if they are dynamic. |
| Outputs | `cls_8`, `cls_16`, `cls_32` and `obj_8`, `obj_16`, `obj_32`: `[1, N, 1]`. `bbox_*`: `[1, N, 4]`. `kps_*`: `[1, N, 10]` (5 landmarks). `N = (H/stride) × (W/stride)`. |
| Threshold | Minimum score of a face. Default 0.9. |

## Face embedding (`face_embedding`)

The bundled model is [AdaFace](https://github.com/mk-minchul/AdaFace) with an IR-18 backbone. Yours must take the same input: ArcFace and AdaFace models do.

| | Format |
|---|---|
| Input | `[1, 3, 112, 112]`, **BGR**, values from -1 to 1 (`(v - 127.5) / 127.5`). The face is already aligned to the ArcFace template. Any other normalization must be part of the model. |
| Output | One tensor `[1, D]` (512 for AdaFace). Umbela normalizes it and compares faces by cosine similarity. |
| Threshold | Minimum similarity of two faces of the same person. Default 0.4: set the one of your model with `-t`. |

Vectors of different models cannot be compared, so changing the embedder deletes all the people and the photos are scanned again.

## Search (`search`)

The model must be SigLIP 2 base (patch 16, 224 px) with both encoders in one file, like `model_uint8.onnx` of [onnx-community/siglip2-base-patch16-224-ONNX](https://huggingface.co/onnx-community/siglip2-base-patch16-224-ONNX). Its Gemma `tokenizer.json` must be in the same folder.

| | Format |
|---|---|
| Inputs | `input_ids`: `int64 [batch, 64]`. `pixel_values`: `[batch, 3, 224, 224]`, RGB from -1 to 1. Each one must accept a batch of 0. |
| Outputs | `text_embeds` and `image_embeds`: `[batch, D]`, with the same `D`. |

The bundled search model (SigLIP 2 by Google, Apache-2.0) is not inside the executable: the downloads and packages ship it in a `models` folder. If you build from source, run `sh packaging/fetch-models.sh models` and point `UMBELA_SEARCH_MODELS` to that folder, or keep it next to the executable.

## Detection and classification (`detection`, `classification`)

Both use the ONNX export of [Ultralytics](https://docs.ultralytics.com/modes/export/):

```bash
yolo export model=best.pt format=onnx
```

| | `detection` | `classification` |
|---|---|---|
| Input | `[1, 3, H, W]`, RGB from 0 to 1. The photo is letterboxed over gray. | `[1, 3, H, W]`, RGB from 0 to 1. The center of the photo is cropped. |
| Output | `[1, 4 + classes, N]`: center x, center y, width and height in input pixels, then the score of each class. | `[1, classes]`: probabilities (softmax inside the model). |
| Metadata `task` | `detect` | `classify` |
| Default threshold | 0.5 | 0.1 (up to 5 classes per photo) |

- Detection works with YOLOv8 and YOLO11 exported **without** `nms=True`. Outputs that already include NMS (such as `[1, 300, 6]`) are rejected.
- The metadata `names` holds the classes, such as `{0: 'cat', 1: 'dog'}`. If `H` and `W` are dynamic, `imgsz` must hold them, such as `[224, 224]`.

### Your own classifier

A model from PyTorch, Keras or any other framework works if it has one input and one output as described above. Include in the model the softmax and any other normalization it needs, export it as `NCHW` (Keras uses `NHWC` by default) and add the metadata:

```python
import onnx

model = onnx.load("model.onnx")
onnx.helper.set_model_props(model, {
    "task": "classify",
    "names": "{0: 'cat', 1: 'dog'}",
    "imgsz": "[224, 224]",
})
onnx.save(model, "model.onnx")
```

The server runs these models in the background while it is unlocked; see [internal/ai](../internal/ai/README.md) for how.
