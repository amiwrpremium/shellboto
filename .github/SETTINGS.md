# GitHub repo settings — one-time setup

Repository settings, rulesets and secrets. These live in GitHub, not
in files in this repo; apply them once. Sequence: create repo → do
**Before first push** → push code → do **After first push**.

To see what's actually configured right now:

```bash
gh api repos/amiwrpremium/shellboto/rulesets                       # list
gh api repos/amiwrpremium/shellboto/rulesets/<id>                  # one ruleset, as JSON
gh api repos/amiwrpremium/shellboto/actions/permissions/workflow   # default token permissions
gh secret list -R amiwrpremium/shellboto
```

## Before first push

### Repository creation

Creating `amiwrpremium/shellboto` on GitHub:

- [ ] **Visibility**: Private (flip to Public when you're ready).
- [ ] **Do NOT** tick any of "Add README", ".gitignore", or "Add
      license". You have those locally; the pre-created files collide
      with your push.

### Default branch — General → Default branch

- [ ] Change default branch to **`master`** (GitHub creates `main` by
      default). Easiest to do at first push time: `git push -u origin
      master` and confirm the prompt.

### Pull request behaviour — General → Pull Requests

- [ ] **Allow squash merging** (only). Uncheck merge commits and
      rebase merges to enforce linear history aligned with
      Conventional Commits.
- [ ] Default commit message: "Pull request title and description".
- [ ] **Allow auto-merge** (required for
      `dependabot-auto-merge.yml` to work).
- [ ] **Automatically delete head branches** after merge.

### Workflow permissions — Actions → General

- [ ] Workflow permissions: **"Read repository contents and packages
      permissions"** (read-only default). Every workflow declares the
      `permissions:` it needs, so nothing relies on a write default.
      release-please authenticates with its own PAT, not
      `GITHUB_TOKEN`.
- [ ] **Allow GitHub Actions to create and approve pull requests**:
      **off**. release-please opens its PR with its PAT, and
      Dependabot opens PRs itself, not through Actions.

### Code security — Code security and analysis

- [ ] Dependabot alerts: **on**.
- [ ] Dependabot security updates: **on**.
- [ ] Secret scanning: **on**.
- [ ] Secret scanning **push protection**: **on**. Defence in depth
      with the local gitleaks pre-commit hook.

## Push code

```bash
cd /root/shellboto
git init
git branch -m master           # if current branch is 'main'
git add -A
git commit -m "chore: initial import"
git remote add origin https://github.com/amiwrpremium/shellboto.git
git push -u origin master
```

Wait for CI + CodeQL to run at least once so the status check names
appear. Then continue below.

## After first push

### Branch ruleset `master-protection` — Rules → Rulesets

The repo uses a **ruleset**, not classic branch protection
(`gh api …/branches/master/protection` returns 404). Target: the
default branch.

- [ ] Restrict deletions; block force pushes; require linear history.
- [ ] Require a pull request before merging; allowed merge method:
      **squash** only. Required approvals: 0 while solo (raise to 1
      with collaborators); dismiss stale approvals on push.
- [ ] Require status checks to pass, with **"Require branches to be up
      to date before merging"** on. The check names must match the
      job `name:` fields exactly (the check-run name, not the job id;
      no `ci/` prefix). Each appears in the picker once it has run:
  - [ ] `lint (gofmt + goimports + golangci-lint)`
  - [ ] `test (go 1.26)`
  - [ ] `test (go stable)`
  - [ ] `vet`
  - [ ] `govulncheck`
  - [ ] `shellcheck`
  - [ ] `gitleaks (full repo)`
  - [ ] `commit-lint (Conventional Commits)` (appears once a PR has
        run)
  - [ ] `goreleaser check`
  - [ ] `analyze (go)` (codeql.yml)
  - [ ] *(Optional)* `pr-title (Conventional Commits)` and
        `config-lint (actionlint + yamllint + deploy tests)`. They run
        on every PR but aren't required yet.
- [ ] *(Optional)* Require signed commits — turn on if your local
      GPG/SSH signing key is already configured in GitHub, otherwise
      skip. The other protections are plenty without this.

Renaming a CI job changes its check name: update this ruleset in the
same change, or every PR waits forever for the old name.

### Tag ruleset `release-tags` — Rules → Rulesets

Target: tags matching `refs/tags/v*`. Current rules: **restrict
deletions, restrict updates, block force pushes**, with no bypass list.
So once a `v*` tag exists, nobody can move or delete it.

**Creation is not restricted**: anyone with write access can push a
`v*` tag, and that triggers `release.yml`. That's acceptable while the
owner is the only collaborator. Before adding collaborators:

- [ ] Add **Restrict creations** to `release-tags`, with a bypass for
      the **Repository admin** role. release-please creates tags
      through the API with `RELEASE_PLEASE_TOKEN`, which acts as the
      owner (an admin), so it keeps working.

## Secrets (when needed) — Secrets and variables → Actions

Both secrets are fine-grained PATs, and **both expire**. The weekly
`scheduled.yml` run (`token-health`) warns three weeks before expiry
and fails on a dead token. Rotation steps:
[docs/runbooks/release-token-expired.md](../docs/runbooks/release-token-expired.md).

- [ ] `RELEASE_PLEASE_TOKEN` **(required)**:
  - Why a PAT: GitHub doesn't start other workflows from events
    created with `GITHUB_TOKEN`, so with it the release PR's required
    CI would never run and the tag would never fire `release.yml`.
    Without the secret (or with a dead one) the release-please job
    fails its preflight; it does not fall back to `GITHUB_TOKEN`.
  - Generate a fine-grained PAT at
    <https://github.com/settings/personal-access-tokens/new>:
    - Resource owner: your account.
    - Repository access: **Only select repositories** → this repo only.
    - Repository permissions, all **Read and write**:
      - **Contents** (CHANGELOG/manifest commits, tags, releases)
      - **Pull requests** (the release PR)
      - **Issues** (release-please's `autorelease:` labels)
      - **Workflows**: release-please rewrites its release branch on
        top of `master`; when `master` changed files under
        `.github/workflows/`, GitHub rejects that ref update without
        it.
    - Expiration: an explicit date (fine-grained PATs can't be
      non-expiring); set a calendar reminder.
  - `gh secret set RELEASE_PLEASE_TOKEN -R amiwrpremium/shellboto`
    and paste at the prompt.

- [ ] `HOMEBREW_TAP_GITHUB_TOKEN` **(required for releases)**:
  - Use your existing `amiwrpremium/homebrew-tap` repo (a single
    tap can host every cask/formula across all your projects). If you
    don't have one yet, create an empty public repo with that
    name; goreleaser populates it on first release.
  - Generate a fine-grained PAT scoped to **only that one repo**,
    **Contents: Read and write**.
  - `gh secret set HOMEBREW_TAP_GITHUB_TOKEN -R amiwrpremium/shellboto`.
  - release-please has already published the GitHub Release when
    `release.yml` runs, and goreleaser pushes the cask after
    uploading the assets: a missing, expired or read-only token fails
    that push rather than skipping it. `release.yml` therefore checks
    that the token is alive and can write to the tap, and stops
    before uploading any asset when it can't.

## Notes

- **CodeQL first run may surface pre-existing issues.** Normal — the
  first scan against an existing codebase is expected to flag things
  that have been there for a while. Review under Security → Code
  scanning and either fix or dismiss.
- **Dependabot's first week is noisy.** It opens an initial batch of
  PRs against every outdated dep. After that, weekly cadence evens
  out.
- **Signed-commit requirement**: only turn on after confirming your
  local signing flow works against this repo — otherwise you'll
  block yourself.
- **Rotate both PATs before they expire** — see the runbook above. An
  expired `RELEASE_PLEASE_TOKEN` turns every push to `master` red and
  stops releases; an expired `HOMEBREW_TAP_GITHUB_TOKEN` stops the
  release job at its preflight.
- **Inactive repos.** After 60 days without activity GitHub disables
  scheduled workflows (only `scheduled.yml` has a cron, so required
  checks are unaffected) and pauses Dependabot version updates. Re-enable
  with `gh workflow enable scheduled.yml` and by pushing to `master`.
