# api

The network API that the app uses, built with [Connect](https://connectrpc.com) on top of Protocol Buffers. It only listens on `127.0.0.1`, on port `41110` or the next free one; Tor forwards the `.onion` traffic there.

| Folder | Contents |
|---|---|
| `proto/v1` | The contract: `auth.proto`, `sync.proto` and `item.proto`. |
| `pb` | Code generated from the contract. **Do not edit it by hand.** |
| `server` | `server.go` starts everything; `auth_server.go` and `sync_server.go` implement the services. |

## Services

Reaching the server needs the Tor key of a paired phone, and using it needs a session token: the app gets one by signing a challenge with a key made from the password (see [security.md](../../docs/security.md#login)). Only `Identify`, `Challenge` and `Login` work without it (`interceptors/auth.go`).

**AuthService**

| RPC | What it does |
|---|---|
| `Identify` | Answers the app's nonce with an HMAC over it and the TLS certificate, so the app knows it talks to the right server. |
| `Challenge` | A random number to sign, good for one try. |
| `Login` | Checks the signature and hands out a token that lasts 10 minutes. |
| `Shutdown` | The panic button: replaces `server.bin` with new credentials, removes the startup and stops the server. |

**SyncService** moves encrypted rows and files that the server cannot open.

| RPC | What it does |
|---|---|
| `Changes` | The rows written after a `seq`, oldest first. |
| `Put` | Writes several rows at once, or none. Each says the `seq` it replaces (0: it must not exist); if another device wrote first, the current rows come back. It can also erase files. |
| `PutFile` | Saves a new file. It never overwrites one. |
| `GetFile` | Streams a file in `Chunk`s. |

`item.proto` has no service: it is what goes inside the encrypted data of a row.

## Transport

The server speaks HTTP/1.1 over TLS 1.3 and only accepts the hybrid post-quantum exchange `X25519MLKEM768` (`server/tls.go`). Tor already encrypts and authenticates the connection, but its key exchange is not post-quantum; see [security.md](../../docs/security.md#tls-inside-the-onion).

## Changing the contract

1. Edit `proto/v1/*.proto`.
2. Regenerate the Go code with [buf](https://buf.build) and `buf.gen.yaml`:

   ```bash
   buf generate internal/api/proto
   ```

3. Copy the same `.proto` files to the app (`umbela_app/proto/v1`) and regenerate its Dart code (see the app's README). Both copies must stay identical.
