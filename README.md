<div align="center">

<img src="umbela-server.png" alt="Umbela logo" width="200" />

# Umbela Server

**Self-hosted photo library, encrypted end to end, served only over Tor.**

An alternative to Google Photos and Apple Photos that runs on your own computer: your photos, their metadata and your faces never leave it.

![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)
![SQLite](https://img.shields.io/badge/SQLite-WAL-003B57?logo=sqlite&logoColor=white)
![Tor](https://img.shields.io/badge/Tor-Hidden%20Service%20v3-7D4698?logo=torproject&logoColor=white)
![Encryption](https://img.shields.io/badge/AES--256--GCM-Argon2id-success)
![Privacy](https://img.shields.io/badge/Privacy-First-blueviolet)
![License](https://img.shields.io/badge/license-AGPL--3.0-blue)

</div>

---

## What is Umbela?

Umbela is a server for your photo library and the [Umbela app](https://github.com/UmbelaPhotos/Umbela-App) is how you browse it from your phone, from anywhere, without opening a port or trusting a cloud.

- **Your library:** timeline by month, albums, places, favorites and a trash.
- **End to end encrypted:** the server stores your photos and their data without being able to open them.
- **Backup** of your phone's photos, and import of folders or a **Google Takeout** export.
- **AI:** people, search by sentence and your own detection and classification models, see [AI in Umbela](#ai-in-umbela).

No cloud. No open ports. No public DNS.

> **Status:** early development (`v0.0.x`), photos only (no video yet). The code has not been audited. Keep another copy of your photos.

## Highlights

| Feature | Description |
|---|---|
| **End to end encrypted** | The app and `umbela-cli add` encrypt the photos and their metadata with keys derived from your password (Argon2id, AES-256-GCM). The server never receives them. |
| **Tor-native** | Umbela launches and controls Tor and publishes a v3 onion service. Only the phones you paired can reach it (client authorization). One hop mode makes it fast, at the cost of not hiding the server's IP. |
| **Emergency actions** | From the phone or the terminal: renew the onion address and server keys. |
| **Simple install** | One Go executable. The packages bring libvips and Tor; the Windows zip brings everything. |

The server only answers a paired phone that also proves it knows the password. What is protected, and what is not, is in [Security](docs/security.md).

## AI in Umbela

The server cannot read the library, so the models run with your key: on your computer (`umbela-cli add` and `apply-ai`) or in the app on your phone, with ONNX Runtime. No photo, face or search leaves them.

- **People:** faces are detected with YuNet, described with AdaFace (IR-18) and grouped by person.
- **Search:** CLIP ViT-B/32, with its multilingual text model, finds photos from a sentence in the app, with an optional filter by person.
- **Your own models:** `umbela-cli add-ai-model` adds detection and classification ONNX models (see [AI Models](docs/ai-models.md)). The app shows their boxes and labels, and runs them on all photos or on those you select.

As a demonstration we added a YOLO26n face detector that we trained and two retinopathy classifiers.

| Evaluation | Result |
|---|---|
| Our face detector, test set (6,818 images, 80,153 faces) | AP50 0.651, against 0.473 for YuNet |

The detector test set comes from the same combined dataset used to train it, which may favor it. The classifiers are only a demo, not a medical device.

<table>
  <tr>
    <td colspan="2" align="center"><img src="docs/screenshots/face-detection.jpg" alt="Boxes of our face detector in the app" width="500"><br>Our face detector</td>
    <td align="center"><img src="docs/screenshots/models.jpg" alt="AI models screen" width="230"><br>Model switches</td>
  </tr>
  <tr>
    <td align="center"><img src="docs/screenshots/search-forest.jpg" alt="Search results for forrest" width="230"><br>Search: "forrest"</td>
    <td align="center"><img src="docs/screenshots/classification.jpg" alt="Labels of two classifiers on a retina image" width="230"><br>Two classifiers side by side</td>
  </tr>
</table>

## Quick start

Download the file for your system from the [**Releases**](https://github.com/UmbelaPhotos/Umbela-Server/releases/latest) page (Linux packages, macOS, Windows and Raspberry Pi; see [Installation](docs/install.md)), then:

```bash
umbela-cli create                   # create your encrypted Vault
umbela-cli add ~/Pictures           # import a folder, it can contain Google Takeout ZIPs
umbela-cli pair                     # scan the QR with the Umbela app
umbela-cli start                    # bring your .onion service online
```

Every command asks for your username and password, never on the command line. The first `start` can take a few minutes while Tor publishes your address.

## Documentation

| Guide | Contents |
|---|---|
| [Installation](docs/install.md) | Downloads, Linux packages, macOS, Windows and building from source. |
| [Usage](docs/usage.md) | Each command, where your data lives, several users and environment variables. |
| [AI Models](docs/ai-models.md) | Adding your own ONNX models and the format each type needs. |
| [Security](docs/security.md) | Keys, end to end encryption, Tor, one hop mode, pairing and known limits. |

## Project structure

Each folder with a design worth explaining has its own README.

| Path | Responsibility |
|---|---|
| `cmd/umbela-cli` | [Cobra](https://github.com/spf13/cobra) CLI: `create`, `add`, `pair`, `remove-phone`, `start`, `stop`, `startup`, `fresh-start`, `takeout`, `update-config`, `change-password` and `recover`. |
| [`internal/vault`](internal/vault/README.md) | A user's encrypted rows and files, and `add`. |
| [`internal/crypto`](internal/crypto/README.md) | Argon2id, AES-256-GCM, the encrypted format (the same as the app's), hashes and memory cleaning. |
| [`internal/tor`](internal/tor/README.md) | Embedded Tor, the `.onion` service and one hop mode. |
| [`internal/api`](internal/api/README.md) | The Connect API and its contract. |
| [`internal/ingestion`](internal/ingestion/README.md) | Reading and processing folders and Takeout ZIPs. |
| [`internal/db`](internal/db/README.md) | The SQLite database. |
| [`internal/faces`](internal/faces/README.md) | Face detection, recognition and grouping into people. |
| [`internal/ai`](internal/ai/README.md) | Your own detection and classification models. |
| `internal/config` | The encrypted key file and `server.bin`, and the Umbela folder. |
| `internal/daemon` | Running the server in the background and stopping it. |
| [`internal/autostart`](internal/autostart/README.md) | Starting the server at login, with its key in the system keyring. |
| `internal/image` | libvips: thumbnails, intermediate versions, blurhash and EXIF. |
| `internal/models`, `internal/storage` | Database structs and the queries over them. |
| `internal/search` | CLIP vectors of the photos, for text search. |
| [`packaging`](packaging/README.md) | Linux packages and the pinned downloads of the releases. |

## Tech stack

| Layer | Technology |
|---|---|
| **Language** | [Go](https://go.dev/) |
| **CLI framework** | [Cobra](https://github.com/spf13/cobra) |
| **API** | [Connect](https://connectrpc.com) and Protocol Buffers |
| **Database** | SQLite (WAL mode) with [Bun](https://github.com/uptrace/bun) |
| **Images** | [libvips](https://www.libvips.org) through govips |
| **AI** | [ONNX Runtime](https://onnxruntime.ai) through onnxruntime_go |
| **Networking** | [Bine](https://github.com/cretz/bine) driving the `tor` executable |
| **Cryptography** | Go standard library and [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) (Argon2) |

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

The search models that come with the downloads and packages are not covered by it, they keep their own licenses, which are installed next to them in `models/`: CLIP ViT-B/32 by OpenAI ([MIT](packaging/licenses/clip-image.txt)) and its multilingual text half by sentence-transformers ([Apache 2.0](packaging/licenses/clip-text.txt)).

---

<div align="center">

**Your photos.**

</div>
