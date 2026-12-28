#!/bin/sh
set -eu
export LC_ALL=C
[ "$#" -eq 0 ] || exit 1
directory() {
  [ -d "$1" ] && [ ! -L "$1" ] && [ -r "$1" ] && [ -x "$1" ] || exit 1
  meta=$(/usr/bin/stat -f '%u:%g:%Lp' "$1") || exit 1
  [ "$meta" = 0:0:755 ] || exit 1
}
absent() {
  [ ! -e "$1" ] && [ ! -L "$1" ] || exit 1
}
directory /Library
directory /Library/LaunchDaemons
absent /Library/LaunchDaemons/org.underswell.vessel.plist
directory /usr
directory /usr/local
bin=/usr/local/libexec
[ ! -L "$bin" ] || exit 1
check_bin() {
  directory "$1"
  absent "$1/uw-vessel"
  absent "$1/uw-vessel-job"
  absent "$1/uw-vessel-start"
}
if [ -e "$bin" ]
then
  check_bin "$bin"
fi
