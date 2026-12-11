#!/bin/sh
# shellboto post-install: register the unit + tell the operator what
# they still need to do. A fresh install does NOT auto-start — the env
# file has placeholders until the operator sets TOKEN/SUPERADMIN_ID. An
# upgrade restarts a running service onto the new binary.
#
# Package managers call this script with different arguments:
#   deb postinst: configure <previously-configured-version>
#                 (empty on a first install) | abort-* ...
#   rpm %post:    $1 = package instances after this one
#                 (1 = install, 2+ = upgrade)

set -e

is_upgrade=0
case "${1:-}" in
    configure)       if [ -n "${2:-}" ]; then is_upgrade=1; fi ;;
    abort-*)         exit 0 ;;
    [0-9]*)          if [ "$1" -ge 2 ]; then is_upgrade=1; fi ;;
esac

# Make sure /etc/shellboto exists with the right mode. The example
# files were already placed there by the package payload; this just
# tightens the parent dir if it happened to be looser.
install -d -m 0700 /etc/shellboto

# Copy the examples into the active config / env file only if those
# don't already exist (upgrade-safe — preserves operator edits).
if [ ! -e /etc/shellboto/env ]; then
    cp -a /etc/shellboto/env.example /etc/shellboto/env
    chmod 0600 /etc/shellboto/env
fi
if [ ! -e /etc/shellboto/config.toml ]; then
    cp -a /etc/shellboto/config.toml.example /etc/shellboto/config.toml
    chmod 0600 /etc/shellboto/config.toml
fi

if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
fi

if [ "$is_upgrade" = 1 ]; then
    if ! command -v systemctl >/dev/null 2>&1; then
        exit 0
    fi
    # An upgrade started from a shell spawned by the bot runs inside
    # shellboto.service's cgroup: restarting the service now would kill
    # the package manager half-way through. Leave it to the operator.
    if grep -qs 'shellboto\.service' /proc/self/cgroup; then
        echo "note: running inside shellboto.service, so not restarting it now."
        echo "      Restart it when the upgrade has finished: systemctl restart shellboto"
    else
        systemctl --no-block try-restart shellboto || true
    fi
    if ! systemctl is-enabled --quiet shellboto 2>/dev/null; then
        echo "note: shellboto is not enabled. Packages up to 0.1.3 disabled the service"
        echo "      on every upgrade; if it was enabled before, re-enable it with:"
        echo "      systemctl enable --now shellboto"
    fi
    exit 0
fi

cat <<'EOF'

shellboto installed.

Next steps:
  1. Edit /etc/shellboto/env and set SHELLBOTO_TOKEN (from @BotFather)
     and SHELLBOTO_SUPERADMIN_ID (your Telegram user ID).
  2. Generate an audit seed:
       openssl rand -hex 32
     and paste it as the value of SHELLBOTO_AUDIT_SEED.
  3. Verify with: shellboto doctor
  4. Enable + start: systemctl enable --now shellboto
  5. Tail logs:      journalctl -u shellboto -f

EOF

exit 0
