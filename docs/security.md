# Security

This document describes what Umbela protects, with which algorithms, and where that protection ends. It covers the server (`umbela_server`) and the app (`umbela_app`).

## Threat model

| Situation | Protected? |
|---|---|
| The server's disk is stolen or copied while the server is stopped | **Yes**, as far as the password resists guessing |
| Someone on the network watches or records the traffic | **Yes**, the contents. Tor also hides who talks to whom |
| Someone records the traffic to decrypt it later with a quantum computer | **Yes**, the contents. Not the metadata |
| Someone who is not paired tries to reach the server | **Yes**, they cannot connect |
| The server's host is compromised while the server runs | **No** |
| The phone is compromised, or stolen unlocked | **No** |

For an emergency there are ways to [renew the server's credentials or destroy the keys](#emergency-actions).

## Algorithms

| Use | Algorithm | Details |
|---|---|---|
| Password to key (KEK) | **Argon2id** | `t=3`, `m=64 MiB`, `p=4`, 32-byte output, 32-byte salt |
| Vault configuration and server key file | **AES-256-GCM** | Key: KEK. Random 12-byte nonce before the ciphertext |
| Server configuration | **AES-256-GCM** | Key: SK. Same format |
| Photos (original, intermediate, thumbnail) | **AES-256-GCM** | Key: DEK. Random 12-byte nonce before each file |
| Database | **SQLCipher 4.4.2** | AES-256-CBC with HMAC-SHA512 per 4096-byte page. The DEK is the raw key |
| Onion address | **Ed25519** | Tor v3 onion service |
| Device authorization | **x25519** | Tor v3 client authorization, one key pair per paired phone |
| Tor circuits | **x25519** (ntor) | Provided by Tor |
| Transport inside the onion | **TLS 1.3**, **X25519MLKEM768** | Hybrid post-quantum key exchange. The server accepts no other |
| TLS certificate | **ECDSA P-256** | Self-signed, one per Vault |
| Server authentication | **HMAC-SHA256** | 32-byte secret shared through the pairing QR |
| Session token | 32 random bytes | Valid for 10 minutes |
| Duplicate detection | **SHA-256** | Hash of each original, kept inside the database |

## Keys and secrets

```text
username + password ──Argon2id(.salt)──▶ KEK
KEK ──AES-256-GCM──▶ vault.bin ─────▶ DEK
KEK ──AES-256-GCM──▶ serverKey.bin ─▶ SK (and PreSK while it rotates)
SK  ──AES-256-GCM──▶ server.bin ────▶ onion key, identity secret,
                                      TLS key, paired devices
DEK ──SQLCipher────▶ database.db
DEK ──AES-256-GCM──▶ images/, inters/, thumbs/ (*.umb)
```

| Secret | Created by | Server | Phone |
|---|---|---|---|
| Password | You | Never stored | Never stored |
| KEK | Derived from username and password | Never on disk | Secure storage |
| DEK | `create` | In `vault.bin` | Never |
| Server key (SK) | `create`, a new one on every `start`, `startup` and `fresh-start` | In `serverKey.bin`, and in the OS keyring while `startup` is on | Never |
| Onion private key | `create` | In `server.bin` | Never |
| Identity secret | `create` | In `server.bin` | Secure storage |
| TLS private key | `create` | In `server.bin` | Never |
| Client authorization private key | `pair` | Not kept (only the public key) | Secure storage and Tor's keystore |

- **KEK input:** `u32be(len(user)) || user || u32be(len(pass)) || pass`, with the username NFKC normalized and case folded and the password NFKC normalized. The app derives the same key (`kek_deriver.dart`), so both must change together.
- **The username adds little.** It is usually easy to guess and the salt is not secret: the strength of the KEK is the strength of the password.
- **DEK:** 32 random bytes. The photos are encrypted with it and not with the KEK, so changing the password only needs `vault.bin` and `serverKey.bin` to be encrypted again.
- **SK:** 32 random bytes that encrypt `server.bin`, so the background server can start without the KEK. Every `start` and `startup` generates a new one. While it rotates, `serverKey.bin` keeps the previous key (`PreSK`) until `server.bin` is rewritten, so a failure or a power cut in the middle never leaves the files unreadable. The next rotation finishes the pending one first.
- **Salt:** `~/.umbela/.salt`, shared by every Vault in the folder. Losing it makes every Vault unreadable.

## Data at rest

The configuration, the database and every version of every photo are encrypted. There is no list of users: to log in, the server tries to decrypt each Vault's `serverKey.bin` with the KEK.

What a copy of the disk still shows: how many Vaults and photos there are, the size of each file and their modification times.

## Network

```text
┌─ Tor: hides who talks to whom, only paired devices get in
│  ┌─ TLS 1.3 with X25519MLKEM768: protects the contents
│  │  ┌─ Identify: proves that the TLS endpoint is your server
│  │  │  ┌─ Session token: authorizes each call
```

The API listens only on `127.0.0.1:41110`. The embedded Tor publishes it as an onion service, so there is no port forwarding, public DNS or reverse proxy.

### Client authorization

Only the devices added with `umbela-cli pair` can decrypt the service's descriptor, which is needed to connect to it. The server reads the list of devices when it starts.

### One hop mode

By default (`one_hop_enabled` in the configuration) the service is a **single onion service**: the server connects to the Tor network with one hop instead of three. The phone still builds its usual three-hop circuit, so a connection crosses about four relays instead of six, which makes browsing the library much faster.

The trade-off is that the **server is not anonymous**: the relay it connects to sees its IP address. The phone stays anonymous. Turn it off if the location of your server must stay hidden.

### TLS inside the onion

Tor already encrypts the connection end to end, but it negotiates its keys with x25519, which a future quantum computer could break on recorded traffic. So the API also speaks TLS 1.3 with the hybrid `X25519MLKEM768` exchange: recorded traffic stays closed unless both x25519 and ML-KEM-768 are broken.

The certificate is self-signed, so the app does not check it against any authority. It accepts the first one it sees for the paired `.onion`, refuses any other while it runs, and verifies it with `Identify`.

### Identify

Before sending the KEK, the app sends a random 32-byte nonce and the server answers:

```text
HMAC-SHA256(identity secret, "umbela-identify-v2" || nonce || SHA-256(certificate))
```

The app computes the same with the certificate of its own connection. A server without the secret fails, and so does an intermediary that forwards the answer of the real server through its own certificate.

### Sessions

Only `Identify` and `Unlock` work without a token. `Unlock` receives the KEK, opens the Vault with it, wipes it and returns a token that the app sends as `Bearer` on every other call. A token lasts 10 minutes and is not renewed: after that the app sends the KEK again. Tokens live only in the server's RAM. `Lock` deletes all of them, from every device.

When no token is valid the server locks the Vault by itself, unless the background worker still has photos to process (the first scan of a big library, for example). It stays open until the queue is empty and then locks.

## Pairing and unlocking

1. `umbela-cli pair` shows a QR with `umbela://pair?onion=…&port=…&salt=…&id=…&auth=…`: the address, the salt, the identity secret and the phone's x25519 private key. It is drawn on the terminal's alternate screen, so it does not stay in the scrollback.
2. The app derives the KEK from the username and password.
3. The app calls `Identify` and stops if the answer is wrong.
4. `Unlock` sends the KEK.

**Treat the QR as a secret.** Whoever has it can connect to the server, although they still need the password to open the Vault.

## On the phone

- The KEK, the pairing data and the timeline cache (ids, dates and blurhashes of the newest 1000 photos, no images) are kept in the Android Keystore or iOS Keychain through `flutter_secure_storage`.
- **With biometrics on** (the default), reading the KEK asks for fingerprint or face and the app locks when it goes to the background.
- **With biometrics off**, the KEK is read without asking and the app never locks.
- The session token is kept only in RAM.

## In memory

- The background server turns off core dumps and, on Linux, marks itself as not dumpable, so other processes cannot read its memory with `ptrace`. On Windows it takes away from other processes the right to read or change its memory (an administrator with the debug privilege can still), and turns off the crash error box. Memory is not locked against swap (`mlockall` would need a high `RLIMIT_MEMLOCK` and could stop the ONNX models from loading), so use encrypted swap.
- `start` reads `serverKey.bin` and `server.bin` with the KEK, rotates the SK and wipes the KEK. It passes the SK (and the previous one, if a rotation was left half done) and the Vault's folder to the background server through a pipe (`stdin`), never as an argument, so they do not show in the process list. **The background server never receives the KEK.**
- The Vault starts locked: neither `start` nor the background server reads `vault.bin`, so the DEK is not in memory until the first `Unlock`.
- `Lock` closes the database and overwrites the DEK. **It does not remove everything:** the onion key, the identity secret and the TLS key stay in memory until `stop`.
- Overwriting keys is best effort. Go and Dart can keep copies that the program cannot reach, and the operating system can write memory to swap.
- Tor runs with a temporary data folder (mode `0700`) that is deleted when the server stops. The onion key is given to Tor through its control port, not as a file.

## Startup at login

`umbela-cli startup` makes the server start every time you log in, without asking for the password.

- It generates a new SK like `start` does and saves it, with the Vault's folder, in the **operating system keyring** (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows). Never in a file. If there is no keyring, `startup` fails instead of falling back to a plain file.
- It registers a program that runs at login (a systemd user unit on Linux, a launch agent on macOS, a scheduled task on Windows). That program reads the keyring and launches the same background server that `start` does.
- **What that key opens:** `server.bin` only (onion key, identity secret, TLS key, paired devices). It does not open the Vault: the DEK stays encrypted with the KEK, and the photos still need your password from the phone.
- `startup` refuses to run while the server is running, and `stop` removes the keyring entry and the startup program. Starting again always generates new keys, so a key that is left behind in a backup of the keyring opens nothing newer.
- Without a session (a server that nobody logs in to) nothing runs: the keyring and the user services exist only while the user is logged in.

## Emergency actions

| Action | Where | What it needs | What it does | Photos |
|---|---|---|---|---|
| **Fresh start** | `umbela-cli fresh-start` | Username and password, server stopped | New server credentials and a new SK | Kept |
| **Panic** | App, "Panic: stop server" | A paired phone with a session | New server credentials and stops the server | Kept |
| **Self-destruct** | App, "Self-destruct server" | A session, plus username and password typed again | Destroys the keys and stops the server | **Lost for good** |
| **Self-destroy** | `umbela-cli self-destroy` | Username, password and typing `destroy`, server stopped | Destroys the keys | **Lost for good** |

All of them also remove the startup at login and its key in the keyring.

### New server credentials

`server.bin` is the most exposed part: it is what lets someone reach the server or pose as it. Fresh start and panic replace it with a new one: a new onion address, identity secret and TLS key, and **no paired devices**. Whatever was copied from the old one, and every phone paired before, no longer works. To use the server again run `pair` and then `start`.

- The new file is written to a temporary file and renamed over the old one, so there is never a moment without a `server.bin`. The settings (ports, workers, one hop mode) go back to their defaults.
- `fresh-start` also **rotates the SK**, so old blocks of the file left on the disk cannot be opened with the current key. If it fails, the old credentials may still be in place: run it again.
- **Panic cannot rotate the SK**, because the running server does not have the KEK. The next `start` rotates it.
- Panic only needs a session token: whoever holds an unlocked paired phone can use it. It costs you pairing again, not data.
- Panic stops the server even if writing the new credentials fails.
- The app erases its cache, but keeps the profile and its stored KEK. Delete that profile from the app: the password is still the same.

### Destroying the keys

The photos and the database are encrypted with the DEK, which only exists in `vault.bin`. Self-destruct overwrites `vault.bin` and `serverKey.bin` with zeros, forces the write to disk and deletes them. Without them the rest of the folder (photos, database, `server.bin`) cannot be decrypted by anyone, not even with the password.

- **The token is not enough.** The app asks for the username and password, and the server checks that the derived KEK opens `serverKey.bin` before touching anything. A stored or biometric KEK is not used.
- The server locks the Vault and wipes the DEK from memory first. Then the app removes the profile, its KEK and its cache.
- The files are **not** deleted as a whole: the encrypted photos stay and take up space until you remove the folder.
- If it is interrupted, `vault.bin` goes first and login still works while `serverKey.bin` exists, so you can run it again.

**What it cannot guarantee.** Overwriting a file does not always overwrite the same place on the disk:

- SSDs, copy-on-write filesystems (Btrfs, ZFS, APFS) and snapshots, including those of virtual machines, can keep the old blocks.
- Earlier versions of `vault.bin` (written by `change-credentials`) may still be in free space. They hold the same DEK, encrypted with the old password.
- **Any backup or copy of the folder still has the keys.** Destroy those too.

Someone with one of those old copies of `vault.bin` and its password can still open the photos. Full-disk encryption on the server makes recovering the leftovers much harder.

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

- **Destroying keys is best effort.** See [Destroying the keys](#destroying-the-keys).
- **With `startup` on, anyone who controls your user session can start the server.** Any program that runs as your user can read the keyring entry. It gets the server's identity and keys, not the photos.
- **A running server can read your photos.** It decrypts them to stream them and to run the AI models.
- **No way to revoke a device.** There is no command to remove a paired phone, and paired devices have no names.
- **No recovery key.** A lost password means lost photos. `change-credentials` changes the username and password, but it needs the old ones.
- **All devices share the identity secret**, so a paired device holds what is needed to answer `Identify`.
- **No limit on login attempts.** Only paired devices can try.
- **Files are not bound to their names.** Someone who can write to the disk could swap or restore encrypted files without being detected.
- **ZIP imports leave plaintext for a while.** `add` extracts them into a temporary folder inside the source folder. It is removed afterwards, but not wiped.

### App

- **The client authorization key is also in a plain file.** Tor reads it from `tor_state/keystore` in the app's private storage, outside the Keystore.
  Removing the profile deletes it, and Android backups and device transfers are disabled.
- **On iOS that file is not excluded from device backups.**
- **A stored KEK is the master key.** A phone that has it, plus a copy of the server's disk, opens the Vault.
- **Sharing a photo takes it out of Umbela.** It is handed to other apps unencrypted, through a temporary file.
- **Screenshots are not blocked.**

### Outside Umbela's control

- The map downloads tiles from OpenFreeMap through Tor: it does not learn who you are, but it sees which areas are requested.
- Umbela has not had an independent security audit.
