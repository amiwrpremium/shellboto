# Releasing

Releases are driven by release-please. You don't tag by hand; you
merge a PR.

## The flow

1. **Land Conventional Commits on `master`.** Normal dev work.
2. **release-please notices** (fires on every push to master via
   `release-please.yml`):
   - Scans commits since the last release.
   - Computes the next version per the semver rules below.
   - Opens / updates a release PR titled
     `chore(master): release X.Y.Z`. Body is the auto-generated
     CHANGELOG diff.
3. **Review the release PR** like any other PR. Edit
   `CHANGELOG.md` in the PR if the auto-generated notes need
   tweaking.
4. **Merge the release PR.** release-please auto-creates the tag
   `vX.Y.Z` on the merge commit.
5. **`release.yml` fires on the tag.** goreleaser builds +
   publishes:
   - Cross-platform binaries (`linux/{amd64,arm64}`,
     `darwin/{amd64,arm64}`).
   - Archives (tar.gz).
   - `.deb` + `.rpm` via nfpm.
   - Homebrew cask, pushed to `amiwrpremium/homebrew-tap`
     (`HOMEBREW_TAP_GITHUB_TOKEN`; checked, including write access
     to the tap, before any asset is uploaded).
   - `checksums.txt`.
   - CycloneDX SBOMs per archive.
   - Assets uploaded to the GitHub Release. release-please creates
     that release (and its notes, the new CHANGELOG section) when it
     tags; goreleaser keeps those notes and adds the files.

Total time from PR merge to published artifacts: ~5–10 minutes.

## Version bump rules

Pre-1.0 (`bump-minor-pre-major: true`, `bump-patch-for-minor-pre-major:
true`):

- `feat:` → patch bump (0.1.0 → 0.1.1).
- `fix:` → patch bump.
- `feat!:` or `BREAKING CHANGE:` → minor bump (0.1.0 → 0.2.0).

Post-1.0 (after the first `1.0.0` ships):

- `fix:` → patch (1.0.0 → 1.0.1).
- `feat:` → minor (1.0.0 → 1.1.0).
- `feat!:` or `BREAKING CHANGE:` → major (1.0.0 → 2.0.0).

`chore:` / `style:` / `docs:` don't bump.

Config in `release-please-config.json`:

```json
{
  "release-type": "go",
  "bump-minor-pre-major": true,
  "bump-patch-for-minor-pre-major": true,
  ...
  "changelog-sections": [
    { "type": "feat",     "section": "Features" },
    { "type": "fix",      "section": "Bug fixes" },
    { "type": "perf",     "section": "Performance" },
    { "type": "refactor", "section": "Refactors" },
    { "type": "docs",     "section": "Documentation" },
    { "type": "test",     "section": "Tests" },
    { "type": "build",    "section": "Build" },
    { "type": "ci",       "section": "CI" },
    { "type": "chore",    "section": "Chores", "hidden": true },
    { "type": "style",    "section": "Style",  "hidden": true }
  ]
}
```

## Release-As override

Forcing a specific version on the next release:

Add a commit with this trailer:

```
chore: pin next release at 0.1.0

Release-As: 0.1.0
```

release-please picks up the trailer and proposes `0.1.0` on the
next release PR. Useful for:

- First release (release-please defaults to `1.0.0` otherwise).
- Skipping a version.
- Branding: "we want this to be `0.5.0` for compat reasons."

## Emergency manual release

If release-please is wedged and you need to ship now, and you're
a repo admin:

```bash
make release-check          # lint + test + vet + vuln + smoke + goreleaser check
git tag -a v0.2.0 -m "v0.2.0"
git push origin v0.2.0
```

`release.yml` reacts to the tag the same way either path created
it.

The `release-tags` ruleset (`.github/SETTINGS.md`) makes a pushed
`v*` tag immutable: it can't be moved or deleted afterwards, so get
it right. Tag *creation* isn't restricted yet; see SETTINGS.md before
adding collaborators.

Use this only in genuine emergencies. For normal work, the
release-please PR flow is correct.

## Dry-run locally

```bash
make release-snapshot
```

Runs goreleaser in `--snapshot --clean` mode. Produces everything
a real release would, under `dist/`. Doesn't publish.

Takes ~1–2 minutes.

## After the release lands

- Binaries on GitHub Releases page.
- `.deb` + `.rpm` in assets.
- Homebrew cask committed to `amiwrpremium/homebrew-tap`.
- CHANGELOG.md on master has the new section.
- `.release-please-manifest.json` updated to the new version.

Announce: release notes are right there on the GitHub Release.

## Installing the new version

### From source:
```bash
git fetch --tags
git checkout v0.2.0
make build
sudo ./deploy/install.sh
```

### .deb:
```bash
wget https://github.com/amiwrpremium/shellboto/releases/download/v0.2.0/shellboto_0.2.0_linux_amd64.deb
sudo apt install ./shellboto_0.2.0_linux_amd64.deb
```

### Homebrew (CLI on macOS):
```bash
brew update && brew upgrade amiwrpremium/tap/shellboto
```

## Troubleshooting releases

### The release PR is stuck at 1.0.0 on a fresh repo

Add the `Release-As: 0.1.0` trailer commit (see above).

### release-please fails with "Bad credentials"

`RELEASE_PLEASE_TOKEN` is expired or revoked (HTTP 401). Every push
to `master` shows a red ✗ and the release PR stops updating. Follow
[../runbooks/release-token-expired.md](../runbooks/release-token-expired.md),
then `gh workflow run release-please.yml`.

### release-please fails with "Resource not accessible by personal access token"

The token is alive but missing a permission (HTTP 403). Regenerate it
with Contents, Pull requests, Issues and Workflows all Read and write
(see the runbook). Workflows matters when `master` has changed files
under `.github/workflows/` since the release branch was last written.

### release.yml fails at "preflight — HOMEBREW_TAP_GITHUB_TOKEN can write to the tap"

The tap token is missing, expired, revoked, or can't write to
`amiwrpremium/homebrew-tap`. The release page exists (release-please
published it) but no asset has been uploaded and the tap is untouched.
Rotate the token per the runbook and re-run the job.

### release.yml fails at the cask push, after the assets are uploaded

Don't re-run: goreleaser stops on the assets that already exist
(HTTP 422) before it reaches the cask, and rebuilt assets wouldn't
match the published checksums anyway. Push the cask to the tap by
hand instead; see the runbook.

### The Homebrew cask pushed but `brew install` fails

Goreleaser uses a static template; the `url` + `sha256` in the
pushed cask are filled in at release time. If those don't
match the published archive (e.g. if you manually re-uploaded
artifacts), `brew install` checksum fails. Re-cut the release.

## Read next

- [../packaging/](../packaging/) — goreleaser internals.
- [ci.md](ci.md) — the workflow files.
