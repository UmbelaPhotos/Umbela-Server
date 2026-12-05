# Installation

## Downloads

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

## Alternative: install with curl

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

## Linux

The packages install the `umbela` command system-wide and pull in everything it needs (libvips, OpenSSL and Tor) automatically.

### Debian / Ubuntu: enable the Tor Project repository first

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

## macOS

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

## Windows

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

## Building from source

You need Go (the version in `go.mod`), a C compiler, `pkg-config`, and the libvips and OpenSSL development packages (`libvips-dev libssl-dev` on Debian, `vips-devel openssl-devel` on Fedora, `libvips openssl` on Arch, `brew install vips pkgconf` on macOS).

```bash
CGO_ENABLED=1 go build -o umbela-cli ./cmd/umbela-cli
```

Face recognition also needs the ONNX Runtime shared library, version 1.31.0 exactly. The official repository on GitHub is no longer available, so the release builds take the library from the official `onnxruntime` wheels on [PyPI](https://pypi.org/project/onnxruntime/1.31.0/#files) and check them against a pinned SHA-256 (see `.github/workflows/release.yml`). Point `UMBELA_ORT_LIB` to the file, or the server will start with face recognition turned off. Umbela turns off ONNX Runtime telemetry on startup.

Once it is installed, continue with [Usage](usage.md).
