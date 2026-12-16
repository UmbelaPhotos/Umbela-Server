<div align="center">

<img src="umbela-server.png" alt="Umbela logo" width="200" />

# Umbela Server

## Out of Google storage?

**One executable, 4 commands and it's on!**

No need for Docker, opening ports or tech skills. Your photos on your own computer, end-to-end encrypted, on your phone wherever you are.

![Encryption](https://img.shields.io/badge/End--to--end-encrypted-success)
![Tor](https://img.shields.io/badge/Tor-Hidden%20Service%20v3-7D4698?logo=torproject&logoColor=white)
![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-AGPL--3.0-blue)

[**Download**](https://github.com/umbela-photos/umbela-server/releases/latest) · [**Get the app**](https://github.com/umbela-photos/umbela-app/releases/latest) · [**Docs**](#documentation) · [**Security**](docs/security.md)

</div>

---

## As easy as one, two, three

You don't need to be a sysadmin to own your photos.

1. **Download Umbela.** Put it on a computer you already have. That old laptop in the closet is perfect. Get it from the [Releases](https://github.com/umbela-photos/umbela-server/releases/latest) page: Linux, Windows, macOS and Raspberry Pi ([how to install](docs/install.md)).

2. **Bring your photos.** Point it at a folder, or at your export from Google Photos. Albums come along.

   ```bash
   umbela-cli create                   # create your encrypted library
   umbela-cli add ~/Pictures           # a folder, it can contain Google Takeout ZIPs
   ```

3. **Scan a code.** Open the [app](https://github.com/umbela-photos/umbela-app), scan the QR, type your password.

   ```bash
   umbela-cli pair                     # shows the QR
   umbela-cli start                    # and you're online
   ```

That's it. The first `start` can take a few minutes while Tor publishes your address. To have it start every time you log in, use [`umbela-cli startup`](docs/usage.md#6-start-at-login-optional).

**No Docker · No monthly plan · No domain to buy · No router settings · No config files**

## It feels like the gallery you already know

<img src="docs/screenshots/search-forest.jpg" alt="Searching for photos of a forest in the Umbela app" width="240" align="right" />

Scroll through your years, make albums, mark your favorites, see your photos on a map and find that photo from the forest by typing "forest". New photos back up by themselves when you're on Wi-Fi.

There's no stack of services to assemble and keep alive on the other side. It's one program: you create your library, start it, and it takes care of the rest, including being reachable when you leave home.

Running out of space? Plug in a bigger disk. That's the whole upgrade plan.

Want to leave? `umbela-cli takeout` gives you back your original photos, with their metadata.

<br clear="right" />

## Private by default

Your photos are **end-to-end encrypted**. They're locked with your password before they're stored, so not even your server can see them.

- **Encrypted:** photos, previews, names, dates, places and albums, with AES-256-GCM and a key derived from your password with Argon2id.
- **Only your phones get in:** the server is a Tor onion service that only answers the phones you paired, and they still have to prove they know the password.
- **Nothing exposed:** no open ports, no public DNS, no cloud. There is an optional one hop mode that is faster, at the cost of not hiding the server's IP.
- **If something goes wrong:** remove a phone, change your password, or replace the address and keys.

What is protected, and what is not, is in [Security](docs/security.md).

## The smart stuff, without the spying

Search by describing a photo and see your pictures grouped by person. It all runs on your own phone and computer, so nobody is looking at your family's faces but you. You can also add your own detection and classification models.

<div align="center">
  <img src="docs/screenshots/face-detection.jpg" alt="Three people at a park table with a box drawn around each face" width="500" />
</div>

How it works, which models it uses and how to add yours: [AI in Umbela](docs/ai-models.md).

## Where we are today

Umbela is young, and we'd rather tell you now. **Keep another copy of your photos.**

| Works today | Not yet |
|---|---|
| Photo timeline, albums, favorites and places | Videos |
| Backup from your phone | An independent security audit |
| Import from folders and Google Photos | |
| Search by what's in the photo | |
| Grouping by person | |

## Documentation

| Guide | Contents |
|---|---|
| [Installation](docs/install.md) | Downloads, Linux packages, macOS, Windows and building from source. |
| [Usage](docs/usage.md) | Each command, where your data lives, several users and environment variables. |
| [AI](docs/ai-models.md) | The models Umbela uses, adding your own ONNX models and the format each type needs. |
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

Bug reports, docs and code are all welcome: see [CONTRIBUTING.md](CONTRIBUTING.md).

If you find a **security vulnerability**, please do not open a public issue: see [SECURITY.md](SECURITY.md) to report it privately.

## License

Distributed under the [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0-only).

The search models that come with the downloads and packages are not covered by it, they keep their own licenses, which are installed next to them in `models/`: CLIP ViT-B/32 by OpenAI ([MIT](packaging/licenses/clip-image.txt)) and its multilingual text half by sentence-transformers ([Apache 2.0](packaging/licenses/clip-text.txt)).

---

<div align="center">

**Your photos.**

</div>
