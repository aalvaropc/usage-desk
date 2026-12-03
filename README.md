# usage-desk

One command to see how much of your Claude, Codex and Antigravity subscriptions is left, and which quota to use before it resets. Supports Linux, macOS and Windows. Output defaults to English; Spanish is available as a saved preference.

[Commands](#usage) · [Language](#language) · [Suggestions](#suggestions) · [Contributing](CONTRIBUTING.md)

## Install

Requires Go 1.26 and the CLIs you want to track (`claude`, `codex`, `agy`), already signed in and available on `PATH`.

From a checkout of this repository, install on any supported OS:

```sh
git clone https://github.com/aalvaropc/usage-desk.git
cd usage-desk
go install ./cmd/usage
```

The executable is installed in `GOBIN`, or the `bin` folder under `go env GOPATH` when `GOBIN` is unset. Add that directory to `PATH`. The command is `usage.exe` on Windows. Windows batch launchers for provider CLIs are supported, and instructions for switching Claude accounts use PowerShell.

For an existing Linux/macOS installation in `~/.local/bin`, build into that same location:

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
| `usage config language en` | Saves English as the default language |
| `usage config language es` | Saves Spanish as the default language |
| `usage config show` | Shows the saved language and configuration path |

Run `usage help` for every command and option. All reports accept `--json`.

```sh
usage --details       # Include model groups and the exact pace
usage --fresh         # Bypass the one-minute cache
usage models --days 7
usage doctor --retry  # Retry a blocked or paused source
```

## Language

English is the default, including for existing configuration files without a language setting. Save Spanish as the default for future runs:

```sh
usage config language es
```

Switch back to English or inspect the current setting:

```sh
usage config language en
usage config show
```

The saved preference applies to reports, suggestions, help, dates and application errors. JSON field names and reason codes stay the same in either language.

## Suggestions

`usage` includes up to three suggestions with their reasons:

- **Use soon:** at least 25% of the weekly limit remains and it resets within 48 hours.
- **Use more:** at least a quarter of the weekly cycle has elapsed, but usage is at most half the proportional budget. A newly reset week does not trigger this suggestion.
- **Spread usage:** another subscription has less than 25% left or its average pace is more than 10% above the proportional budget. The suggested alternative must have at least 25% left in every general limit, with no general limit above that pace threshold.

Suggestions use each subscription's own limit percentages and cycle dates; they do not equate token counts or quota sizes across providers. Pace is an average since the current cycle began, not a measurement of recent activity. JSON reports expose the same decisions in `suggestions` with stable English reason codes.

For example, a subscription with 90% of its weekly quota left and a reset in 18 hours gets a **Use soon** suggestion. A subscription that just reset does not get a **Use more** suggestion. If Claude is consuming its five-hour limit too quickly while Codex has room, **Spread usage** recommends moving work to Codex.

Stale or unavailable sources are excluded from suggestions. Both short and weekly limits are considered when choosing an alternative; the **Use now** ranking gives priority to subscriptions that meet the same availability checks.

## Storage locations

| OS | Configuration | Readings | Cache |
| --- | --- | --- | --- |
| Linux | `~/.config/usage/config.json` | `~/.local/share/usage/readings.jsonl` | `~/.cache/usage/` |
| macOS | `~/Library/Application Support/usage/config.json` | `~/Library/Application Support/usage/readings.jsonl` | `~/Library/Caches/usage/` |
| Windows | `%APPDATA%\usage\config.json` | `%LOCALAPPDATA%\usage\readings.jsonl` | `%LOCALAPPDATA%\usage\` |

Absolute `XDG_CONFIG_HOME`, `XDG_DATA_HOME` and `XDG_CACHE_HOME` values override these locations. On Windows, missing AppData variables fall back to the corresponding folders under the user's home. Existing files in the old Linux-style locations remain usable on macOS and Windows until native files are created; explicit overrides take precedence. `usage config show` and `usage doctor` show the resolved paths.

Provider data follows the CLI conventions: Claude uses the home directory and respects `CLAUDE_CONFIG_DIR` (an explicit account directory takes precedence); Codex uses `CODEX_HOME`, falling back to `~/.codex`; Antigravity CLI history defaults to `~/.gemini/antigravity-cli` and can be overridden with an absolute `USAGE_ANTIGRAVITY_HOME`. On Windows, `~` means the user's profile directory. Native Windows and WSL have separate homes and therefore separate CLI sessions.

## Development

```sh
go test ./...
go vet ./...
```

CI runs tests and builds on Linux, macOS and Windows. POSIX shell provider fixtures run on Linux/macOS; native subprocess and Windows batch-launcher tests cover Windows execution.

See [CONTRIBUTING.md](CONTRIBUTING.md) for development conventions, PR expectations and reporting guidelines. [AGENTS.md](AGENTS.md) contains instructions for coding agents. The [repository settings guide](docs/repository-settings.md) records merge settings, the intended rules for `main` and how to verify enforcement.

## Notes

- Limits come from the official CLIs. Credential files are never read and free Codex resets are never spent.
- History covers this machine only, and tokens do not map directly to limit percentages.
- `codex app-server` is experimental and Antigravity's local format is undocumented, so either may break.
- If a CLI stopped treating `/usage` as a command, the first query could reach a model. It is detected and not repeated until that CLI is updated or you run `usage doctor --retry`.
