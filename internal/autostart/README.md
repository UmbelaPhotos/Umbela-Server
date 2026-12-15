# autostart

Makes the server start every time the user logs in (`umbela-cli startup`). The key it needs lives in the operating system keyring, never in a file of the user folder.

## How it works

```text
startup (with credentials)             at every login
  new SK ──▶ keyring                     OS runs: umbela-cli startup --boot <folder>
  register the startup program ───────▶  reads the keyring ──▶ daemon.Spawn ──▶ background server
```

What goes in the keyring is the same package `start` sends to the background server through `stdin`: the SK, the previous SK if a rotation was left half done, and the name of `server.bin`. The background server (`runDaemon` in `cmd/umbela-cli/cmd/start.go`) does not know where it came from. `stop` calls `Disable`, which removes both the keyring entry and the startup program.

## Files

| File | Responsibility |
|---|---|
| `autostart.go` | `Enable`, `Secret` and `Disable`: keyring ([go-keyring](https://github.com/zalando/go-keyring)) plus the startup program. The keyring entry is named after the folder, so every Vault has its own. |
| `autostart_linux.go` | A systemd user unit (`Type=oneshot`, `RemainAfterExit`). `KillMode=process` keeps the background server alive after the unit, which only launches it, is done. |
| `autostart_darwin.go` | A launch agent in `~/Library/LaunchAgents`. `AbandonProcessGroup` keeps the server alive for the same reason. |
| `autostart_windows.go` | A scheduled task at logon, with `schtasks`. |
| `autostart_other.go` | Other systems: it returns an error. |

## Limits

- It starts at login, not at boot: the keyring and the user services exist only in a session.
- If there is no keyring, `Enable` fails. There is no fallback to a plain file on purpose.
- macOS and Windows are written but have only been compiled, not run.
