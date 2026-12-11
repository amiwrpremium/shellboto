#!/usr/bin/env bash
# check-token.sh NAME [WARN_DAYS]
#
# Verifies that the GitHub token held in the environment variable NAME
# (e.g. RELEASE_PLEASE_TOKEN) is still accepted by the GitHub API, and
# warns when its expiry is near. Used by release-please.yml and
# release.yml as a preflight, and by scheduled.yml as a weekly health
# check, so an expired PAT shows up as a clear error instead of an
# opaque "Bad credentials" deep inside another action.
#
#   exit 0  token valid (a ::warning:: is emitted if it expires within
#           WARN_DAYS days, default 21)
#   exit 1  token missing, rejected (401) or the API check failed
#
# Never prints the token. Rotation steps:
# docs/runbooks/release-token-expired.md
set -euo pipefail

name="${1:?usage: check-token.sh NAME [WARN_DAYS]}"
warn_days="${2:-21}"
runbook="docs/runbooks/release-token-expired.md"
api="${GITHUB_API_URL:-https://api.github.com}"

token="${!name:-}"
if [[ -z "$token" ]]; then
    echo "::error title=${name} is not set::The ${name} repository secret is empty or missing. Create it as described in ${runbook}."
    exit 1
fi

headers="$(mktemp)"
trap 'rm -f "$headers"' EXIT

# /rate_limit works for any valid token and does not count against the
# rate limit, so it isolates "is this credential alive" from scopes.
code="$(curl -sS -o /dev/null -D "$headers" -w '%{http_code}' \
    -H "Authorization: Bearer ${token}" \
    -H "Accept: application/vnd.github+json" \
    -H "X-GitHub-Api-Version: 2022-11-28" \
    "${api}/rate_limit")" || {
    echo "::error title=${name} check failed::Could not reach ${api} to verify ${name}."
    exit 1
}

case "$code" in
    200) ;;
    401)
        echo "::error title=${name} expired or revoked::GitHub rejected ${name} (HTTP 401 Bad credentials). Generate a new token and update the secret as described in ${runbook}, then re-run this workflow."
        exit 1
        ;;
    *)
        echo "::error title=${name} check failed::Unexpected HTTP ${code} while verifying ${name}. See ${runbook}."
        exit 1
        ;;
esac

# Expiring tokens (fine-grained and classic PATs) carry this header,
# e.g. "2027-01-31 12:00:00 UTC" or "2027-01-31 12:00:00 -0800".
expiry="$(grep -i '^github-authentication-token-expiration:' "$headers" | cut -d' ' -f2- | tr -d '\r' || true)"
if [[ -z "$expiry" ]]; then
    echo "${name}: valid, no expiration reported."
    exit 0
fi

if ! expiry_epoch="$(date -u -d "$expiry" +%s 2>/dev/null)"; then
    echo "::notice title=${name} expiry::${name} is valid and expires ${expiry}."
    exit 0
fi

days_left=$(( (expiry_epoch - $(date -u +%s)) / 86400 ))
if (( days_left < warn_days )); then
    msg="${name} expires ${expiry} (${days_left} days). Rotate it before then: ${runbook}."
    echo "::warning title=${name} expires soon::${msg}"
    if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
        printf '> [!WARNING]\n> %s\n' "$msg" >> "$GITHUB_STEP_SUMMARY"
    fi
else
    echo "${name}: valid, expires ${expiry} (${days_left} days)."
fi
