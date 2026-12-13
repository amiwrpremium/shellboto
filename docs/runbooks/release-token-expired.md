# Runbook: release token expired or revoked

The release pipeline authenticates with two fine-grained personal
access tokens (PATs) stored as repository secrets. Fine-grained PATs
always expire, so this runbook comes up on a schedule, not only in
incidents.

| Secret | Used by | What breaks when it's dead |
|--------|---------|----------------------------|
| `RELEASE_PLEASE_TOKEN` | `release-please.yml` (every push to `master`) | The release PR stops updating and no tag is cut, so nothing releases. Master shows a red ✗ on every push. |
| `HOMEBREW_TAP_GITHUB_TOKEN` | `release.yml` (on a `v*` tag) | The Homebrew cask can't be pushed to `amiwrpremium/homebrew-tap`. |

## Symptoms

- **release-please job fails** on a push to `master`:
  - `::error title=RELEASE_PLEASE_TOKEN expired or revoked::…` or
    `… cannot write to amiwrpremium/shellboto` from the preflight
    step, or, without the preflight,
    `release-please failed: Bad credentials`.
  - `Bad credentials` is HTTP **401**: the token is expired, revoked
    or deleted. A token that's alive but lacks a permission fails
    with **403** / `Resource not accessible by personal access token`
    instead. Fix that by regenerating with the scopes below.
- **release job fails** at `preflight — HOMEBREW_TAP_GITHUB_TOKEN can
  write to the tap` (`expired or revoked`, `cannot write to
  amiwrpremium/homebrew-tap` or `cannot see amiwrpremium/homebrew-tap`).
  The release page exists, since release-please published it, but no
  asset is uploaded and the tap is untouched; fix the token and
  re-run.
- **`scheduled.yml` → `token-health`** fails (dead token, or one that
  can't write to its repository) or shows a `… expires soon` warning
  (under 21 days left). This is the early warning; act on it before
  the expiry date.
- GitHub also emails the token owner about a week before a PAT
  expires.

## Check a token

Expiry dates are visible only to the owner, at
<https://github.com/settings/personal-access-tokens>. To check a
token you hold locally without printing it:

```bash
read -rs TOKEN && GH_TOKEN="$TOKEN" gh api -i /rate_limit \
  | grep -i -e '^HTTP' -e '^github-authentication-token-expiration'
unset TOKEN
```

`HTTP/2.0 200` plus an expiration date means alive; `401` means dead.

Alive is not enough: fine-grained PATs can read every public
repository, so only a write shows the token can push. The script the
workflows use does both; the write it makes is the empty git blob,
which changes nothing visible (no commit, ref or event):

```bash
read -rs HOMEBREW_TAP_GITHUB_TOKEN && export HOMEBREW_TAP_GITHUB_TOKEN
bash scripts/check-token.sh HOMEBREW_TAP_GITHUB_TOKEN 21 amiwrpremium/homebrew-tap
unset HOMEBREW_TAP_GITHUB_TOKEN
```

The weekly `token-health` job and the release preflights run the same
script against the stored secrets.

## Rotate `RELEASE_PLEASE_TOKEN`

1. Create a fine-grained PAT at
   <https://github.com/settings/personal-access-tokens/new>:
   - **Resource owner:** `amiwrpremium`.
   - **Repository access:** Only select repositories →
     `amiwrpremium/shellboto`.
   - **Repository permissions** (all *Read and write*):
     - **Contents**: commit the CHANGELOG/manifest, create tags and
       releases.
     - **Pull requests**: open and update the release PR.
     - **Issues**: the `autorelease: pending` / `tagged` labels go
       through the issues API.
     - **Workflows**: release-please rewrites its release branch on top
       of the current `master`. When `master` has changed files under
       `.github/workflows/` since the branch was last written, GitHub
       treats that ref update as a workflow change and rejects it
       without this permission.
   - **Expiration:** pick a date and put a reminder in your calendar a
     week before it. The weekly `token-health` warning gives you
     about three weeks' notice either way.
2. Store it (paste at the prompt; don't put it on the command line,
   where it would land in shell history):

   ```bash
   gh secret set RELEASE_PLEASE_TOKEN -R amiwrpremium/shellboto
   ```

3. Re-run release-please:

   ```bash
   gh workflow run release-please.yml -R amiwrpremium/shellboto
   # or re-run the last failed run; re-runs read the current secret:
   gh run list -R amiwrpremium/shellboto --workflow release-please.yml --limit 1
   gh run rerun <run-id> -R amiwrpremium/shellboto
   ```

4. Confirm the run is green and the release PR
   (`chore(master): release X.Y.Z`) is updated with the commits since
   the last release.
5. Revoke the old token on the settings page if it isn't already dead.

## Rotate `HOMEBREW_TAP_GITHUB_TOKEN`

1. Create a fine-grained PAT:
   - **Repository access:** Only select repositories →
     `amiwrpremium/homebrew-tap`.
   - **Repository permissions:** **Contents**: Read and write. Nothing
     else.
   - **Expiration:** as above.
2. Store it:

   ```bash
   gh secret set HOMEBREW_TAP_GITHUB_TOKEN -R amiwrpremium/shellboto
   ```

3. Check it can write to the tap:
   `gh workflow run scheduled.yml -R amiwrpremium/shellboto`, then
   look at `token-health`.
4. If a release job failed at the preflight, re-run it:
   `gh run rerun <run-id> -R amiwrpremium/shellboto`.
5. Revoke the old token, unless you edited it in place (editing a
   fine-grained PAT's repositories or permissions keeps its value, so
   the secret doesn't change).

### If the cask push failed after the assets were uploaded

If the token passed the preflight but the cask push still failed (as
v0.1.4 did, before the preflight checked write access), goreleaser has
already uploaded every asset. Don't re-run the job: it stops on the
existing assets (HTTP 422) before it reaches the cask, and rebuilt
assets wouldn't match the published checksums. After rotating the
token, update the cask by hand: in `amiwrpremium/homebrew-tap`, edit
`Casks/shellboto.rb`, bump `version`, and set each `sha256` to that
archive's line in the release's `checksums.txt`:

```bash
gh release download vX.Y.Z -R amiwrpremium/shellboto -p checksums.txt -O - | grep '\.tar\.gz$'
```

Don't regenerate the cask with goreleaser: that rebuilds the archives
(the binary embeds its build time), so its `sha256` values never match
the published assets. To abandon the release and ship a fixed version
instead, see [bad-release.md](bad-release.md).

## Afterwards

- `gh workflow run scheduled.yml -R amiwrpremium/shellboto` and check
  that `token-health` is green.
- Note the new expiry dates somewhere you'll see them.

## Why PATs at all

Workflows can't use the built-in `GITHUB_TOKEN` here: GitHub doesn't
start other workflows from events created with it, so the release PR
would never get its required CI checks and the tag would never trigger
`release.yml`. A GitHub App installation token minted per run (via
`actions/create-github-app-token`) would avoid expiry entirely; it's
the natural next step if rotating PATs becomes a chore.

## Read next

- [../development/releasing.md](../development/releasing.md) — the
  release flow.
- [../development/ci.md](../development/ci.md) — `scheduled.yml` and
  the preflight checks.
- [`.github/SETTINGS.md`](../../.github/SETTINGS.md) — repository
  settings and secrets.
