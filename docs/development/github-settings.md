# GitHub settings

One-time UI checklist for configuring the GitHub repo. The
authoritative version lives at [`.github/SETTINGS.md`](../../.github/SETTINGS.md)
in the repo root — that's what operators should follow.

This doc is a pointer + quick rationale.

## Why there's a separate doc

Rulesets (branch + tag), required status checks, dependabot
alerts, secret-scan push-protection, and the release secrets are all
**operator decisions**. They differ by deployment and live in GitHub
rather than in this repo. Rulesets can be inspected and exported as
JSON (`gh api repos/<owner>/<repo>/rulesets/<id>`), but nothing here
applies them for you.

`.github/SETTINGS.md` walks through the clicks. `docs/` just
reminds you to do it.

## The high-level list

1. **Create the repo** (private at first; flip to public when
   ready). Don't let GitHub add a README / gitignore / license —
   they collide with the local ones.
2. **Rules → Rulesets → `master-protection`** (default branch):
   - Require a PR before merging; squash only.
   - Require status checks, branches up to date (see
     [ci.md](ci.md#required-status-checks) for the exact names).
   - Require linear history (matches our squash-merge policy).
   - No force-push, no delete.
3. **Rules → Rulesets → `release-tags`** (`refs/tags/v*`): no
   deletion, update or force-push of release tags. Creation is not
   restricted yet; add "Restrict creations" with an admin bypass
   before adding collaborators (release-please tags as the owner via
   its PAT, so it keeps working).
4. **Code security**:
   - Dependabot alerts ON.
   - Dependabot security updates ON.
   - Secret scanning ON.
   - Push protection ON.
5. **Actions → General**:
   - Workflow permissions: **read-only** default. Each workflow
     declares what it needs.
   - "Allow GitHub Actions to create and approve pull requests":
     **off** (release-please uses its own PAT; Dependabot doesn't
     go through Actions).
6. **Pull Requests**:
   - Squash-only (disable merge commits + rebase-merge).
   - "Pull request title and description" as default commit
     message.
   - Allow auto-merge (for dependabot-auto-merge.yml).
   - Auto-delete head branches.
7. **Release secrets** (both fine-grained PATs, both expire):
   - `RELEASE_PLEASE_TOKEN` — this repo only; Contents, Pull
     requests, Issues, Workflows: read/write.
   - `HOMEBREW_TAP_GITHUB_TOKEN` — `amiwrpremium/homebrew-tap`
     only; Contents: read/write.
   - Rotation:
     [../runbooks/release-token-expired.md](../runbooks/release-token-expired.md).
     The weekly `scheduled.yml` run warns three weeks ahead.

## Why each matters

- **Branch protection** keeps `master` shippable. Every commit
  there has passed CI.
- **Tag ruleset** keeps published release tags immutable. Tagging
  is what triggers a release, so restrict tag *creation* too once
  anyone besides the owner has write access.
- **Dependabot** + **security updates** keep dependencies
  patched. Auto-merge handles patch-only; humans review
  minor/major.
- **Secret scanning** + **push protection** catch accidental
  secret commits at push time (belt-and-braces alongside our
  local gitleaks hook).
- **Read-only default workflow permissions** limit what a
  compromised action could do with `GITHUB_TOKEN`; workflows that
  need more ask for it explicitly.
- **Squash-only merges** keep history linear; Conventional
  Commits map 1:1 with merges.

## First-run expectations

- **CodeQL will flag pre-existing issues.** Normal. Triage under
  Security → Code scanning; fix what matters, dismiss the rest
  with rationale.
- **Dependabot's first week is noisy.** It scans everything
  outdated and opens a batch of PRs. Merge the patch ones;
  triage the minor/major ones. Subsequent weeks are quiet.

## Signed commits

Optional. Not shipped as a requirement.

If you want signed commits on `master`:

- Configure GPG / SSH signing locally (`git config commit.gpgsign
  true` + key).
- In the `master-protection` ruleset, enable "Require signed
  commits."
- release-please creates its commits through the GitHub API as the
  PAT's owner, and the action has no signing input. To satisfy a
  signed-commit rule, switch release-please to a GitHub App token
  (App-created API commits are signed by GitHub).

## Read next

- [`.github/SETTINGS.md`](../../.github/SETTINGS.md) — the
  click-by-click checklist.
- [ci.md](ci.md) — the CI workflows those branch-protection
  toggles gate.
