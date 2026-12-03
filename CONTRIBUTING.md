# Contributing to usage-desk

## Development setup

Use the Go version declared in [go.mod](go.mod). Provider CLIs are needed for manual checks against your own subscriptions, but the test suite uses fixtures and native helper processes instead of signed-in accounts.

```sh
go test ./...
go vet ./...
go build ./cmd/usage
```

Format Go changes with `gofmt`. CI checks formatting, tests, vet and compilation on Linux, macOS and Windows. Some provider integration fixtures require a POSIX shell; Windows has separate native executable and batch-launcher tests.

## Making a change

1. Start a focused branch from the current `main`, using `feature/`, `fix/`, `docs/`, `chore/`, `refactor/` or `test/`.
2. Keep a PR focused on one problem. Describe the resulting behavior and why it matters.
3. Add meaningful regression coverage for behavior changes. Documentation and formatting changes do not need tests that merely repeat their content.
4. Update the README when commands, configuration, paths or user-visible behavior change.
5. Open a PR against `main`. Resolve review discussions and wait for all three platform checks before merging.

The default workflow supports a single maintainer: a second person's approval is not mandatory. Maintainers still review the diff and verification results before merging. GitHub enforcement is subject to the availability described in [repository settings](docs/repository-settings.md).

## Project conventions

- Keep CLI parsing in `internal/cli`, provider-specific parsing in `internal/provider`, quota decisions in `internal/quota`, and presentation in `internal/render`.
- English is the default output language. Add or update both English and Spanish messages through `internal/i18n`; translate templates before inserting account names, paths or provider output.
- Keep JSON keys and reason codes stable across languages. Document intentional schema changes.
- Use `filepath` and OS-aware helpers for native paths. Include Windows behavior when changing process execution or account-launch instructions.
- Treat quota percentages and token history as different measurements. Do not infer provider quota consumption from token totals.
- Use synthetic or redacted fixtures. Never commit credentials, access tokens, account UUIDs, emails or raw session transcripts from real accounts.
- Preserve the safeguards that prevent unrecognized `/usage` commands from being retried as model prompts. A manual provider check can reach a model if its CLI changes; use it deliberately.
- Prefer the standard library and existing dependencies. Explain any new dependency and include the resulting module checksums.

## Commits and pull requests

Use Conventional Commits, for example:

```text
feat(quota): explain unused weekly quota
fix(windows): preserve empty launcher arguments
docs: clarify installation paths
```

Write PR titles and descriptions in English. Use the PR template to describe the change, its motivation and how it was checked. Do not add AI co-author attribution to commits or PR descriptions.

PRs are squash-merged. The PR title becomes the commit title, so keep it concise and meaningful. Completed branches are deleted automatically on GitHub.

## Reporting a problem

Use the bug-report or feature-request form. For bugs, include the OS, installation method, revision when known, reproduction steps and expected behavior. For features, describe the problem, desired behavior and current workaround. Diagnostic output is optional: redact usernames, home directories, account identifiers and conversation details before sharing it. Never paste credential files or tokens, even into a private issue.

Licensing changes require an explicit decision from the repository owner; this repository currently does not declare a project license.
