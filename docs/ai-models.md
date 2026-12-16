# AI in Umbela

The server cannot read the library, so the models run with your key: on your computer (`umbela-cli add` and `apply-ai`) or in the app on your phone, with ONNX Runtime. No photo, face or search leaves them.

- **People:** faces are detected with YuNet, described with AdaFace (IR-18) and grouped by person.
- **Search:** CLIP ViT-B/32, with its multilingual text model, finds photos from a sentence in the app, with an optional filter by person.
- **Your own models:** `umbela-cli add-ai-model` adds detection and classification ONNX models. The app shows their boxes and labels, and runs them on all photos or on those you select.

As a demonstration we added a YOLO26n face detector that we trained and two retinopathy classifiers.

| Evaluation | Result |
|---|---|
| Our face detector, test set (6,818 images, 80,153 faces) | AP50 0.651, against 0.473 for YuNet |

The detector test set comes from the same combined dataset used to train it, which may favor it. The classifiers are only a demo, not a medical device.

<table>
  <tr>
    <td colspan="2" align="center"><img src="screenshots/face-detection.jpg" alt="Boxes of our face detector in the app" width="500"><br>Our face detector</td>
    <td align="center"><img src="screenshots/models.jpg" alt="AI models screen" width="230"><br>Model switches</td>
  </tr>
  <tr>
    <td align="center"><img src="screenshots/search-forest.jpg" alt="Search results for forrest" width="230"><br>Search: "forrest"</td>
    <td align="center"><img src="screenshots/classification.jpg" alt="Labels of two classifiers on a retina image" width="230"><br>Two classifiers side by side</td>
  </tr>
</table>

## Adding your own models

> In this version `add-ai-model` takes **detection** and **classification** models. The face and search models are the bundled ones (YuNet, AdaFace and CLIP ViT-B/32 with its multilingual text half), which you can only turn off in the app; their sections below describe the formats custom ones had.

Models run on your computer (`umbela-cli add` and `apply-ai`) and in the app. You can add your own in ONNX format:

```bash
umbela-cli add-ai-model <model.onnx> --type detection|classification [--name <name>] [-t <threshold>]
```

The file is encrypted into the library, and the app checks its SHA-256 before using it.

- `-t`, `--threshold` replaces the default threshold of the model (greater than 0 and at most 1).
- All tensors are `float32` and images are planar (`NCHW`). Half precision inputs or outputs are not supported.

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

The bundled search model (CLIP ViT-B/32 by OpenAI, MIT, with the multilingual text half of sentence-transformers, Apache-2.0) is not inside the executable: the downloads and packages ship it in a `models` folder. If you build from source, run `sh packaging/fetch-models.sh models` and point `UMBELA_SEARCH_MODELS` to that folder, or keep it next to the executable.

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

These models run on your computer and in the app, never on the running server; see [internal/ai](../internal/ai/README.md) for how.
