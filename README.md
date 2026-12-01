# usage-desk

One command to see how much of your Claude, Codex and Antigravity subscriptions is left. The output is in Spanish.

## Install

Requires Go 1.26 and the CLIs you want to track (`claude`, `codex`, `agy`), already signed in.

```sh
go build -trimpath -o ~/.local/bin/usage ./cmd/usage
```

## Usage

| Command | Shows |
| --- | --- |
| `usage` | What is left, when it renews and which one to use |
| `usage models` | Models used, by account |
| `usage projects` | Projects that use the most |
| `usage trend` | Weekly limits over time |
| `usage doctor` | Status of each source |
| `usage account add NAME` | Adds another Claude account |

Run `usage help` for every command and option. All reports accept `--json`.

## Notes

- Limits come from the official CLIs. Credential files are never read and free Codex resets are never spent.
- History covers this machine only, and tokens do not map directly to limit percentages.
- `codex app-server` is experimental and Antigravity's local format is undocumented, so either may break.
- If a CLI stopped treating `/usage` as a command, the first query could reach a model. It is detected and not repeated until that CLI is updated or you run `usage doctor --retry`.
