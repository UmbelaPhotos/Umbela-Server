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
| `Identify` | No | Signs the app's nonce with the onion key, so the app knows it talks to the right server. |
| `Unlock` | No | Receives the KEK, opens the Vault and returns a session token valid for 24 hours. |
| `GetStatus` | Yes | Tells if the Vault is unlocked. |
| `Lock` | Yes | Closes the Vault and deletes every session. |

**PhotoService** holds everything else: the timeline, images, albums, people, places, search, AI models and the backup from the phone. Every call needs the `Authorization: Bearer <token>` header and returns `Unauthenticated` if the token expired or the Vault is locked; the app then calls `Unlock` again.

The images (`StreamThumbnail`, `StreamIntermediateImage`, `StreamFullImage`) are server streams of `Chunk`s, so a large original does not have to fit in one message. Requests can be up to 64 MiB, for uploads of whole photos.

## Transport

The server speaks HTTP/1.1 and HTTP/2 without TLS (h2c). TLS is not needed inside an onion service: Tor already encrypts the connection end to end and authenticates the server by its address. The app uses HTTP/1.1, because its connection goes through a SOCKS5 tunnel.

Each handler calls `acquire` before using the Vault, so a `Lock` waits for the requests in progress.

## Changing the contract

1. Edit `proto/v1/*.proto`.
2. Regenerate the Go code with [buf](https://buf.build) and `buf.gen.yaml`:

   ```bash
   buf generate internal/api/proto
   ```

3. Copy the same `.proto` files to the app (`umbela_app/proto/v1`) and regenerate its Dart code (see the app's README). Both copies must stay identical.
