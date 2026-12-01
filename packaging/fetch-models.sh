#!/bin/sh
# Downloads the bundled search model into the folder given as argument.
set -eu

# SigLIP 2 (Google, Apache-2.0), pinned by revision and SHA-256.
repo=https://huggingface.co/onnx-community/siglip2-base-patch16-224-ONNX/resolve/ba1f3b0843f24bc5417d38e19c37b287d719b2f4

fetch() {
  curl -fsSL --retry 3 -o "$2" "$repo/$1"
  if command -v sha256sum >/dev/null; then
    echo "$3  $2" | sha256sum -c -
  else
    echo "$3  $2" | shasum -a 256 -c -
  fi
}

mkdir -p "$1"
fetch onnx/model_uint8.onnx "$1/model_uint8.onnx" 87fb1dbb1c091ea083e71a6c6a92fb2a39dd360ef1415314d9d645ca2b22057d
fetch tokenizer.json "$1/tokenizer.json" cb9140fae3ac5122c972d37adf83e1248471a38147ad76f8215c8872c6fd8322
