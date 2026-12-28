#!/bin/sh
set -eu
export LC_ALL=C
[ "$#" -eq 3 ] || exit 1
[ -n "$1" ] || exit 1
./uw-vessel check-install-volume "$1" >/dev/null 2>&1 || exit 1
/bin/sh ./macos/check-mac-accounts.sh "$2" "$3" >/dev/null 2>&1 || exit 1
check_assets() {
  /usr/bin/plutil -lint ./org.underswell.vessel.plist >/dev/null 2>&1 || exit 1
  /bin/sh ./macos/render-mac-helper-rule.sh >/dev/null 2>&1 || exit 1
}
check_assets
