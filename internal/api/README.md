# api

The network API that the app uses, built with [Connect](https://connectrpc.com) on top of Protocol Buffers. It only listens on `127.0.0.1:41110`; Tor forwards the `.onion` traffic there.

| Folder | Contents |
|---|---|
| `proto/v1` | The contract: `auth.proto` and `photo.proto`. |
| `pb` | Code generated from the contract. **Do not edit it by hand.** |
| `server` | `server.go` starts everything; `auth_server.go` and `photo.server.go` implement the services. |
| `interceptors` | `auth.go` checks the session token of every call. |

## Services

**AuthService**

| RPC | Needs a session | What it does |
|---|---|---|
| `Identify` | No | Answers the app's nonce with an HMAC over it and the TLS certificate, so the app knows it talks to the right server. |
| `Unlock` | No | Receives the KEK, opens the Vault and returns a session token valid for 10 minutes. |
| `GetStatus` | Yes | Tells if the Vault is unlocked. |
| `Lock` | Yes | Closes the Vault and deletes every session. |
| `Shutdown` | Yes | The panic button: replaces `server.bin` with new credentials, removes the startup and stops the server. |
| `SelfDestruct` | Yes, and the KEK | Checks the KEK, destroys `vault.bin` and `serverKey.bin` and stops the server. Returns `PermissionDenied` with a wrong KEK. |

**PhotoService** holds everything else: the timeline, images, albums, people, places, search, AI models and the backup from the phone. Every call needs the `Authorization: Bearer <token>` header and returns `Unauthenticated` if the token expired or the Vault is locked; the app then calls `Unlock` again.

The images (`StreamThumbnail`, `StreamIntermediateImage`, `StreamFullImage`) are server streams of `Chunk`s, so a large original does not have to fit in one message. Requests can be up to 64 MiB, for uploads of whole photos.

## Transport

The server speaks HTTP/1.1 over TLS 1.3 and only accepts the hybrid post-quantum exchange `X25519MLKEM768` (`server/tls.go`). Tor already encrypts and authenticates the connection, but its key exchange is not post-quantum; see [security.md](../../docs/security.md#tls-inside-the-onion).

Each handler calls `acquire` before using the Vault, so a `Lock` waits for the requests in progress.

## Changing the contract

1. Edit `proto/v1/*.proto`.
2. Regenerate the Go code with [buf](https://buf.build) and `buf.gen.yaml`:

   ```bash
   buf generate internal/api/proto
   ```

3. Copy the same `.proto` files to the app (`umbela_app/proto/v1`) and regenerate its Dart code (see the app's README). Both copies must stay identical.
