#!/usr/bin/env bash
# check-token.sh NAME [WARN_DAYS] [REPO]
#
# Verifies that the GitHub token held in the environment variable NAME
# (e.g. RELEASE_PLEASE_TOKEN) is still accepted by the GitHub API, and
# warns when its expiry is near. With REPO (owner/name) it also proves
# the token can write to that repository's contents. Used by
# release-please.yml and release.yml as a preflight, and by
# scheduled.yml as a weekly health check, so an expired or
# under-permissioned PAT shows up as a clear error instead of an opaque
# "Bad credentials" or "403 Resource not accessible" deep inside
# another action.
#
#   exit 0  token valid (a ::warning:: is emitted if it expires within
#           WARN_DAYS days, default 21) and, if REPO is given, allowed
#           to write REPO's contents
#   exit 1  token missing, rejected (401), not allowed to write REPO,
#           or the API check failed
#
# Never prints the token. Rotation steps:
# docs/runbooks/release-token-expired.md
set -euo pipefail

name="${1:?usage: check-token.sh NAME [WARN_DAYS] [REPO]}"
warn_days="${2:-21}"
repo="${3:-}"
runbook="docs/runbooks/release-token-expired.md"
api="${GITHUB_API_URL:-https://api.github.com}"

token="${!name:-}"
if [[ -z "$token" ]]; then
    echo "::error title=${name} is not set::The ${name} repository secret is empty or missing. Create it as described in ${runbook}."
    exit 1
fi

if [[ -n "$repo" && ! "$repo" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]]; then
    echo "::error title=check-token.sh usage::REPO must be owner/name, got '${repo}'."
    exit 1
fi

headers="$(mktemp)"
probe_headers="$(mktemp)"
probe_body="$(mktemp)"
trap 'rm -f "$headers" "$probe_headers" "$probe_body"' EXIT

# Both calls are safe to repeat, so let curl retry transient failures
# (timeouts, 429, 5xx) instead of failing a release on a network blip.
curl_gh=(curl -sS --retry 3 --retry-delay 2
    -H "Authorization: Bearer ${token}"
    -H "Accept: application/vnd.github+json"
    -H "X-GitHub-Api-Version: 2022-11-28")

# /rate_limit works for any valid token and does not count against the
# rate limit, so it isolates "is this credential alive" from scopes.
code="$("${curl_gh[@]}" -o /dev/null -D "$headers" -w '%{http_code}' \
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
# Reported before the write check so a token that is both expiring
# and under-permissioned shows both problems.
expiry="$(grep -i '^github-authentication-token-expiration:' "$headers" | tail -n1 | cut -d' ' -f2- | tr -d '\r' || true)"
if [[ -z "$expiry" ]]; then
    echo "${name}: valid, no expiration reported."
elif ! expiry_epoch="$(date -u -d "$expiry" +%s 2>/dev/null)"; then
    echo "::notice title=${name} expiry::${name} is valid and expires ${expiry}."
else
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
fi

[[ -n "$repo" ]] || exit 0

# A live token can still be unable to push: fine-grained PATs can always
# read public repositories, so only a write proves Contents: write.
# Creating the empty blob is that write with nothing to show for it:
# blobs are content-addressed (always e69de29bb2d1...), no commit, ref
# or event is created, and repeat calls return the same object. It needs
# exactly Contents: write (classic PATs: repo or public_repo scope plus
# push access), the permission behind both goreleaser's cask push (the
# contents API) and release-please's commits (the Git data API).
code="$("${curl_gh[@]}" -o "$probe_body" -D "$probe_headers" -w '%{http_code}' \
    -X POST \
    -H "Content-Type: application/json" \
    --data '{"content":"","encoding":"utf-8"}' \
    "${api}/repos/${repo}/git/blobs")" || {
    echo "::error title=${name} check failed::Could not reach ${api} to verify that ${name} can write to ${repo}."
    exit 1
}
# GitHub's reason and, for fine-grained PATs, the permission it
# wanted. Neither contains the token.
msg="$(jq -r '.message // empty' "$probe_body" 2>/dev/null || true)"
wanted="$(grep -i '^x-accepted-github-permissions:' "$probe_headers" | tail -n1 | cut -d' ' -f2- | tr -d '\r' || true)"
case "$code" in
    201) echo "${name}: can write to ${repo}." ;;
    403|429)
        if [[ "$code" == 429 || "$msg" == *"rate limit"* ]] \
            || grep -qi '^x-ratelimit-remaining: 0[[:space:]]*$' "$probe_headers"; then
            echo "::error title=${name} check rate-limited::GitHub rate-limited the write check on ${repo} (HTTP ${code}). Re-run this workflow in a few minutes."
        else
            echo "::error title=${name} cannot write to ${repo}::${name} is valid but GitHub refused a write to ${repo} (HTTP 403: ${msg:-Forbidden}${wanted:+; needs ${wanted}}). Regenerate it with ${repo} under Repository access and Contents set to Read and write, as described in ${runbook}."
        fi
        exit 1
        ;;
    404)
        echo "::error title=${name} cannot see ${repo}::GitHub returned HTTP 404 for ${repo}: the repository does not exist or ${name} has no access to it (fine-grained PAT: wrong resource owner or ${repo} not selected; classic PAT: no repo scope). See ${runbook}."
        exit 1
        ;;
    *)
        echo "::error title=${name} check failed::Unexpected HTTP ${code}${msg:+ (${msg})} while checking that ${name} can write to ${repo}. See ${runbook}."
        exit 1
        ;;
esac
