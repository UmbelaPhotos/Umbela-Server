<div align="center">

<img src="umbela-server.png" alt="Umbela logo" width="200" />

# Umbela Server

**Self-hosted, zero-knowledge photo and media vault with private face recognition, served exclusively over Tor.**

A sovereign alternative to Google Photos and Apple Photos, where your memories, your metadata and your biometrics never leave your control.

![Go](https://img.shields.io/badge/Go-single%20binary-00ADD8?logo=go&logoColor=white)
![SQLite](https://img.shields.io/badge/SQLite-WAL-003B57?logo=sqlite&logoColor=white)
![Tor](https://img.shields.io/badge/Tor-Hidden%20Service%20v3-7D4698?logo=torproject&logoColor=white)
![Encryption](https://img.shields.io/badge/AES--256--GCM-Argon2id-success)
![Privacy](https://img.shields.io/badge/Privacy-First-blueviolet)
![License](https://img.shields.io/badge/license-AGPL--3.0-blue)

</div>

---

## What is Umbela?

Umbela is a **self-hosted digital asset management platform**, media catalog and face recognition system built around a **Zero-Knowledge** and **Privacy-First** architecture.

Personal data, spatiotemporal metadata, biometric embeddings and search indexes all stay **end-to-end encrypted and fully under your control**, even while travelling across public networks.

No cloud. No open ports. No public DNS. No trust required in the host.

## Highlights

| Feature | Description |
|---|---|
| **Zero-Knowledge at rest** | Config, session tokens and persistent internal state are stored encrypted. The server holds no keys until you provide your passphrase. |
| **In-memory isolation** | Secrets (session keys, Ed25519 private keys, master keys) are never written to disk in plaintext. |
| **Tor-native** | Umbela launches and controls a Tor daemon that publishes a v3 Hidden Service automatically. Reachable only through Tor, and only by devices you paired (Tor client authorization). |
| **Private face recognition** | Face embeddings and person profiles live inside your encrypted vault, never in a third party's cloud. |
| **Single binary** | Written in Go with a minimal attack surface. It only needs libvips, OpenSSL and the `tor` executable, which the packages install for you. |
| **Fast, reliable storage** | SQLite in WAL mode with Bun ORM, tuned for concurrent reads and atomic transactions. |

## AI in Umbela

All the models run on the user's own computer, on CPU, with ONNX Runtime. No photo, face or search leaves it.

- **People:** faces are detected with YuNet, described with SFace and grouped by person.
- **Search:** SigLIP 2 finds photos from a sentence, with an optional filter by person.
- **Your own models:** `umbela-cli add-ai-model` adds face, search, detection and classification ONNX models (see [AI Models](#ai-models)).
- **One background worker** analyzes the library in small batches, and the app shows the boxes and labels and turns models on or off.

As a demonstration we added a YOLO26n face detector that we trained and two retinopathy classifiers.

| Evaluation | Result |
|---|---|
| Our face detector, test set (6,818 images, 80,153 faces) | AP50 0.651, against 0.473 for YuNet |
| Face verification with YuNet + SFace (3,182 LFW pairs) | 99.5 % accuracy, 100 % precision, 98.9 % recall |

The detector test set comes from the same combined dataset used to train it, which may favor it. The classifiers are only a demo, not a medical device.

<table>
  <tr>
    <td colspan="2" align="center"><img src="docs/screenshots/face-detection.jpg" alt="Boxes of our face detector in the app" width="500"><br>Our face detector</td>
    <td align="center"><img src="docs/screenshots/models.jpg" alt="AI models screen" width="230"><br>Model switches</td>
  </tr>
  <tr>
    <td align="center"><img src="docs/screenshots/search-cat.jpg" alt="Search results for Cat" width="230"><br>Search: "Cat"</td>
    <td align="center"><img src="docs/screenshots/search-forest.jpg" alt="Search results for forrest" width="230"><br>Search: "forrest"</td>
    <td align="center"><img src="docs/screenshots/classification.jpg" alt="Labels of two classifiers on a retina image" width="230"><br>Two classifiers side by side</td>
  </tr>
</table>

## Installation

### Downloads

These links always point to the latest version:

| System | Download |
|---|---|
| Linux x86-64 | [umbela-cli-linux-amd64.tar.gz](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest/download/umbela-cli-linux-amd64.tar.gz) |
| Linux ARM64 / Raspberry Pi | [umbela-cli-linux-arm64.tar.gz](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest/download/umbela-cli-linux-arm64.tar.gz) |
| macOS Apple Silicon | [umbela-cli-darwin-arm64.tar.gz](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest/download/umbela-cli-darwin-arm64.tar.gz) |
| macOS Intel | [umbela-cli-darwin-amd64.tar.gz](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest/download/umbela-cli-darwin-amd64.tar.gz) |
| Windows x86-64 | [umbela-cli-windows-amd64.zip](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest/download/umbela-cli-windows-amd64.zip) |
| Debian / Ubuntu (`.deb`), Fedora (`.rpm`), Arch (`.pkg.tar.zst`) | Their file names include the version, so pick them from the [**Releases**](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest) page. |

Every file shows its SHA-256 on the release page; compare it with your download before running it.

**Recommended:** download the file for your system from the [**Releases**](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest) page and install it as described below (or use the curl option after the table). Pick `amd64` for regular PCs and Intel Macs, and `arm64` for Apple Silicon, Raspberry Pi 3/4/5 and other ARM 64-bit machines.

### Alternative: install with curl

If you prefer the terminal, you can download and install the same files with curl. Pick your system:

```bash
REPO=https://github.com/UmbelaPhotos/Umbela-Server/releases/latest/download

# Linux (amd64 or arm64)
ARCH=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
curl -fsSLO "$REPO/umbela-cli-linux-$ARCH.tar.gz"
tar -xzf "umbela-cli-linux-$ARCH.tar.gz"
sudo mv umbela-cli /usr/local/bin/
sudo mkdir -p /usr/local/lib/umbela && sudo mv libonnxruntime.so.* /usr/local/lib/umbela/
sudo cp -R models /usr/local/lib/umbela/

# macOS (Apple Silicon)
curl -fsSLO "$REPO/umbela-cli-darwin-arm64.tar.gz"
tar -xzf umbela-cli-darwin-arm64.tar.gz
sudo mv umbela-cli /usr/local/bin/
sudo mkdir -p /usr/local/lib/umbela && sudo mv libonnxruntime.*.dylib /usr/local/lib/umbela/
sudo cp -R models /usr/local/lib/umbela/
```

On Windows (PowerShell):

```powershell
curl.exe -fsSLO https://github.com/UmbelaPhotos/Umbela-Server/releases/latest/download/umbela-cli-windows-amd64.zip
Expand-Archive umbela-cli-windows-amd64.zip -DestinationPath C:\Umbela
Get-ChildItem C:\Umbela -Recurse | Unblock-File
```

The `.deb` and `.rpm` packages include the version in their file name, so look up the exact name on the [Releases](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest) page, or let the GitHub CLI pick it:

```bash
gh release download --repo UmbelaPhotos/Umbela-Server --pattern '*_amd64.deb'
sudo apt install ./umbela_*_amd64.deb
```

The tarball installs still need libvips, OpenSSL and Tor (see the sections below). To check a download, compare it with the SHA-256 shown on the release page.

### Linux

The packages install the `umbela` command system-wide and pull in everything it needs (libvips, OpenSSL and Tor) automatically.

#### Debian / Ubuntu: enable the Tor Project repository first

Do not use the `tor` package from Ubuntu's `universe`: it has not been reliably updated and can miss stability and security fixes. Debian ships the LTS version, which may also be behind. The Tor Project publishes its own repository (`amd64` and `arm64` only) for current Debian and Ubuntu releases. Enable it **before** installing `umbela`:

```bash
sudo dpkg --print-architecture   # must print amd64 or arm64
sudo apt install apt-transport-https gnupg wget lsb-release

wget -qO- https://deb.torproject.org/torproject.org/A3C4F0F979CAA22CDBA8F512EE8CBC9E886DDD89.asc \
  | gpg --dearmor | sudo tee /usr/share/keyrings/deb.torproject.org-keyring.gpg >/dev/null

sudo tee /etc/apt/sources.list.d/tor.sources >/dev/null <<EOF2
Types: deb deb-src
URIs: https://deb.torproject.org/torproject.org/
Suites: $(lsb_release -sc)
Components: main
Signed-By: /usr/share/keyrings/deb.torproject.org-keyring.gpg
EOF2

sudo apt update
sudo apt install tor deb.torproject.org-keyring
```

On old releases whose APT does not support the deb822 `.sources` format, use a `tor.list` file instead; see the [Tor Project instructions](https://support.torproject.org/apt/tor-deb-repo/).

| Distribution | File | Install |
|---|---|---|
| Debian, Ubuntu, Raspberry Pi OS (64-bit) | `.deb` | `sudo apt install ./umbela_*.deb` |
| Fedora | `.rpm` | `sudo dnf install ./umbela-*.rpm` |
| Arch Linux | `.pkg.tar.zst` | `sudo pacman -U ./umbela-*.pkg.tar.zst` |

Use `apt install ./file.deb` rather than `dpkg -i`, which does not download dependencies.

> **Raspberry Pi:** 64-bit Raspberry Pi OS is supported. The 32-bit (`armv7`) system is not.

The packages also install the ONNX Runtime library used by the AI models in `/usr/lib/umbela`, and the search model in `/usr/lib/umbela/models`.

If you prefer the plain download (`umbela-cli-linux-<arch>.tar.gz`), install libvips, OpenSSL and Tor (the `tor` package) with your package manager, then:

```bash
tar -xzf umbela-cli-linux-amd64.tar.gz
sudo mv umbela-cli /usr/local/bin/
sudo mkdir -p /usr/local/lib/umbela
sudo mv libonnxruntime.so.* /usr/local/lib/umbela/
sudo cp -R models /usr/local/lib/umbela/
```

### macOS

1. Install [Homebrew](https://brew.sh), the image library and Tor:

   ```bash
   brew install vips tor
   ```

2. Extract the archive and move the files into place:

   ```bash
   tar -xzf umbela-cli-darwin-arm64.tar.gz
   sudo mv umbela-cli /usr/local/bin/
   # Apple Silicon only: the library used for face recognition
   sudo mkdir -p /usr/local/lib/umbela
   sudo mv libonnxruntime.*.dylib /usr/local/lib/umbela/
   sudo cp -R models /usr/local/lib/umbela/
   ```

3. The files are not signed or notarized yet. If macOS blocks them after a browser download, remove the quarantine flag:

   ```bash
   sudo xattr -dr com.apple.quarantine /usr/local/bin/umbela-cli /usr/local/lib/umbela
   ```

> **Intel Macs:** the server works, but the AI features are not available, because ONNX Runtime does not publish a macOS Intel build.

### Windows

Download `umbela-cli-windows-amd64.zip` and extract it to a folder of your choice, for example `C:\Umbela`. Everything it needs (Tor, the image libraries, the ONNX Runtime library and the search model) is inside, so there is nothing else to install.

Windows marks the files of a downloaded zip as blocked, which can stop the DLLs from loading. Open a PowerShell in that folder and unblock them first:

```powershell
cd C:\Umbela
Get-ChildItem -Recurse | Unblock-File
```

Then run it:

```powershell
.\umbela-cli.exe create
```

To run `umbela` from any folder, add that folder to your `PATH`. Your data is kept in `C:\Users\<you>\.umbela`.

> The program is not signed yet, so Windows SmartScreen may show "Windows protected your PC". Choose **More info** and then **Run anyway**. Antivirus software may also warn about it because it starts Tor; the source code and the build are public in this repository.

Keep `umbela-cli.exe` together with the other files of the zip: it looks for `tor\tor.exe`, `data\`, `models\` and the DLLs next to itself.

### Building from source

You need Go (the version in `go.mod`), a C compiler, `pkg-config`, and the libvips and OpenSSL development packages (`libvips-dev libssl-dev` on Debian, `vips-devel openssl-devel` on Fedora, `libvips openssl` on Arch, `brew install vips pkgconf` on macOS).

```bash
CGO_ENABLED=1 go build -o umbela-cli ./cmd/umbela-cli
```

Face recognition also needs the ONNX Runtime shared library, version 1.31.0 exactly. The official repository on GitHub is no longer available, so the release builds take the library from the official `onnxruntime` wheels on [PyPI](https://pypi.org/project/onnxruntime/1.31.0/#files) and check them against a pinned SHA-256 (see `.github/workflows/release.yml`). Point `UMBELA_ORT_LIB` to the file, or the server will start with face recognition turned off. Umbela turns off ONNX Runtime telemetry on startup.

## Getting Started

Install Umbela first (see [Installation](#installation)).

### Using Umbela

Run these from a terminal. **You never type your username on the command line**: every command asks for it, and then for your password, with the input hidden. Nothing sensitive stays in your shell history.

#### 1. Create your Vault

```bash
umbela-cli create
```

Asks for a username, a password and its confirmation. It initializes the encrypted Vault and generates the Tor keys of your `.onion` address, which are stored encrypted inside the Vault.

#### 2. Add your photos

```bash
umbela-cli add <path-to-images>
```

The path can be a folder of regular images or a **Google Takeout ZIP** export. Both are supported. The command asks for your username and password first.

```bash
# Regular images
umbela-cli add ~/Pictures/vacation

# Google Takeout ZIP
umbela-cli add ~/Downloads/takeout-20260101.zip

# Do not create albums from the folders
umbela-cli add --no-albums ~/Pictures/vacation
```

#### 3. Pair your phone

```bash
umbela-cli pair
```

Shows a QR code in the terminal. Scan it with the Umbela app, then press **Enter** (or any key) to authorize that device. Press **q** or **Ctrl+C** to cancel, and nothing is saved.

- The QR contains the private key that lets one phone reach your server, so it is shown on the terminal's alternate screen. When you finish or cancel, the QR and the pairing link **disappear** from the screen and from the scrollback.
- Only paired devices can reach your `.onion` address: the Hidden Service uses Tor client authorization, so anyone without a paired key cannot even see that the service exists.
- To pair another phone, run `pair` again. Each device gets its own key.
- `pair` needs an interactive terminal, and a server that is already running must be restarted (`stop`, then `start`) to accept the new device.

#### 4. Start the server

```bash
umbela-cli start
```

Unlocks the Vault in RAM, starts the Tor daemon and brings your private `.onion` service online. **The server runs in the background**: the command returns when the service is up, and you can close the terminal.

> **Note:** the first start can take up to 10 minutes (usually 1-3, longer on slow connections or a Raspberry Pi). Your server must first connect to the Tor network, build its circuits and publish its `.onion` address. Until that finishes, your phone will not be able to connect. If it fails right after starting, wait a minute and try again.

#### 5. Stop the server

```bash
umbela-cli stop
```

Asks for your credentials, shuts the background server down cleanly (closing the database and Tor) and waits until it exits. Starting a server that is already running reports its process ID instead of launching a second one.

### Where is my data?

Everything lives in `~/.umbela` (`C:\Users\<you>\.umbela` on Windows). Set the `UMBELA_HOME` environment variable to use another folder. The folder is created for you if it does not exist.

## AI Models

Umbela runs every model on your server with ONNX Runtime. You can add your own in ONNX format:

```bash
umbela-cli add-ai-model <model.onnx> --type <type> [--name <name>] [-t <threshold>]
```

| Type | Bundled | How your models are used |
|---|---|---|
| `face_detection` | YuNet | Only one. A new one replaces it and **deletes all the people**, after asking you. |
| `face_embedding` | SFace | Only one, with the same rule. |
| `search` | SigLIP 2 (see [Search](#search-search)) | You can add several and use one at a time: add it with `--default` or select it in the app. |
| `detection` | None | All of them run. You turn their results on or off in the app. |
| `classification` | None | All of them run. You turn their results on or off in the app. |

- `-t`, `--threshold` replaces the default threshold of the model (greater than 0 and at most 1). Search models have none.
- `add-ai-model --set-defaults` goes back to the bundled face models.
- Keep the file where it was: Umbela reads it from that path and rejects it if its content changes.
- All tensors are `float32` (except the token IDs of the search model) and images are planar (`NCHW`). Half precision inputs or outputs are not supported.

### Face detection (`face_detection`)

The model must be [YuNet](https://github.com/opencv/opencv_zoo/tree/main/models/face_detection_yunet) or have its same inputs and outputs.

| | Format |
|---|---|
| Input | One tensor `[1, 3, H, W]`, **BGR**, values from 0 to 255. `H` and `W` are multiples of 32; 640×640 if they are dynamic. |
| Outputs | `cls_8`, `cls_16`, `cls_32` and `obj_8`, `obj_16`, `obj_32`: `[1, N, 1]`. `bbox_*`: `[1, N, 4]`. `kps_*`: `[1, N, 10]` (5 landmarks). `N = (H/stride) × (W/stride)`. |
| Threshold | Minimum score of a face. Default 0.9. |

### Face embedding (`face_embedding`)

| | Format |
|---|---|
| Input | `[1, 3, 112, 112]`, **RGB**, values from 0 to 255. The face is already aligned to the ArcFace template. Any other normalization must be part of the model. |
| Output | One tensor `[1, D]`. Umbela normalizes it and compares faces by cosine similarity. |
| Threshold | Minimum similarity of two faces of the same person. Default 0.363, the value for SFace: set the one of your model with `-t`. |

### Search (`search`)

The model must be SigLIP 2 base (patch 16, 224 px) with both encoders in one file, like `model_uint8.onnx` of [onnx-community/siglip2-base-patch16-224-ONNX](https://huggingface.co/onnx-community/siglip2-base-patch16-224-ONNX). Its Gemma `tokenizer.json` must be in the same folder.

| | Format |
|---|---|
| Inputs | `input_ids`: `int64 [batch, 64]`. `pixel_values`: `[batch, 3, 224, 224]`, RGB from -1 to 1. Each one must accept a batch of 0. |
| Outputs | `text_embeds` and `image_embeds`: `[batch, D]`, with the same `D`. |

The bundled search model (SigLIP 2 by Google, Apache-2.0) is not inside the executable: the downloads and packages ship it in a `models` folder. If you build from source, run `sh packaging/fetch-models.sh models` and point `UMBELA_SEARCH_MODELS` to that folder, or keep it next to the executable.

### Detection and classification (`detection`, `classification`)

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

#### Your own classifier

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

## Architecture and Design Principles

Umbela is built in **Go** around a minimal attack surface, a strictly static executable and a **Zero-Trust System/Host** threat model.

### Zero-Knowledge at Rest
All configuration artifacts, session tokens and persistent internal state are stored encrypted. A server at rest cannot inspect the database or file system unless the user supplies their passphrase.

### In-Memory Isolation
No sensitive secret is ever persisted in plaintext. Temporary network and socket operations live exclusively on **RAM-backed filesystems** (`tmpfs`, mode `0700`), which are destroyed and wiped when the process terminates.

### Native Onion Connectivity (Offline-First and Tor-Native)
The server embeds and manages a Tor daemon at the system level. Every instance automatically generates a **Hidden Service v3**, reachable only through the Tor network. That eliminates the need for:

- Port forwarding
- Public DNS records
- Reverse proxies exposed to the internet

```
┌──────────────┐        Tor network        ┌───────────────────────────────┐
│   Your       │ ───────────────────────▶ │  Umbela                       │
│   client     │   (.onion v3, E2E enc.)   │  ┌─────────┐   ┌────────────┐ │
└──────────────┘                           │  │ Embedded│   │ Encrypted  │ │
                                           │  │   Tor   │──▶│ Vault + DB │ │
                                           │  └─────────┘   └────────────┘ │
                                           │      RAM-only (tmpfs 0700)    │
                                           └───────────────────────────────┘
```

## Cryptography and Security Layer

| Concern | Primitive | Details |
|---|---|---|
| **Key derivation** | **Argon2id** | High-resistance parameters against brute force and ASIC/GPU acceleration. |
| **Salting / entropy** | `crypto/rand` | Salted master keys generated from cryptographically secure entropy. |
| **Symmetric encryption** | **AES-256-GCM** | Protects configuration (`config.bin`) and sensitive data volumes with authenticated encryption (AEAD). |
| **Network identity** | **Ed25519** (64 bytes) | Private key for the `.onion` service, stored inside the Vault's encrypted container. |
| **RAM hygiene** | `CleanBytes` | Explicit byte overwriting to prevent sensitive memory leakage before Go's garbage collector reclaims it. |

## Data Schema and Persistence

Metadata is managed through **Bun ORM** on top of **SQLite** running in **WAL (Write-Ahead Logging)** mode, optimized for concurrent reads and transactional atomicity.

### Relational Model (M2M)

| Entity | Table | Purpose |
|---|---|---|
| **Photo** | `photos` | Core entity: deduplication hashes, storage paths, capture timestamps (Unix UTC), geographic coordinates, Blurhash for progressive rendering, and EXIF metadata vectors. |
| **Face** | `faces` | Detected face profiles, linking person identifiers to high-dimensional biometric embeddings. |
| **PhotoFace** | `photo_faces` | Many-to-many pivot between photos and faces. Stores the bounding box (`bbox_min_x`, `bbox_min_y`, `bbox_max_x`, `bbox_max_y`) and detection confidence. |
| **Album** | `albums` | Logical groupings of images with dynamic covers and user metadata. |
| **AlbumPhoto** | `album_photos` | Many-to-many pivot linking photos and albums via composite primary keys based on UUID/Text. |

```mermaid
erDiagram
    PHOTOS ||--o{ PHOTO_FACES : contains
    FACES  ||--o{ PHOTO_FACES : appears_in
    PHOTOS ||--o{ ALBUM_PHOTOS : belongs_to
    ALBUMS ||--o{ ALBUM_PHOTOS : groups
```

## Project Structure

```text
.
├── cmd
│   ├── umbela-cli              # Command-line entry point
│   │   ├── cmd
│   │   │   ├── add.go          # `umbela-cli add <path>`: import images / Takeout ZIPs
│   │   │   ├── create.go       # `umbela-cli create`: initialize a new Vault
│   │   │   ├── errors.go
│   │   │   ├── middleware.go
│   │   │   ├── pair.go         # `umbela-cli pair`: authorize a phone with a QR
│   │   │   ├── root.go         # Cobra root command
│   │   │   ├── start.go        # `umbela-cli start`: run the server in the background
│   │   │   └── stop.go         # `umbela-cli stop`: stop the background server
│   │   └── main.go
│   └── umbela-desktop
├── go.mod
├── go.sum
├── internal
│   ├── api
│   │   ├── interceptors
│   │   ├── pb                  # Generated Protocol Buffers code
│   │   ├── proto
│   │   │   └── v1
│   │   │       ├── auth.proto
│   │   │       └── photo.proto
│   │   └── server
│   ├── auth
│   │   ├── key_agent.go
│   │   └── session.go
│   ├── config
│   │   ├── config.go
│   │   └── helpers.go
│   ├── crypto
│   │   ├── aes.go              # AES-256-GCM
│   │   ├── argon2.go           # Argon2id key derivation
│   │   ├── clean_bytes.go      # RAM hygiene (CleanBytes)
│   │   ├── hmac_sha256.go
│   │   └── salt.go
│   ├── daemon                  # Background process control (start/stop)
│   ├── db
│   │   ├── database.go
│   │   ├── errors.go
│   │   └── test_database.go
│   ├── faces                   # Face detection and recognition (ONNX Runtime)
│   ├── image
│   │   ├── processor.go
│   │   └── processor_test.go
│   ├── models
│   │   ├── album.go
│   │   └── photo.go
│   ├── pipeline
│   │   └── legacy.go
│   ├── storage
│   │   ├── album_repo.go
│   │   └── photo_repo.go
│   ├── tor
│   │   └── controller.go       # Embedded Tor / Hidden Service control
│   └── vault
│       ├── config.go
│       ├── errors.go
│       ├── find.go
│       ├── open.go
│       └── vault.go
├── README.md
└── STEPS.md
```

| Path | Responsibility |
|---|---|
| `cmd/umbela-cli` | Cobra-based CLI: `create`, `add`, `pair`, `start` and `stop`. |
| `internal/daemon` | Runs the server in the background and handles `stop`. |
| `internal/faces` | Private face detection and recognition with ONNX Runtime. |
| `internal/api` | Protocol Buffers definitions (`auth`, `photo`), generated code, server and interceptors. |
| `internal/auth` | Session handling and key agent. |
| `internal/crypto` | Argon2id, AES-256-GCM, HMAC-SHA256, salt generation and memory sanitization. |
| `internal/vault` | Vault lifecycle: creation, discovery, unlocking and encrypted configuration. |
| `internal/db` and `internal/storage` | SQLite (WAL) access and the photo/album repositories. |
| `internal/models` | Bun ORM models. |
| `internal/image` | Image processing for imported media. |
| `internal/tor` | Embedded Tor daemon and Hidden Service v3 controller. |

## Command-Line Interface

Umbela uses [Cobra](https://github.com/spf13/cobra) for a structured, modular and extensible CLI.

```text
umbela-cli [command] [flags]

Main commands (all except `create` ask for username and password):
  create                Initializes a new Vault: derives the KEK, generates the
                        Tor keys for the .onion address and creates the
                        encrypted database.
  add <path>            Imports images or a Google Takeout ZIP into the Vault.
                        Flag: --no-albums  do not create albums.
  pair                  Shows a QR code to authorize a phone. The QR disappears
                        from the screen when you finish.
  start                 Unlocks the Vault in RAM, starts Tor and runs the
                        server in the background.
  stop                  Stops the background server.
```

| Variable | Purpose |
|---|---|
| `UMBELA_HOME` | Folder where the Vaults are stored. Defaults to `~/.umbela`. |
| `UMBELA_ORT_LIB` | Path to the ONNX Runtime library used for face recognition. |

## Tech Stack

| Layer | Technology |
|---|---|
| **Language** | [Go](https://go.dev/) |
| **CLI framework** | [Cobra](https://github.com/spf13/cobra) |
| **ORM** | [Bun](https://github.com/uptrace/bun) |
| **Database** | SQLite3 (CGO/shim driver, WAL mode, `SQLiteSharedMemory`) |
| **Networking and anonymization** | [Bine](https://github.com/cretz/bine) driving the system `tor` executable |
| **Cryptography** | [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) (Argon2, AES-GCM, Ed25519) |

## Contributing

Contributions, issues and feature requests are welcome.

1. Fork the project
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

If you find a **security vulnerability**, please do not open a public issue. Report it privately to the maintainers instead.

## License

Distributed under the [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0-only).

---

<div align="center">

**Your photos. Your keys. Your network.**

</div>
