#!/bin/sh
# shellboto pre-remove. Runs before the package manager removes or
# replaces the old package's files. Preserves /etc/shellboto/env and
# /var/lib/shellboto/state.db — the package manager only owns the
# binary + unit + *.example files.
#
# Package managers call this script with different arguments:
#   deb prerm:   remove | upgrade <new-version> | deconfigure ...
#                | failed-upgrade <old-version>
#   rpm %preun:  $1 = package instances left afterwards
#                (0 = erase, 1 = upgrade)
#
# Only a real removal stops and disables the service. An upgrade leaves
# it alone; postinstall.sh restarts it onto the new binary. (Packages up
# to 0.1.3 disabled the service on every upgrade.)

set -e

case "${1:-}" in
    remove|deconfigure|0) ;;
    *) exit 0 ;;
esac

command -v systemctl >/dev/null 2>&1 || exit 0

systemctl disable shellboto >/dev/null 2>&1 || true

# If this removal was started from a shell spawned by the bot, the
# package manager itself lives in shellboto.service's cgroup: stopping
# the service now would kill it half-way through. Leave the stop to the
# operator in that case.
if grep -qs 'shellboto\.service' /proc/self/cgroup; then
    echo "note: running inside shellboto.service, so not stopping it now."
    echo "      Stop it when the removal has finished: systemctl stop shellboto"
else
    systemctl --no-block stop shellboto || true
fi

exit 0
