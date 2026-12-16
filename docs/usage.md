# Usage

Install Umbela first (see [Installation](install.md)).

Run these from a terminal. **You never type your username on the command line**: every command asks for it, and then for your password, with the input hidden. Nothing sensitive stays in your shell history.

## 1. Create your Vault

```bash
umbela-cli create
```

Asks for a username, a password and its confirmation. It creates the database of your library and generates the Tor keys of your `.onion` address, which are stored encrypted inside the Vault.

At the end it shows your **recovery key**: write it down. If you forget your password, `umbela-cli recover` asks for that key and lets you choose a new one.

## 2. Add your photos

```bash
umbela-cli add <path-to-images>
```

The path is a folder. It can hold regular images or the ZIPs of a **Google Takeout** export, which are read without extracting them. The command asks for your username and password first, and encrypts the photos on this computer. It can run while the server does.

```bash
# Regular images
umbela-cli add ~/Pictures/vacation

# A folder with the ZIPs of a Google Takeout
umbela-cli add ~/Downloads/takeout

# Do not create albums from the folders
umbela-cli add --no-albums ~/Pictures/vacation
```

### AI models

The search and face models run where the photo is added: `add` analyzes what it adds, and the app analyzes what it uploads. To analyze whatever is still missing, with every model:

```bash
umbela-cli apply-ai
```

It reads the photos on every core and uses an NVIDIA GPU when the ONNX Runtime library is a CUDA build; otherwise the models run on the CPU.

Your own detection and classification models ([format](ai-models.md)) are added with:

```bash
umbela-cli add-ai-model <model.onnx> --type detection|classification [--name <name>] [-t <threshold>]
```

The file is encrypted into the library. `add` and `apply-ai` run all of them. In the app you choose which run on all photos; the others run on the photos you select.

It needs ONNX Runtime (set `UMBELA_ORT_LIB` if it is not installed next to the executable) and the search model files, which also serve the phones:

```bash
sh packaging/fetch-models.sh models
export UMBELA_SEARCH_MODELS=$PWD/models   # before add, apply-ai and start
```

## 3. Pair your phone

```bash
umbela-cli pair
```

Shows a QR code in the terminal. Scan it with the Umbela app, then press **Enter** (or any key) to authorize that device. Press **q** or **Ctrl+C** to cancel, and nothing is saved.

- The QR contains the private key that lets one phone reach your server, so it is shown on the terminal's alternate screen. When you finish or cancel, the QR and the pairing link **disappear** from the screen and from the scrollback.
- Only paired devices can reach your `.onion` address: the Hidden Service uses Tor client authorization, so anyone without a paired key cannot even see that the service exists.
- Press Enter once the app has scanned it, and give the phone a name (Enter alone picks a random one). Ctrl+C cancels and nothing is saved.
- To pair another phone, run `pair` again. Each device gets its own key, and `remove-phone` removes one.
- `pair` needs an interactive terminal, and a server that is already running must be restarted (`stop`, then `start`) to accept the new device.

## 4. Start the server

```bash
umbela-cli start
```

Starts the Tor daemon and brings your private `.onion` service online. **The server runs in the background**: the command returns when the service is up, and you can close the terminal.

> **Note:** the first start can take up to 10 minutes (usually 1-3, longer on slow connections or a Raspberry Pi). Your server must first connect to the Tor network, build its circuits and publish its `.onion` address. Until that finishes, your phone will not be able to connect. If it fails right after starting, wait a minute and try again.

## 5. Stop the server

```bash
umbela-cli stop
```

Asks for your credentials, shuts the background server down cleanly (closing the database and Tor) and waits until it exits. Starting a server that is already running reports its process ID instead of launching a second one.

`stop` also removes the startup at login (see below), if you had enabled it.

## 6. Start at login (optional)

```bash
umbela-cli startup
```

Starts the server like `start` and also makes it start by itself every time you log in, without asking for your password again. It asks for your credentials once, saves a generated key in your system keyring and registers a program that runs at login:

| System | Keyring | Program |
|---|---|---|
| Linux | Secret Service (GNOME Keyring, KWallet) | systemd user unit |
| macOS | Keychain | launch agent |
| Windows | Credential Manager | scheduled task at logon |

- The server must be stopped first; if it is running, `startup` asks you to `stop` it.
- `stop` removes the keyring entry and the startup program. To enable it again, run `startup`, which generates new keys.
- While it is enabled, don't turn the server on with `start`: `start` generates a new key, so the server would no longer start at login. If the server is off, run `stop` and then `startup`.
- It starts when you **log in**, not when the machine boots: the keyring only exists in your session. On Linux without a graphical session you can run `loginctl enable-linger <you>` so your user services start at boot, but the keyring must be unlocked then.
- Without a keyring (a Linux machine with no Secret Service) `startup` fails and does nothing.
- Read [Startup at login](security.md#startup-at-login) to know what the saved key gives access to.

## 7. Renew the server's credentials

```bash
umbela-cli fresh-start
```

Gives the server a new `.onion` address, identity and TLS certificate, and forgets every paired phone. Your photos are not touched. Use it if you think the server's configuration leaked. For a lost phone or a QR someone saw, `remove-phone` is enough. The server must be stopped first. Afterwards run `pair` for each phone and then `start`.

The **"Panic: stop server"** button of the app does the same from your phone and stops the server.

## Where is my data?

Everything lives in `~/.umbela` (`C:\Users\<you>\.umbela` on Windows). Set the `UMBELA_HOME` environment variable to use another folder. The folder is created for you if it does not exist.

```text
~/.umbela/
├── .salt                  # Argon2id salt, shared by every user
├── <uuid>.db              # One row per photo and album, its data encrypted
├── <uuid>.bin             # Key file: the server key (SK) and the name of server.bin
├── <uuid>.lock, .pid      # Only while the server runs
├── server/<uuid>.bin      # server.bin: server configuration (Tor key, identity, paired devices, paths)
└── files/                 # Encrypted originals, 1080 px versions and thumbnails of every user (*.umb)
```

Every name is random: Umbela finds your Vault by trying your key on each `.bin` key file. Back up the whole folder, `.salt` included; without it no password opens anything.

## More than one user

Each `create` with a different username or password makes a new, separate Vault in the same folder, with its own database, keys, `.onion` address and paired phones. The commands open the Vault that matches the credentials you type.

The servers of several Vaults can run at the same time. Each one listens on the local port `41110`, or on the next free one if it is taken.

## Command-line reference

Umbela uses [Cobra](https://github.com/spf13/cobra). Every command except `create` and `recover` asks for your username and password.

```text
umbela-cli [command] [flags]

  create                Initializes a new Vault: derives the KEK, generates the
                        Tor keys for the .onion address and creates the
                        database.
  add <path>            Imports a folder of images or Google Takeout ZIPs.
                        Flag: --no-albums  do not create albums.
  pair                  Shows a QR code to authorize a phone. The QR disappears
                        from the screen when you finish.
  remove-phone          Lists your paired phones and removes the one you pick.
                        If the server is running, it restarts it.
  start                 Starts Tor and runs the
                        server in the background.
  stop                  Stops the background server and removes the startup.
  startup               Starts the server and makes it start every time you
                        log in. The key goes in the system keyring.
  fresh-start           New .onion address and server keys, forgets the paired
                        phones. The server must be stopped.
  takeout <folder>      Saves your original photos, decrypted, in an empty
                        folder, each with a .json of its metadata.
  update-config         Shows your settings. Change one with
                        update-config <key> <value>, with the server stopped:
                          one-hop    true or false
                          files-dir  folder for new photos. The ones you
                                     have stay where they are.
                          api-port   local port of the server.
  change-password       Changes your username and password and encrypts your
                        library again, with a new recovery key. The server must
                        be stopped. If it is interrupted, run it again.
  recover               Does the same with your recovery key instead of your
                        password.
```

`add` imports `.jpg`, `.jpeg`, `.png`, `.heic` and `.webp` files. A photo already in the Vault (same content) is skipped, but it is still added to the album of its folder (unless `--no-albums`).

| Variable | Purpose |
|---|---|
| `UMBELA_HOME` | Folder where everything is stored. Defaults to `~/.umbela`. |
