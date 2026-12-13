# CI — GitHub Actions

Six workflows under `.github/workflows/`.

| Workflow | Fires on | Runs |
|----------|----------|------|
| `ci.yml` | push to `master`, every PR, called by `scheduled.yml`, manual | lint, test, vet, govulncheck, shellcheck, gitleaks, goreleaser check, config-lint; commit-lint and pr-title on PRs |
| `codeql.yml` | push/PR on `master`, called by `scheduled.yml`, manual | CodeQL Go analysis with the `security-and-quality` query set |
| `scheduled.yml` | weekly cron (Mon 05:17 UTC), manual | calls `ci.yml` + `codeql.yml` against master, and checks the release credentials (`token-health`) |
| `release-please.yml` | push to `master`, manual | Opens / updates the release PR bumping the next version + CHANGELOG |
| `release.yml` | push of a `v*` tag, manual (tag refs only) | goreleaser release (archives, .deb/.rpm, SBOMs, Homebrew cask) |
| `dependabot-auto-merge.yml` | PRs opened by Dependabot | Auto-queues a squash merge for semver-patch version updates |

## Conventions every workflow follows

- **Least privilege.** Each workflow declares `permissions:`; the
  default is `contents: read` and jobs that need more say so at job
  level. Nothing relies on the repository's default token
  permissions.
- **Pinned actions.** Every `uses:` is pinned to a full commit SHA
  with a `# vX.Y.Z` comment. Dependabot reads the comment and opens
  bump PRs that update both.
- **Pinned tools.** Tools CI installs itself are pinned via the `env:`
  block at the top of `ci.yml` (goimports, govulncheck, actionlint,
  yamllint), plus `version:` inputs for golangci-lint, goreleaser and
  shellcheck. The same versions are pinned in the `Makefile` and
  `scripts/install-dev-tools.sh`; bump them together. The Go
  vulnerability database is the one thing that deliberately floats.
- **`persist-credentials: false`** on every checkout; no job pushes.
- **`timeout-minutes`** on every job.
- **Concurrency.** Stale PR runs are cancelled; master, scheduled and
  release runs are never cancelled mid-way.
- **No cron in a workflow that backs a required check.** GitHub
  disables scheduled workflows after 60 days without repo activity —
  the *whole* workflow, including its push/PR triggers. In December
  2026 that switched off `codeql.yml` and with it the required
  `analyze (go)` check, blocking every PR. The only cron now lives in
  `scheduled.yml`, which calls the others via `workflow_call`.

## `ci.yml`

### Jobs

| Job (check name) | Run |
|-----|-----|
| `lint (gofmt + goimports + golangci-lint)` | gofmt diff, goimports diff, golangci-lint v2.16.0 (goinstall) |
| `test (go 1.26)` | `go test -race ./...` with Go 1.26 (`GOTOOLCHAIN=local`, so the go.mod `toolchain` pin doesn't silently upgrade it), then again with `CGO_ENABLED=0` |
| `test (go stable)` | the same on latest stable Go, plus the root-only privilege-drop regression test run as root (`-exec 'sudo -n'`, must report `--- PASS`) |
| `vet` | `go vet ./...`, `go mod tidy -diff`, darwin amd64/arm64 cross-build |
| `govulncheck` | `govulncheck ./...` |
| `shellcheck` | `ludeeus/action-shellcheck` 2.0.0 with ShellCheck v0.12.0 — `deploy/`, `packaging/`, `scripts/`, init scripts |
| `gitleaks (full repo)` | full-history scan with `.gitleaks.toml` |
| `commit-lint (Conventional Commits)` (PR only) | every PR commit through `scripts/commit-msg-check.sh` |
| `pr-title (Conventional Commits)` (PR only, skipped for Dependabot) | the PR title through the same script — squash merges put the title on master. Dependabot's generated titles (`bump X from A to B in the Y group`) routinely exceed the 72-char limit, so its PRs skip this; their commits still go through `commit-lint` |
| `config-lint (actionlint + yamllint + deploy tests)` | actionlint (which also shellchecks every `run:` block), `yamllint -s .`, `deploy/lib_test.sh` |
| `goreleaser check` | `goreleaser check` (goreleaser pinned, same version as `release.yml`), then `goreleaser build --snapshot --single-target` and `scripts/smoke-db.sh` against the result, then a full `goreleaser release --snapshot` (syft installed as in `release.yml`) and checks on its output: four SBOMs at the pinned CycloneDX 1.6, the `.deb` installing `/usr/local/bin/shellboto`, a rendered cask. The release config otherwise first runs on a tag, after the release is already published |

### Required status checks

The `master-protection` ruleset requires these check names exactly as
they appear in the job `name:` fields (GitHub shows no `ci/` prefix):

- `lint (gofmt + goimports + golangci-lint)`
- `test (go 1.26)`
- `test (go stable)`
- `vet`
- `govulncheck`
- `shellcheck`
- `gitleaks (full repo)`
- `commit-lint (Conventional Commits)`
- `goreleaser check`
- `analyze (go)` (from `codeql.yml`)

`pr-title` and `config-lint` run on every PR but are not required
yet. Renaming a job changes its check name: update the ruleset in
the same change or every PR will wait forever for the old name.

### Why the `CGO_ENABLED=0` steps exist

Releases build with `CGO_ENABLED=0`, but the runners have a C
toolchain, so a plain `go test` runs with cgo. v0.1.0–v0.1.3 used
`mattn/go-sqlite3`, which compiles to a stub without cgo: tests were
green while every released binary failed at `db.Open`. The second
test pass and the release-binary smoke test both fail on that class
of bug.

### Why the root-only test step exists

User-role uploads are written by a helper running with the shell
user's credentials (#33). Its regression test needs a real
root → `nobody` switch, so it skips as the unprivileged runner user.
The extra step compiles as the runner, executes the test binary as
root, and fails unless the test reports `--- PASS`, so a skip can't
quietly disable it.

## `scheduled.yml`

Weekly, and on demand (`gh workflow run scheduled.yml`):

- **`ci` / `codeql`** — the full `ci.yml` and `codeql.yml` against
  master. Catches drift while nobody pushes: a new CVE in the Go
  vulnerability DB, a tool deprecation, an expired credential.
- **`token-health`** — `scripts/check-token.sh` against
  `RELEASE_PLEASE_TOKEN` (write access to this repo) and
  `HOMEBREW_TAP_GITHUB_TOKEN` (write access to
  `amiwrpremium/homebrew-tap`). Fails on a rejected (expired /
  revoked) token or one that can't write to its repository, and warns
  when the `github-authentication-token-expiration` header is under 21
  days away. See
  [../runbooks/release-token-expired.md](../runbooks/release-token-expired.md).

GitHub still disables *this* workflow after 60 days without repo
activity; nothing required depends on it. Re-enable with
`gh workflow enable scheduled.yml`.

## `release.yml`

Fires on `push` of a `v*` tag, or manually on a tag ref
(`gh workflow run release.yml --ref v0.X.Y`); a dispatch on a branch
does nothing.

Single job, `goreleaser`:

1. `go test ./...`, then again with `CGO_ENABLED=0`.
2. Preflight: `scripts/check-token.sh HOMEBREW_TAP_GITHUB_TOKEN 7
   amiwrpremium/homebrew-tap` — the token is alive *and* can write
   to the tap. release-please has already published the GitHub
   Release (without assets) when this job starts; goreleaser uploads
   the assets and pushes the cask last, and a bad tap token fails the
   job there rather than skipping the cask. After that a re-run trips
   over the uploaded assets, so the credential is checked before any
   asset is uploaded; fix it and re-run.
3. Install syft (for the `sboms:` block).
4. `goreleaser release --clean` (goreleaser v2.20.6, pinned).

The goreleaser version is pinned (not `latest`) in both `release.yml`
and the `goreleaser check` job in `ci.yml`; bump both together. A
floating `latest` let goreleaser v2.16's `brews` hard-deprecation turn
`goreleaser check` red on every PR without any repo change.

Permissions: `contents: write` only. Concurrency: one run per tag,
never cancelled.

## `codeql.yml`

Triggers: push to `master`, PRs to `master`, `workflow_call` (from
`scheduled.yml`) and `workflow_dispatch`.

Uses the standard `github/codeql-action` setup. `queries:
security-and-quality` — superset of `security-extended`, includes
some stylistic rules. Pre-existing findings on first scan are
expected; triage under Security → Code scanning.

`go-version-file: go.mod` so CodeQL tracks the toolchain bump
automatically.

## `release-please.yml`

Fires on every push to master, and manually
(`gh workflow run release-please.yml`), e.g. after rotating its
token.

1. Preflight: `scripts/check-token.sh RELEASE_PLEASE_TOKEN 21
   "$GITHUB_REPOSITORY"` — an expired or revoked PAT, or one without
   Contents: write here, fails with a pointer to the runbook instead
   of release-please's bare "Bad credentials" / "Resource not
   accessible".
2. `googleapis/release-please-action` v5 with
   `token: ${{ secrets.RELEASE_PLEASE_TOKEN }}`.

Effect:

- Scans commits since the last release.
- If any trigger a version bump (`feat`, `fix`, etc.), opens or
  updates a release PR titled `chore(master): release X.Y.Z`.
- The PR bumps `.release-please-manifest.json` and rewrites
  `CHANGELOG.md`.
- Merging the PR tags `vX.Y.Z` → `release.yml` fires.

The PAT (not `GITHUB_TOKEN`) is what makes the release PR's CI and
the tag-triggered `release.yml` run at all: GitHub doesn't start
workflows from events created with `GITHUB_TOKEN`. See
[releasing.md](releasing.md).

## `dependabot-auto-merge.yml`

Fires on PRs; the job only runs when the PR's author
(`github.event.pull_request.user.login`) is `dependabot[bot]`.

Uses `dependabot/fetch-metadata` v3 to classify the update; then:

```yaml
if: >-
  steps.meta.outputs.update-type == 'version-update:semver-patch' &&
  !endsWith(steps.meta.outputs.dependency-group, '-security')
run: gh pr merge --auto --squash "$PR"
```

Rules:

- Only `semver-patch` version updates auto-queue.
- Security updates are grouped as `go-security` / `actions-security`
  (see below) and never auto-merge — they stay open for human review.
- `--auto` means GitHub waits for the required status checks before
  merging.

Minor + major bumps stay open for human review regardless.

## `.github/dependabot.yml`

- Weekly (Monday 05:00 UTC) for `gomod` and `github-actions`.
- Commit messages `chore(deps): …` (`prefix: chore` + `include: scope`).
- Groups per ecosystem: `*-minor-patch` for version updates (minor +
  patch in one PR), `*-security` for security updates. Major version
  bumps open individually.
- `cooldown: default-days: 7` — a release must be a week old before
  Dependabot proposes it. Never delays security updates.
- Labels: `dependencies` plus `go` / `github-actions`.

## Secrets in use

- `GITHUB_TOKEN` — provided automatically.
- `RELEASE_PLEASE_TOKEN` — fine-grained PAT used by
  `release-please.yml`.
- `HOMEBREW_TAP_GITHUB_TOKEN` — fine-grained PAT scoped to
  `amiwrpremium/homebrew-tap`, used by `release.yml` for the cask
  push. Required for releases.

Both PATs expire. `scheduled.yml` warns three weeks ahead; rotation
steps are in
[../runbooks/release-token-expired.md](../runbooks/release-token-expired.md).

## What CI doesn't do

- **Deploy anywhere.** Deployment is an operator step after
  release artifacts are published.
- **Run the shellboto service.** CI is build + test + lint.
  Acceptance testing against a live bot is out of scope.

## Read next

- [releasing.md](releasing.md) — how releases flow.
- [github-settings.md](github-settings.md) — rulesets + required
  checks.
