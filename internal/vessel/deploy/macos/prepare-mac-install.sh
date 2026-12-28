#!/bin/sh
set -eu
export LC_ALL=C
[ "$#" -eq 7 ] || exit 1
[ "$(/usr/bin/id -u)" -gt 0 ] || exit 1
umask 077
[ -d ./macos ] && [ ! -L ./macos ] || exit 1
[ ! -e ./macos-root ] && [ ! -L ./macos-root ] || exit 1
for s in check-mac-install check-mac-accounts render-mac-helper-rule stage-mac-release verify-mac-stage
do
  f=./macos/$s.sh
  [ -f "$f" ] && [ ! -L "$f" ] && [ -s "$f" ] || exit 1
done
match_input() {
  [ -f "$1" ] && [ ! -L "$1" ] && [ -s "$1" ] || exit 1
  got=$(/usr/bin/shasum -a 256 < "$1") || exit 1
  [ "$got" = "$2  -" ] || exit 1
}
match_input ./uw-vessel "$4"
match_input ./uw-vessel-job "$5"
match_input ./macos/uw-vessel-start "$6"
match_input ./org.underswell.vessel.plist "$7"
/bin/sh ./macos/check-mac-install.sh "$1" "$2" "$3" || exit 1
stage_and_verify() {
  /bin/sh ./macos/stage-mac-release.sh || exit 1
  /bin/sh ./macos/verify-mac-stage.sh "$1" "$2" "$3" "$4" || exit 1
}
stage_and_verify "$4" "$5" "$6" "$7"
