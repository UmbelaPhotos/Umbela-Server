# Contributing to Umbela Server

Thanks for helping. Bug reports, docs and code are all welcome.

**Found a security problem?** Do not open an issue: see [SECURITY.md](SECURITY.md).

## Reporting a bug

Open an issue with your operating system, the version, the steps to reproduce it and what you expected to happen. Check that logs or screenshots do not show passwords, recovery keys, pairing codes or your `.onion` address.

## Setup

You need [Go](https://go.dev/dl/) (the version in `go.mod`), a C compiler, `pkg-config` and [libvips](https://www.libvips.org). To run the server you also need `tor`.

```bash
git clone https://github.com/umbela-photos/umbela-server
cd umbela-server
CGO_ENABLED=1 go build -o umbela-cli ./cmd/umbela-cli
```

Umbela keeps its data in `~/.umbela`. **While developing, point it somewhere else** so you never touch a real library:

```bash
export UMBELA_HOME="$(mktemp -d)"
./umbela-cli create
```

## Tests

```bash
go test ./...
```

They run on every push and pull request. Tests must not depend on files or paths of your computer: use `t.TempDir()`.

## Pull requests

- For something big, open an issue first so we can talk about it.
- Keep each pull request about one thing.
- Format with `gofmt`.
- Add a test when you fix a bug or add behavior.
- If you change how keys, encryption or authentication work, explain why in the pull request and update [docs/security.md](docs/security.md).
- The `.proto` files are shared with the [app](https://github.com/umbela-photos/umbela-app): a change to the API needs both sides.

By contributing you agree that your work is released under the [AGPL-3.0](LICENSE).
