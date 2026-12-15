# vault

A Vault is the library of one user: a `~/.umbela/<uuid>.db` database and its `.umb` files in `~/.umbela/files/`, which every user shares. Nothing here can read what the server holds; only `create` and `add`, where you type your password, encrypt.

| File | Responsibility |
|---|---|
| `vault.go` | `Vault`: `SetUp` opens the database and `ShutDown` closes it. |
| `items.go` | The encrypted rows: `Changes` and `Put`. |
| `files.go` | Saving, reading and erasing `.umb` files. |
| `add_photos.go` | `umbela-cli add`: scans a folder or ZIP with [internal/ingestion](../ingestion/README.md) and writes the encrypted photos and albums. |
| `find.go` | `FindUser`: tries the KEK on every key file (the `.bin` files of the folder; each `server.bin` is apart, in `server/`). That is how a user is found without storing the username anywhere. |
| `errors.go` | Errors of the package. |
| `ai.go`, `search.go`, `background.go` | The AI of the previous design, behind the `ai` build tag: not compiled until the models can run with the user's key. |
