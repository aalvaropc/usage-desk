# usage-desk

`usage` shows how much of your Claude, Codex and Antigravity subscriptions is left and which one to use before it resets. It runs on Linux, macOS and Windows.

## Install

Requires Go 1.26 and the CLIs you want to track (`claude`, `codex`, `agy`), signed in and on `PATH`.

```sh
git clone https://github.com/aalvaropc/usage-desk.git
cd usage-desk
go install ./cmd/usage
```

`go install` puts `usage` (`usage.exe` on Windows) in `GOBIN`, or in `$(go env GOPATH)/bin` when `GOBIN` is unset; that directory must be on `PATH`. To install it elsewhere, build it there instead:

```sh
go build -trimpath -o ~/.local/bin/usage ./cmd/usage
```

To update, run `git pull` and the same install command again.

## Usage

| Command | Shows |
| --- | --- |
| `usage` | What is left, when it resets and which subscription to use |
| `usage models` | Models used, by account |
| `usage projects` | Projects that use the most |
| `usage trend` | Weekly limits over time |
| `usage doctor` | Status of each source and where files are stored |
| `usage account add NAME` | Adds another Claude account |
| `usage config language es` | Switches the output to Spanish; `en` switches back |

`usage help` lists every command and option. Every report accepts `--json`, whose keys are the same in both languages.

## Refreshing data

`usage` prints the last reading right away. When that reading is more than a minute old, the header shows its age (`data from 3 min ago`), a `REFRESHING` line appears and a new reading runs in the background.

```sh
usage           # run it again after a few seconds to see the new reading
usage --fresh   # wait for a new reading instead
```

- After you update `usage`, the first run can still show a reading taken by the previous version.
- With no previous reading, `usage` waits for the provider CLIs.
- A source that failed is retried after 30 seconds; `usage --fresh` retries it right away.
- `usage doctor --retry` retries a source that was paused after a timeout or blocked (see [Notes](#notes)).
- Sources that are still refreshing are left out of the recommendations.

In JSON, `refreshing`, `stale` and `fetched_at` tell a cached reading from a new one.

## Reading the output

| Label | Meaning |
| --- | --- |
| `USE NOW` | The subscription to use first |
| `IN RESERVE` | Other subscriptions with quota left |
| `AVOID` | One of its limits has less than 10% left |
| `NOTE` | A model-specific limit has less than 25% left |
| `USE SOON` | At least 25% of the weekly limit is left and it resets within 48 hours |
| `USE MORE` | At least a quarter of the week has passed and usage is at most half the proportional budget |
| `SPREAD USAGE` | Move work from an active subscription with less than 25% left (unless a short window is on pace), or more than 10% ahead of pace, to one with room |

`AT THIS PACE` says whether the quota lasts until the reset at the average pace since the cycle began.

## Configuration

`usage doctor` shows where configuration, history and cache are stored. These variables override the defaults when set to an absolute path:

| Variable | Overrides |
| --- | --- |
| `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME` | Where `usage` keeps its configuration, history and cache |
| `CLAUDE_CONFIG_DIR` | Claude's directory; an account's own directory takes precedence |
| `CODEX_HOME` | Codex's directory (default `~/.codex`) |
| `USAGE_ANTIGRAVITY_HOME` | Antigravity CLI history (default `~/.gemini/antigravity-cli`) |

## Notes

- Limits come from the official CLIs. Credential files are never read and free Codex resets are never spent.
- `usage models`, `usage projects` and `usage trend` cover this machine only, and token counts do not map to limit percentages.
- `codex app-server` is experimental and Antigravity's local format is undocumented, so either may break.
- If a CLI stops treating `/usage` as a command, the query can reach a model. `usage` detects it and blocks that CLI until it is updated or you run `usage doctor --retry`.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Coding agents also follow [AGENTS.md](AGENTS.md).
