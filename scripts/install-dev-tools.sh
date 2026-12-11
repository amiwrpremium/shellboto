#!/usr/bin/env bash
# One-shot install for shellboto's dev toolchain.
# Re-running is safe: a tool is (re)installed only if it is missing or
# not at the pinned version below, so this is also how you upgrade.
#
# Usage:  ./scripts/install-dev-tools.sh
# After:  make hooks-install   (wires lefthook into .git/hooks)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091 source=../deploy/lib.sh
source "$SCRIPT_DIR/../deploy/lib.sh"

color_init

title "shellboto dev tooling"

need_cmd go git

GOBIN="$(go env GOPATH)/bin"
case ":$PATH:" in
    *":$GOBIN:"*) ;;
    *) warn "$GOBIN is not on your PATH — add it so the tools install below are usable." ;;
esac

# Pinned versions. Keep the ones CI also uses in sync with
# .github/workflows/ci.yml, release.yml and the Makefile.
GOLANGCI_LINT_VERSION="v2.16.0"
GORELEASER_VERSION="v2.20.6"
GOVULNCHECK_VERSION="v1.11.0"
GOIMPORTS_VERSION="v0.54.0"      # golang.org/x/tools
LEFTHOOK_VERSION="v1.13.6"
GITLEAKS_VERSION="v8.30.1"
GIT_CHGLOG_VERSION="v0.15.4"

# install_go_tool NAME IMPORT_PATH VERSION
#
# Runs `go install IMPORT_PATH@VERSION` when the binary is missing or
# was built from a different module version (read from the binary's
# embedded build info), so re-running the script upgrades stale tools.
install_go_tool() {
    local name="$1" importpath="$2" want="$3" path have
    if path="$(command -v "$name" 2>/dev/null)"; then
        have="$(go version -m "$path" 2>/dev/null | awk '$1 == "mod" { print $3; exit }')"
        if [[ "$have" == "$want" ]]; then
            ok "$name $want already installed ($path)"
            return
        fi
        info "upgrading $name ${have:-(unknown version)} → $want …"
    else
        info "installing $name $want …"
    fi
    go install "${importpath}@${want}"
    ok "$name $want installed"
}

section "Go-based tools"

install_go_tool lefthook        github.com/evilmartians/lefthook                         "$LEFTHOOK_VERSION"
install_go_tool golangci-lint   github.com/golangci/golangci-lint/v2/cmd/golangci-lint    "$GOLANGCI_LINT_VERSION"
install_go_tool goreleaser      github.com/goreleaser/goreleaser/v2                       "$GORELEASER_VERSION"
install_go_tool git-chglog      github.com/git-chglog/git-chglog/cmd/git-chglog           "$GIT_CHGLOG_VERSION"
install_go_tool gitleaks        github.com/zricethezav/gitleaks/v8                        "$GITLEAKS_VERSION"
install_go_tool govulncheck     golang.org/x/vuln/cmd/govulncheck                         "$GOVULNCHECK_VERSION"
install_go_tool goimports       golang.org/x/tools/cmd/goimports                          "$GOIMPORTS_VERSION"

section "System tools"

if command -v yamllint >/dev/null 2>&1; then
    ok "yamllint already installed"
elif command -v brew >/dev/null 2>&1; then
    info "installing yamllint via brew …"
    brew install yamllint
    ok "yamllint installed"
elif command -v apt-get >/dev/null 2>&1; then
    info "installing yamllint via apt …"
    sudo apt-get update -qq
    sudo apt-get install -y yamllint
    ok "yamllint installed"
elif command -v dnf >/dev/null 2>&1; then
    info "installing yamllint via dnf …"
    sudo dnf install -y yamllint
    ok "yamllint installed"
elif command -v pip3 >/dev/null 2>&1; then
    info "installing yamllint via pip3 (user) …"
    pip3 install --user yamllint
    ok "yamllint installed"
else
    warn "yamllint not installed automatically — install manually if you want the pre-commit yaml check"
fi

if command -v shellcheck >/dev/null 2>&1; then
    ok "shellcheck already installed"
else
    warn "shellcheck not installed — install via your package manager (apt/brew/dnf install shellcheck)"
fi

echo
title "done"
info ""
info "  Next: make hooks-install"
info "  See CONTRIBUTING.md for the full dev workflow."
echo
