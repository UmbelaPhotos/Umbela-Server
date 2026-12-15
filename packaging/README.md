# packaging

Files used by the release workflow (`.github/workflows/release.yml`) to build the downloads.

| File | Purpose |
|---|---|
| `nfpm.yaml` | Describes the `.deb`, `.rpm` and Arch packages for [nfpm](https://nfpm.goreleaser.com): the executable in `/usr/bin`, ONNX Runtime and the search model in `/usr/lib/umbela`, and the dependencies (libvips, `tor >= 0.4.8`). |
| `fetch-models.sh` | Downloads the search models (CLIP ViT-B/32 and its multilingual text half) from Hugging Face, pinned to a revision and checked by SHA-256. It also copies their licenses from `licenses/` next to them. The server analyzes with them and hands them to the phones. Also useful when building from source: `sh packaging/fetch-models.sh models`. |

## What each release contains

| System | Built on | Contents |
|---|---|---|
| Linux amd64 / arm64 | Ubuntu (x86 and ARM runners) | Packages and a `.tar.gz` with the executable, `libonnxruntime.so.*` and `models/`. |
| macOS arm64 / amd64 | macOS | `.tar.gz` with the executable and `models/`; on Apple Silicon also ONNX Runtime. |
| Windows amd64 | MSYS2 UCRT64 | `.zip` with the executable, its DLLs, ONNX Runtime, the Visual C++ runtime, `models/` and the Tor Expert Bundle (`tor/`, `data/`). |

## Pinned dependencies

- **ONNX Runtime 1.31.0**, the CPU build from its [official release](https://github.com/microsoft/onnxruntime/releases), checked against the SHA-256 GitHub publishes for each file and written in the workflow. The version must match the one `onnxruntime_go` in `go.mod` is built for; updating one means updating the other and the hashes.
- **Tor Expert Bundle** (Windows only), checked against the hash in the signed `sha256sums` of its release.
- **CLIP**, by revision and hash in `fetch-models.sh`.

To update a pinned file, change its URL and hash together; the build fails if they do not match.
