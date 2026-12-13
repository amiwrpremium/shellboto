# Homebrew

Distributes the macOS CLI binary via a Homebrew tap. Linux users
install via the installer or `.deb` / `.rpm`.

## What gets distributed

Only the CLI subcommands — `shellboto doctor`, `audit verify`,
`db backup`, etc. The bot itself doesn't run on macOS
(`internal/shell/` uses Linux-specific syscalls).

Useful when you administer a Linux VPS from a macOS workstation
— `brew install` + use the CLI against backups or via SSH.

## Tap setup (one-time)

A single Homebrew tap can host every cask/formula you ever publish —
that's the whole design of taps. shellboto uses
`amiwrpremium/homebrew-tap` (the operator's existing tap; the
`homebrew-` prefix is required by Homebrew's tap discovery, the
short tap name is `tap`).

For the operator:

1. **If you don't already have a tap repo**: create an empty
   public repo `amiwrpremium/homebrew-tap` on GitHub. Don't add
   any files; goreleaser populates it. If you already have one
   (e.g. for other projects), you're done with this step.
2. Generate a fine-grained PAT:
   - Resource: `amiwrpremium/homebrew-tap` only.
   - Permissions: Contents: R/W.
   - Expiration: ≤ 1 year.
3. Add as `HOMEBREW_TAP_GITHUB_TOKEN` repo secret on the
   `shellboto` repo.

Once set, every shellboto release pushes
`Casks/shellboto.rb` into the tap. Other projects can write to
`Casks/<their-name>.rb` (or `Formula/<their-name>.rb`) in the same
tap independently.

## Install (user-facing)

```bash
brew tap amiwrpremium/tap
brew install shellboto
```

Or in one line (combining tap + install):

```bash
brew install amiwrpremium/tap/shellboto
```

The `amiwrpremium/tap/...` shorthand is `<owner>/<short-tap-name>/<cask>`.
The short tap name is the part after `homebrew-` in the repo
name — so `homebrew-tap` becomes just `tap` in the URL.

## Upgrade

```bash
brew update
brew upgrade shellboto
```

## Cask

Goreleaser writes `Casks/shellboto.rb` to the tap, generated
per-release from `.goreleaser.yaml`'s `homebrew_casks:` block. The
`url` + `sha256` fields are filled in by goreleaser from the
archives it just built (darwin and linux, amd64 + arm64).

Example of the generated cask (abridged):

```ruby
cask "shellboto" do
  version "0.2.0"

  on_macos do
    on_arm do
      url "https://github.com/amiwrpremium/shellboto/releases/download/v0.2.0/shellboto_0.2.0_darwin_arm64.tar.gz"
      sha256 "abc123..."
    end
    # on_intel, on_linux blocks likewise
  end

  name "shellboto"
  desc "Telegram bot that gives whitelisted users a live bash shell on the VPS"
  homepage "https://github.com/amiwrpremium/shellboto"

  binary "shellboto"

  postflight_steps do
    on_macos do
      run "/usr/bin/xattr", args: ["-dr", "com.apple.quarantine", "{{staged_path}}/shellboto"]
    end
  end
end
```

Homebrew picks the matching archive for the user's OS + arch. The
binaries are not signed or notarized, so the post-install step
strips the macOS quarantine bit; without it Gatekeeper refuses to
run the binary ("is damaged and can't be opened").

### Migrating from the old Formula

Releases up to v0.1.3 pushed `Formula/shellboto.rb` via goreleaser's
`brews:` block, which goreleaser deprecated (hard-deprecated in
v2.16, so `goreleaser check` fails on it). After the first release
that pushes the cask, clean up the tap repo once (done for v0.1.4 in
homebrew-tap `dab3189`):

1. Add `tap_migrations.json` at the tap root so existing installs
   follow the rename:

   ```json
   {
     "shellboto": "shellboto"
   }
   ```

2. Delete `Formula/shellboto.rb`.

`brew update` switches an existing formula install to the cask only
when the user trusts the cask; most installs trusted just the
formula, so Homebrew prints a notice instead and leaves 0.1.3 in
place. Its suggested fix installs the cask while the formula is still
linked, so the old binary stays on `PATH`. The order that works:

```bash
brew uninstall --formula shellboto
brew install --cask amiwrpremium/tap/shellboto
```

## PAT rotation

Fine-grained PATs have mandatory expiration. When it lapses, or
can't write to the tap, `release.yml`'s preflight
(`scripts/check-token.sh`) fails the job before goreleaser uploads
any asset, and the weekly `scheduled.yml` run warns about three
weeks before the expiry date. See
[../runbooks/release-token-expired.md](../runbooks/release-token-expired.md).

Rotation procedure:

1. Generate a new PAT (same scope).
2. Replace the `HOMEBREW_TAP_GITHUB_TOKEN` secret in shellboto.
3. Revoke the old PAT.
4. If a release failed at the preflight, re-run it:
   `gh workflow run release.yml --ref vX.Y.Z`. If it failed later,
   at the cask push, don't re-run; see the runbook.

## Without the tap secret

The secret is required. release-please has already published the
GitHub Release (without assets) when `release.yml` starts; goreleaser
uploads the assets and pushes the cask last, and an empty, expired or
read-only token does not skip the cask step: it fails the job after
the assets are up (and a plain re-run then trips over them). That is
why `release.yml` first checks that the token is alive and can write
to the tap, and stops before uploading anything when it can't.

## Linux on Homebrew?

Technically Homebrew works on Linux too (Linuxbrew). Nothing
prevents `brew install shellboto` from working on a Linux box,
but the `install.sh` installer is a better path for Linux:

- Sets up systemd unit.
- Prompts for token + superadmin.
- Configures `/etc/shellboto/env`.

Homebrew on Linux gets you just the binary on your `PATH`.

## What's NOT in the cask

- **systemd unit** — Homebrew on macOS has no systemd. If you
  want launchd, write your own plist; shellboto doesn't ship
  one.
- **installed config** — the example configs ship inside the
  archive (see the cask caveats for the copy commands), but nothing
  is written to `/etc/shellboto/` for you.
- **shell completions** — `shellboto completion bash|zsh|fish`
  prints them; the cask doesn't install them today.

## Reading the code

- `.goreleaser.yaml` `homebrew_casks:` block.

## Read next

- [goreleaser.md](goreleaser.md) — the config that drives this.
- [../development/releasing.md](../development/releasing.md) —
  where the push fits in the release flow.
