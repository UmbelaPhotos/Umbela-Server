# tor

Starts a Tor process, publishes the Vault's `.onion` service and stops it. It uses [bine](https://github.com/cretz/bine) to talk to Tor's control port.

## How it starts

1. `NewController` creates a temporary data folder (mode `0700`) that `Stop` deletes.
2. `CreateOrRecoverKey` takes the Ed25519 key from the configuration, or creates it the first time (`umbela-cli create`).
3. `Start` launches Tor, waits until it is connected and sends `ADD_ONION` with the key, the paired devices (`ClientAuthV3`) and port 80 forwarded to `127.0.0.1:41110`, where the API listens. bine does not support client authorization, so `addOnionV3` writes that command itself.

The key never touches Tor's data folder: it goes through the control port.

## Which Tor

`bundledTor` looks for `tor/tor.exe` (or `tor/tor`) next to the executable, with the GeoIP files in `data/`, as the Windows download ships them. If there is none, the `tor` in the `PATH` is used.

## One hop mode

With `one_hop_enabled` (the default), Tor runs with `HiddenServiceSingleHopMode` and `HiddenServiceNonAnonymousMode`, no SOCKS port, and the service gets the `NonAnonymous` flag. The server reaches the network in one hop instead of three, which makes the connection much faster, but its IP is not hidden. The trade-off is explained in [docs/security.md](../../docs/security.md#one-hop-mode).

## Identity

`SignNonce` signs `"umbela-identify-v1" || nonce` with the onion key. The app calls it through `Identify` and checks the signature against the public key of the QR before sending the KEK.

New paired devices are only read at start, so a running server must be restarted after `pair`.
