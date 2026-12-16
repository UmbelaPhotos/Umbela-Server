# Security

This document describes what Umbela protects, with which algorithms, and where that protection ends. It covers the server (`umbela_server`) and the app (`umbela_app`).

## Threat model

The photos and everything about them are encrypted **end to end**: the app, and `umbela-cli add` on your computer, encrypt them; the server only stores what it cannot open.

| Situation | Protected? |
|---|---|
| The server's disk is stolen or copied | **Yes**, the contents, as far as the password resists guessing |
| The server's host is compromised while the server runs | **Partly**. The server never has the key of your library, but a command that asks for your password there would give it away |
| Someone on the network watches or records the traffic | **Yes**, the contents. Tor also hides who talks to whom |
| Someone records the traffic to decrypt it later with a quantum computer | **Yes**, the contents. Not the metadata |
| Someone who is not paired tries to reach the server | **Yes**, they cannot connect |
| Someone has the Tor key of a paired phone (for example, a photo of the pairing QR) but not the password | **Yes.** Without the password they can only ask to log in. See [Login](#login) |
| The phone is compromised, or stolen unlocked | **Partly.** With biometrics on, the app locks when it leaves the foreground, and `remove-phone` cuts the phone off from the server. Whoever gets in while the app is open, or has malware on the phone, can see the photos |

For an emergency there are ways to [renew the server's credentials](#emergency-actions).

## Algorithms

| Use | Algorithm | Details |
|---|---|---|
| Password to key (KEK) | **Argon2id** | `t=3`, `m=64 MiB`, `p=4`, 32-byte output, 32-byte salt |
| Metadata (one row per photo or album) | **AES-256-GCM** | Key: KEK. Padded to a multiple of 1 KB, bound to the row's id |
| Photos (original, 1080 px, thumbnail) | **AES-256-GCM** | Key: KEK. Bound to the file's name |
| Photo ids | **HMAC-SHA256** | With the KEK over the SHA-256 of the original, as a version 8 UUID: the same photo is found again, and the id says nothing about it |
| Server key file | **AES-256-GCM** | Key: KEK. Random 12-byte nonce before the ciphertext |
| Server configuration | **AES-256-GCM** | Key: SK. Same format |
| Databases on the phone | **SQLCipher** | Random keys, kept with the KEK |
| Onion address | **Ed25519** | Tor v3 onion service |
| Device authorization | **x25519** | Tor v3 client authorization, one key pair per paired phone |
| Tor circuits | **x25519** (ntor) | Provided by Tor |
| Transport inside the onion | **TLS 1.3**, **X25519MLKEM768** | Hybrid post-quantum key exchange. The server accepts no other |
| TLS certificate | **ECDSA P-256** | Self-signed, one per Vault |
| Server authentication | **HMAC-SHA256** | 32-byte secret shared through the pairing QR |
| Login | **Ed25519** | Signature of a random challenge. The key is made from the KEK with HMAC-SHA256 |
| Session token | 32 random bytes | 10 minutes, kept in memory on both sides |

Every encrypted row and file is `nonce (12 bytes) || ciphertext || tag`, with the row's id or the file's name as additional data. A row holds `u32be(length) || protobuf || zeros`. The format is in `internal/crypto` and in the app's `vault_crypto.dart`; both must stay the same.

## Keys and secrets

```text
username + password ──Argon2id(.salt)──▶ KEK
KEK ──AES-256-GCM──▶ rows of <uuid>.db and files/*.umb
KEK ──HMAC─────────▶ photo ids
KEK ──HMAC─────────▶ login key (Ed25519), only its public half in server.bin
KEK ──AES-256-GCM──▶ <uuid>.bin ─────▶ SK (and PreSK while it rotates),
     (key file)                        name of server.bin
SK  ──AES-256-GCM──▶ server.bin ─────▶ onion key, identity secret, TLS key,
     (server/<uuid>.bin)               paired devices, paths of the data
```

| Secret | Created by | Server | Phone |
|---|---|---|---|
| Password | You | Never stored | Never stored |
| KEK | Derived from username and password | Only while `create` or `add` run. Never on disk, never received from the network | Secure storage |
| Server key (SK) | `create`, a new one on every `start`, `startup` and `fresh-start` | In the key file, and in the OS keyring while `startup` is on | Never |
| Onion private key | `create` | In `server.bin` | Never |
| Identity secret | `create` | In `server.bin` | Secure storage |
| TLS private key | `create` | In `server.bin` | Never |
| Client authorization private key | `pair` | Not kept (only the public key) | Secure storage and Tor's keystore |

- **KEK input:** `u32be(len(user)) || user || u32be(len(pass)) || pass`, with the username NFKC normalized and case folded and the password NFKC normalized. The app derives the same key (`kek_deriver.dart`), so both must change together.
- **The username adds little.** It is usually easy to guess and the salt is not secret: the strength of the KEK is the strength of the password.
- **SK:** 32 random bytes that encrypt `server.bin`, so the background server can start without the KEK. Every `start` and `startup` generates a new one. While it rotates, the key file keeps the previous key (`PreSK`) until `server.bin` is rewritten, so a failure or a power cut in the middle never leaves the files unreadable. The next rotation finishes the pending one first.
- **Salt:** `~/.umbela/.salt`, shared by every user. Losing it makes everything unreadable.

## Data at rest

Everything is in `~/.umbela`, and every file but `.salt` has a random UUID as its name. This document calls `server.bin` the server configuration and *key file* the file with the SK: on disk they are `server/<uuid>.bin` and `<uuid>.bin`. The key file knows the name of `server.bin`, and `server.bin` the path of the database.

Each user's database is a plain SQLite file, but what it holds is encrypted: names, dates, places, albums and the names of each photo's files are all inside the encrypted data of its row. The files of every user are together in `files/`. There is no list of users: to find yours from the terminal, the KEK is tried on every key file.

| Column | What it shows |
|---|---|
| `id` | A random or keyed id |
| `seq` | The order of the changes |
| `deleted` | Whether the row was deleted |
| `data` | Encrypted |
| `ai_faces`, `ai_search`, `ai_labels` | Whether a photo was already processed by each kind of model |

So a copy of the disk still shows: how many Vaults, photos and albums there are, which rows are photos, the size of each file (and so of each original) and the dates the files were written.

## Network

```text
┌─ Tor: hides who talks to whom, only paired devices get in
│  ┌─ TLS 1.3 with X25519MLKEM768: protects the contents
│  │  ┌─ Identify: proves that the TLS endpoint is your server
│  │  │  ┌─ End to end encryption: the server cannot read what it stores
```

The API listens only on `127.0.0.1`, on port `41110` or the next free one. The embedded Tor publishes it as an onion service, so there is no port forwarding, public DNS or reverse proxy.

### Client authorization

Only the devices added with `umbela-cli pair` can decrypt the service's descriptor, which is needed to connect to it. The server reads the list of devices when it starts.

### One hop mode

By default (`one_hop_enabled` in the configuration) the service is a **single onion service**: the server connects to the Tor network with one hop instead of three. The phone still builds its usual three-hop circuit, so a connection crosses about four relays instead of six, which makes browsing the library much faster.

The trade-off is that the **server is not anonymous**: the relay it connects to sees its IP address. The phone stays anonymous. Turn it off if the location of your server must stay hidden.

### TLS inside the onion

Tor already encrypts the connection end to end, but it negotiates its keys with x25519, which a future quantum computer could break on recorded traffic. So the API also speaks TLS 1.3 with the hybrid `X25519MLKEM768` exchange: recorded traffic stays closed unless both x25519 and ML-KEM-768 are broken.

The certificate is self-signed, so the app does not check it against any authority. It accepts the first one it sees for the paired `.onion`, refuses any other while it runs, and verifies it with `Identify`.

### Identify

Before asking for anything else, the app sends a random 32-byte nonce and the server answers:

```text
HMAC-SHA256(identity secret, "umbela-identify-v2" || nonce || SHA-256(certificate))
```

The app computes the same with the certificate of its own connection. A server without the secret fails, and so does an intermediary that forwards the answer of the real server through its own certificate.

### Login

Reaching the server is not enough to use it: every method but `Identify` and the login itself needs a session token.

1. The app asks for a challenge (`Challenge`): 32 random bytes, good for one try and for 2 minutes.
2. It signs `"umbela-login-v1" || nonce || SHA-256(certificate)` with the login key, which it makes from the KEK.
3. The server checks the signature with the public half, saved in `server.bin` by `create`, and hands out a token that lasts 10 minutes (`Login`).

Neither the password nor the KEK travels, and the server keeps nothing that opens a photo. The certificate in the signature keeps it from being passed on to another server. Wrong signatures are answered one per second.

So a **paired phone's key without the password** (for example, from a photo of the QR) cannot read, delete, upload or press panic. It can still ask for challenges and try passwords against `Login`, so use a strong one. `remove-phone` removes one paired phone and `fresh-start` removes all of them.

The token does not protect against whoever controls the server's computer: they can change the files directly.

## Pairing and unlocking

1. `umbela-cli pair` shows a QR with `umbela://pair?onion=…&port=…&salt=…&id=…&auth=…`: the address, the salt, the identity secret and the phone's x25519 private key. It is drawn on the terminal's alternate screen, so it does not stay in the scrollback.
2. The app derives the KEK from the username and password.
3. The app calls `Identify` and stops if the answer is wrong.
4. The app logs in (see [Login](#login)). The password is right if the server takes the signature.

## On the phone

- The KEK and the pairing data are kept in the Android Keystore or iOS Keychain through `flutter_secure_storage`.
- The **library** is a copy of the rows, decrypted, in a SQLCipher database: dates, places, names and albums of every photo. Its random key is kept with the KEK.
- The thumbnails and 1080 px versions you have already seen are cached encrypted with AES-256-GCM and SQLCipher, under another random key. The cache can be cleared from the security sheet.
- **With biometrics on** (the default), reading the KEK asks for fingerprint or face; when the app goes to the background it locks, closes the library and wipes the keys.
- **With biometrics off**, the KEK is read without asking and the app never locks.

## In memory

- The background server turns off core dumps and, on Linux, marks itself as not dumpable, so other processes cannot read its memory with `ptrace`. On Windows it takes away from other processes the right to read or change its memory (an administrator with the debug privilege can still), and turns off the crash error box. Memory is not locked against swap (`mlockall` would need a high `RLIMIT_MEMLOCK` and could stop the ONNX models from loading), so use encrypted swap.
- `start` reads the key file and `server.bin` with the KEK, rotates the SK and wipes the KEK. It passes the SK (and the previous one, if a rotation was left half done) and the name of `server.bin` to the background server through a pipe (`stdin`), never as an argument, so they do not show in the process list. **The background server never receives the KEK.**
- The server holds the onion key, the identity secret and the TLS key in memory until `stop`. It never holds a key of your library.
- `create` and `add` hold the library keys while they run, and `add` reads your photos in plaintext.
- Overwriting keys is best effort. Go and Dart can keep copies that the program cannot reach, and the operating system can write memory to swap.
- Tor runs with a temporary data folder (mode `0700`) that is deleted when the server stops. The onion key is given to Tor through its control port, not as a file.

## Startup at login

`umbela-cli startup` makes the server start every time you log in, without asking for the password.

- It generates a new SK like `start` does and saves it, with the name of `server.bin`, in the **operating system keyring** (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows). Never in a file. If there is no keyring, `startup` fails instead of falling back to a plain file.
- It registers a program that runs at login (a systemd user unit on Linux, a launch agent on macOS, a scheduled task on Windows). That program reads the keyring and launches the same background server that `start` does.
- **What that key opens:** `server.bin` only (onion key, identity secret, TLS key, paired devices). It does not open your library: that needs your password, which stays on the phone.
- `startup` refuses to run while the server is running, and `stop` removes the keyring entry and the startup program. Starting again always generates new keys, so a key that is left behind in a backup of the keyring opens nothing newer.
- Without a session (a server that nobody logs in to) nothing runs: the keyring and the user services exist only while the user is logged in.

## Emergency actions

| Action | Where | What it needs | What it does | Photos |
|---|---|---|---|---|
| **Fresh start** | `umbela-cli fresh-start` | Username and password, server stopped | New server credentials and a new SK | Kept |
| **Panic** | App, "Panic: stop server" | A paired phone and the password | New server credentials and stops the server | Kept |

Both also remove the startup at login and its key in the keyring. There is no command to destroy a library yet: delete the files of that user in `~/.umbela`, and every copy of them.

### New server credentials

`server.bin` is what lets someone reach the server or pose as it. Fresh start and panic replace it with a new one: a new onion address, identity secret and TLS key, and **no paired devices**. Whatever was copied from the old one, and every phone paired before, no longer works. To use the server again run `pair` and then `start`.

- The new file is written to a temporary file and renamed over the old one, so there is never a moment without a `server.bin`. The settings (ports, workers, one hop mode) go back to their defaults.
- `fresh-start` also **rotates the SK**, so old blocks of the file left on the disk cannot be opened with the current key. If it fails, the old credentials may still be in place: run it again.
- **Panic cannot rotate the SK**, because the running server does not have the KEK. The next `start` rotates it.
- Panic stops the server even if writing the new credentials fails.
- The app erases its library and cache, but keeps the profile and its stored KEK. Delete that profile from the app: the password is still the same.

## Post-quantum status

| Layer | Resists a quantum computer? |
|---|---|
| Data at rest | **Yes.** Only symmetric algorithms, given a strong password |
| Contents in transit | **Yes.** Hybrid X25519 and ML-KEM-768 |
| Server authentication | **Partly.** The HMAC is, but the certificate it vouches for is ECDSA. An attacker who manages to see the certificate could compute its key and pass as the server |
| Client authorization | **In practice.** x25519, but the phone's public key is never published, and it is needed for the attack. This is a consequence of Tor's design, not a guarantee of it |
| Onion address and Tor circuits | **No.** Ed25519 and x25519. Only Tor can change this |

The certificate travels encrypted, so recording traffic is not enough to see it: an attacker has to be able to connect to the server, for example with a leaked QR, or intercept the connection by breaking Tor while it happens.

## Known limits

### Server

- **With `startup` on, anyone who controls your user session can start the server.** Any program that runs as your user can read the keyring entry. It gets the server's identity and keys, not the photos.
- **The server can lose or hold back data.** Whoever controls it can delete rows and files, or return an older version of a row. The app only notices when the whole database went back.
- **Sizes and dates are visible.** See [Data at rest](#data-at-rest).
- **The recovery key is the KEK.** Whoever has it can read your library and set a new password. Changing the password gives you a new one. Without the password and without the key, the photos are lost.
- **Files of an interrupted upload stay on the server.** Nothing uses them and nothing removes them yet.

### App

- **The client authorization key is also in a plain file.** Tor reads it from `tor_state/keystore` in the app's private storage, outside the Keystore.
  Removing the profile deletes it, and Android backups and device transfers are disabled.
- **On iOS that file is not excluded from device backups.**
- **A stored KEK is the master key.** A phone that has it, plus a copy of the server's disk, opens the library.
- **Sharing a photo takes it out of Umbela.** It is handed to other apps unencrypted, through a temporary file.
- **Screenshots are not blocked.**

### Outside Umbela's control

- The map downloads tiles from OpenFreeMap through Tor: it does not learn who you are, but it sees which areas are requested.
- Umbela has not had an independent security audit.
