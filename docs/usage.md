# Usage

Install Umbela first (see [Installation](install.md)).

Run these from a terminal. **You never type your username on the command line**: every command asks for it, and then for your password, with the input hidden. Nothing sensitive stays in your shell history.

## 1. Create your Vault

```bash
umbela-cli create
```

Asks for a username, a password and its confirmation. It initializes the encrypted Vault and generates the Tor keys of your `.onion` address, which are stored encrypted inside the Vault.

## 2. Add your photos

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

## 3. Pair your phone

```bash
umbela-cli pair
```

Shows a QR code in the terminal. Scan it with the Umbela app, then press **Enter** (or any key) to authorize that device. Press **q** or **Ctrl+C** to cancel, and nothing is saved.

- The QR contains the private key that lets one phone reach your server, so it is shown on the terminal's alternate screen. When you finish or cancel, the QR and the pairing link **disappear** from the screen and from the scrollback.
- Only paired devices can reach your `.onion` address: the Hidden Service uses Tor client authorization, so anyone without a paired key cannot even see that the service exists.
- To pair another phone, run `pair` again. Each device gets its own key.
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

## Where is my data?

Everything lives in `~/.umbela` (`C:\Users\<you>\.umbela` on Windows). Set the `UMBELA_HOME` environment variable to use another folder. The folder is created for you if it does not exist.

```text
~/.umbela/
├── .salt                  # Argon2id salt, shared by every Vault in this folder
└── <random-uuid>/         # One folder per Vault
    ├── vault.bin          # Encrypted vault configuration (DEK, folders)
    ├── server.bin         # Encrypted server configuration (Tor key, identity, paired devices)
    ├── database.db        # Encrypted database (SQLCipher)
    ├── images/            # Encrypted originals (*.umb)
    ├── inters/            # Encrypted 1080 px versions (*.umb)
    ├── thumbs/            # Encrypted 320 px thumbnails (*.umb)
    └── server.lock, server.pid   # Only while the server runs
```

The folder names are random and nothing in them is readable: Umbela finds your Vault by trying your key on each `server.bin`. Back up the whole folder, `.salt` included; without it no password opens the Vaults.

## More than one user

Each `create` with a different username or password makes a new, separate Vault in the same folder, with its own keys, `.onion` address and paired phones. The commands open the Vault that matches the credentials you type.

Every Vault listens on the same local port (`41110`), so only one server can run at a time on the same machine.

## Command-line reference

Umbela uses [Cobra](https://github.com/spf13/cobra). Every command except `create` asks for your username and password.

```text
umbela-cli [command] [flags]

  create                Initializes a new Vault: derives the KEK, generates the
                        Tor keys for the .onion address and creates the
                        encrypted database.
  add <path>            Imports images or a Google Takeout ZIP into the Vault.
                        Flag: --no-albums  do not create albums.
  pair                  Shows a QR code to authorize a phone. The QR disappears
                        from the screen when you finish.
  start                 Starts Tor and runs the
                        server in the background.
  stop                  Stops the background server.
  add-ai-model <file>   Adds an ONNX model (see AI Models).
                        Flags: --type, --name, --default, -t/--threshold,
                        --set-defaults
```

`add` imports `.jpg`, `.jpeg`, `.png`, `.heic` and `.webp` files. A photo already in the Vault (same SHA-256) is skipped, but it is still added to the album of its folder (unless `--no-albums`).

| Variable | Purpose |
|---|---|
| `UMBELA_HOME` | Folder where the Vaults are stored. Defaults to `~/.umbela`. |
| `UMBELA_ORT_LIB` | Path to the ONNX Runtime library. Without it Umbela looks next to the executable, then in `/usr/lib/umbela` and `/usr/local/lib/umbela`. |
| `UMBELA_SEARCH_MODELS` | Folder of the bundled search model. Without it Umbela looks in a `models` folder next to the executable, then in `/usr/lib/umbela/models` and `/usr/local/lib/umbela/models`. |
