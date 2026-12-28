#!/usr/bin/env bash
# UW Vessel installer for the runner machine, run as root with bash:
#   bash uw-vessel-install.sh install --tarball T --expect-sha256 H --name NAME [--account uwvessel] [--tunnel-account uwtunnel] [--data /mnt/data/uw-vessel]
#   bash uw-vessel-install.sh update --tarball T --expect-sha256 H
#   bash uw-vessel-install.sh uninstall [--purge]
# Run the copy unpacked from the approved tarball: it checks the tarball's sha256, then refuses unless
# its own directory is that tarball's deploy/. It never reads the credential, never installs Go and never
# changes an account's groups.
set -euo pipefail
umask 022
action="${1:-}"
[ $# -gt 0 ] && shift
tarball="" expect="" account=uwvessel tunnel=uwtunnel data=/mnt/data/uw-vessel purge=no runner_name=""
toolchain=/mnt/data/uw-vessel-toolchain/go1.27.3 goversion=go1.27.3
opt=/opt/uw-vessel etc=/etc/uw-vessel units=/etc/systemd/system
cred=/etc/credstore.encrypted/uw-vessel-runner-token
while [ $# -gt 0 ]; do
  case "$1" in
    --tarball) tarball="$2"; shift 2 ;;
    --expect-sha256) expect="$2"; shift 2 ;;
    --account) account="$2"; shift 2 ;;
    --tunnel-account) tunnel="$2"; shift 2 ;;
    --data) data="$2"; shift 2 ;;
    --name) runner_name="$2"; shift 2 ;;
    --purge) purge=yes; shift ;;
    *) echo "uw-vessel-install: unknown argument $1" >&2; exit 2 ;;
  esac
done
say() { echo "uw-vessel-install: $*"; }
die() { echo "uw-vessel-install: REFUSED: $*" >&2; exit 1; }
here="$(cd "$(dirname "$0")" && pwd)"

source "$here/install-verify.sh"
[ "$(id -u)" = 0 ] || [ -z "$action" ] || die "run as root"
if [ "$action" = install ] || [ "$action" = update ]; then
  [ -e "$etc/runner-config.json" ] || [[ "$runner_name" =~ ^[a-z0-9][a-z0-9-]{0,62}$ ]] || die "--name NAME (a-z, 0-9, -) is needed"
fi
case "$action" in
  install) verify; check_mount; host_check; lay_release; lay_sshd; check_credential
    say "next: sudo $opt/current/uw-vessel credential new (if absent), the tunnel key line, then sudo systemctl start uw-vessel-preflight" ;;
  update) verify; check_mount; host_check; stop_drained; lay_release; check_credential; start_checked ;;
  uninstall) for f in "$here"/install-*.sh; do [ "$f" = "$here/install-verify.sh" ] || source "$f"; done; uninstall ;;
  *) echo "usage: bash uw-vessel-install.sh install|update|uninstall [options]" >&2; exit 2 ;;
esac
