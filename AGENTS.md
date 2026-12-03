# Working in usage-desk

Read [CONTRIBUTING.md](CONTRIBUTING.md) and the relevant package before editing. Keep changes focused on the requested behavior and avoid unrelated refactors.

## Code and data

- Use the Go version in `go.mod` and format Go files with `gofmt`.
- Keep provider parsing, quota policy, report construction and rendering in their existing packages.
- English is the default; maintain Spanish output through `internal/i18n`. Do not translate account names, paths or raw provider data.
- Preserve language-independent JSON keys and reason codes.
- Account for Linux, macOS and Windows when changing paths, subprocesses or shell instructions.
- Never read credential files to implement quota collection or bypass the existing provider-command safeguards.
- Never add real credentials, account identifiers or session transcripts to fixtures, logs or documentation.

## Verification and delivery

- Run meaningful tests for behavior changes, then `go test ./...` and `go vet ./...` before declaring code changes complete.
- Documentation-only changes need link, example and formatting checks; do not invent tests for prose.
- Do not run live provider queries as a routine test. Use the existing fixtures and helper processes.
- Use a branch and a PR for changes to `main`; review the final diff and wait for the platform CI checks before merging.
- Use Conventional Commits. Write PR titles and descriptions in English. Never add AI co-author attribution.
- Report exactly which checks ran and distinguish compilation from native execution on another OS.

See [docs/repository-settings.md](docs/repository-settings.md) for the repository rules, configuration and enforcement availability.
