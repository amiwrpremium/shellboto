#!/usr/bin/env bash
# Smoke-test a built shellboto binary against a throwaway SQLite DB.
#
# Release builds use CGO_ENABLED=0 (see .goreleaser.yaml). A cgo-only
# SQLite driver still compiles there, but every DB open fails at
# runtime, and unit tests (which run with cgo on CI runners) never see
# it. This script runs the real binary through the DB-touching CLI
# paths so that class of bug fails CI instead of shipping.
#
# Usage: scripts/smoke-db.sh <path-to-shellboto-binary>
set -euo pipefail

bin=${1:?usage: $0 <path-to-shellboto-binary>}
if [[ ! -x "$bin" ]]; then
    echo "smoke-db: $bin is not an executable file" >&2
    exit 2
fi
bin=$(cd "$(dirname "$bin")" && pwd)/$(basename "$bin")

# The point is to exercise the binary as released, so insist it was
# built without cgo when the toolchain can tell us.
if command -v go >/dev/null 2>&1; then
    if ! go version -m "$bin" | grep -q 'CGO_ENABLED=0'; then
        echo "smoke-db: $bin was not built with CGO_ENABLED=0" >&2
        go version -m "$bin" | grep -E 'CGO_ENABLED|GOOS|GOARCH' >&2 || true
        exit 1
    fi
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

db="$work/state/state.db"
cfg="$work/config.toml"
printf 'db_path = "%s"\n' "$db" > "$cfg"

# Placeholder credentials: config.Load requires them, nothing here
# talks to Telegram.
export SHELLBOTO_TOKEN=smoke-test-placeholder
export SHELLBOTO_SUPERADMIN_ID=1
SHELLBOTO_AUDIT_SEED=$(printf '0%.0s' $(seq 1 64))
export SHELLBOTO_AUDIT_SEED

run() {
    echo "+ shellboto $*"
    "$bin" "$@"
}

run -version
run db info -config "$cfg"
[[ -s "$db" ]] || { echo "smoke-db: $db was not created" >&2; exit 1; }
run audit verify -config "$cfg"
run db backup -config "$cfg" "$work/snapshot.db"
[[ -s "$work/snapshot.db" ]] || { echo "smoke-db: backup is empty" >&2; exit 1; }
run db vacuum -config "$cfg"

echo "smoke-db: OK"
