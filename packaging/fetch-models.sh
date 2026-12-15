#!/bin/sh
# Downloads the bundled search model into the folder given as argument, with the
# licenses of its parts.
set -eu

# CLIP ViT-B/32: the image half (OpenAI, MIT) and the multilingual text half
# (sentence-transformers, Apache-2.0), pinned by revision and SHA-256. The same
# hashes are in internal/search and in the app.
clip=https://huggingface.co/Xenova/clip-vit-base-patch32/resolve/6b7c523703ae26e39be4b03774966f8571c7f523
text=https://huggingface.co/sentence-transformers/clip-ViT-B-32-multilingual-v1/resolve/58edf8cada9e398793dca955574a48cbb7f18be2

fetch() {
  curl -fsSL --retry 3 -o "$2" "$1"
  if command -v sha256sum >/dev/null; then
    echo "$3  $2" | sha256sum -c -
  else
    echo "$3  $2" | shasum -a 256 -c -
  fi
}

mkdir -p "$1"
fetch "$clip/onnx/vision_model_uint8.onnx" "$1/clip_vision.onnx" b95448754a6ae56964ec80c570c80bb9863787ee85f51b664abed8c0e5f22a7a
fetch "$text/onnx/model_qint8_arm64.onnx" "$1/clip_text.onnx" 3bed77e83926519660b5c0833cb3321cfde952331edec4f7d501c7d384b8a8a7
fetch "$text/2_Dense/model.safetensors" "$1/clip_dense.safetensors" d12568dc7300970a4d3dbb49068ad16cd89b99840b74b026f8e48071e9414f74
fetch "$text/vocab.txt" "$1/clip_vocab.txt" fe0fda7c425b48c516fc8f160d594c8022a0808447475c1a7c6d6479763f310c
cp "$(dirname "$0")"/licenses/clip-*.txt "$1/"
