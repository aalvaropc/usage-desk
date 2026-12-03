# Repository settings

Repository: https://github.com/aalvaropc/usage-desk

## About and discovery

- Description: `Cross-platform CLI for Claude, Codex and Antigravity quotas, reset times and usage suggestions. English and Spanish output.`
- Topics: `golang`, `cli`, `terminal`, `claude`, `codex`, `antigravity`, `quota`, `usage-tracker`, `cross-platform`.
- Visibility and licensing are owner decisions, separate from these workflow settings.

## Merge settings

- Squash merge is enabled; merge commits and rebase merges are disabled.
- The PR title becomes the squash commit title. The PR body supplies its default description.
- Completed PR branches are deleted automatically.
- The update-branch button is available for branches behind their base.

Use a Conventional Commit PR title, review the diff and resolve discussions before merging. Follow the verification guidance in [CONTRIBUTING.md](../CONTRIBUTING.md).

## Intended rules for main

The versioned payload in [.github/rulesets/main.json](../.github/rulesets/main.json) describes the desired rules:

- Changes enter the default branch through PRs and keep a linear history.
- Force pushes and branch deletion are blocked.
- All review threads must be resolved.
- The three checks `test (ubuntu-latest)`, `test (macos-latest)` and `test (windows-latest)` must pass against an up-to-date base. Checks are bound to the GitHub Actions app.
- No second-person approval is required, allowing a single maintainer to use the workflow.

### Enforcement availability

GitHub's [ruleset availability documentation](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets) describes the supported visibility and plan combinations. When the current repository configuration does not support rulesets, the workflow above remains a documented policy rather than an enforced restriction.

When rulesets are available, an administrator can inspect the existing rules and import the payload from the repository root:

```sh
gh api repos/aalvaropc/usage-desk/rulesets
gh api --method POST repos/aalvaropc/usage-desk/rulesets --input .github/rulesets/main.json
```

The JSON file is not applied automatically by GitHub or CI. Its presence does not mean protection is active: inspect the [repository rules page](https://github.com/aalvaropc/usage-desk/settings/rules) or the API to verify enforcement. Review existing rules first; update a matching ruleset instead of creating a duplicate. After activation, verify that the rules target `main` and that the three checks match the workflow job names. Do not change repository visibility just to enable protections.
