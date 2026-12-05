# Security

Umbela is built in **Go** around a minimal attack surface and a **Zero-Trust System/Host** threat model: a disk or a server that is turned off, stolen or copied tells nothing about your photos.

## Zero-Knowledge at rest

All configuration artifacts, the database, every image version and the Tor keys are stored encrypted. A server at rest cannot inspect the database or file system unless the user supplies their passphrase.

### Keys

```text
username + password ──Argon2id(.salt)──▶ KEK          (never stored)
KEK ──AES-256-GCM──▶ config.bin ──▶ DEK, Tor Ed25519 key, paired devices
DEK ──SQLCipher──▶ database.db
DEK ──AES-256-GCM──▶ images/, inters/, thumbs/ (*.umb)
```

- **KEK** (Key Encryption Key): Argon2id with `t=3`, `m=64 MiB`, `p=4`, 32 bytes. The input is `u32be(len(user)) || user || u32be(len(pass)) || pass`, with the username NFKC normalized and case folded and the password NFKC normalized. The app derives the same key (`kek_deriver.dart`), so both must change together.
- **DEK** (Data Encryption Key): 32 random bytes created with the Vault. It is stored only inside `config.bin`, encrypted with the KEK, so a password change would not need to encrypt the photos again.
- The salt (`~/.umbela/.salt`, 32 bytes) is shared by every Vault in the folder. It is not secret, but losing it makes every Vault unreadable.

### Primitives

| Concern | Primitive | Details |
|---|---|---|
| **Key derivation** | **Argon2id** | `golang.org/x/crypto/argon2`, parameters above. |
| **Symmetric encryption** | **AES-256-GCM** | Go standard library. A random 12-byte nonce is prepended to each file. |
| **Database** | **SQLCipher** | The DEK is the raw key, 4096-byte pages. |
| **Network identity** | **Ed25519** | Private key of the `.onion` service, stored inside `config.bin`. It also signs the app's `Identify` challenge. |
| **Device authorization** | **x25519** | Tor v3 client authorization: one key pair per paired phone. |
| **Duplicate detection** | **SHA-256** | Hash of each original, stored inside the encrypted database. |
| **RAM hygiene** | `CleanBytes` | Explicit byte overwriting to prevent sensitive memory leakage before Go's garbage collector reclaims it. |

## In-memory isolation

No secret is written to disk in plaintext. The KEK reaches the background server through a pipe (`stdin`), never as an argument, so it does not show in the process list. Session tokens live only in RAM for 24 hours. `Lock` (from the app) closes the database and zeroes the DEK and the KEK in memory; `stop` ends the whole process.

Tor runs with a temporary data folder (mode `0700`) that is deleted when the server stops; the `.onion` key is given to Tor through its control port, not as a file.

## Native onion connectivity

The server embeds and manages a Tor daemon. Every Vault publishes a **Hidden Service v3**, reachable only through the Tor network. That eliminates the need for:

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
                                           │   Temporary Tor dir (0700)    │
                                           └───────────────────────────────┘
```

The service uses **client authorization**: without a key from `umbela-cli pair`, nobody can even see that the address exists.

### One hop mode

By default (`one_hop_enabled` in the configuration) the service is a **single onion service**: the server connects to the Tor network with one hop instead of three. The phone still builds its usual three-hop circuit, so a connection crosses about four relays instead of six, which makes browsing the library much faster.

The trade-off is that the **server is not anonymous**: the relay it connects to sees its IP address. The phone stays anonymous, and the traffic is still end-to-end encrypted by Tor. Umbela does not try to hide where the server is, only to keep it closed to everyone but your devices, so this is the default. Turn it off if the location of your server must stay hidden.

## Pairing and unlocking

1. `umbela-cli pair` shows a QR with `umbela://pair?onion=…&port=…&salt=…&pk=…&auth=…`: the address, the salt, the server's Ed25519 public key and the phone's x25519 private key.
2. The app derives the KEK from the username and password.
3. Before sending it, the app calls `Identify` with a random nonce and checks the Ed25519 signature against `pk`. A different server cannot pass this check.
4. `Unlock` sends the KEK. The server opens the Vault with it and returns a session token that the app sends as `Bearer` on every other call.

## Known limits

- **The server sees your photos while it is unlocked.** It decrypts them to stream them and to run the AI models. This protects a server at rest, not a compromised host while it runs.
- **Transport is not post-quantum.** Data at rest only uses symmetric primitives (AES-256, Argon2id, SHA-256), which resist quantum attacks. The KEK, however, travels inside Tor, which relies on x25519; recorded traffic could be decrypted by a future quantum computer.
- **Temporary plaintext files.** `add` extracts ZIP files into a temporary folder inside the source folder, and phone uploads are written to the system's temporary folder while they are processed. Both are removed afterwards, but they are not wiped.
- **Lost password, lost photos.** There is no recovery key yet.
