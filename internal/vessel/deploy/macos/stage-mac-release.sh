#!/bin/sh
set -eu
[ "$#" -eq 0 ] || exit 1
[ "$(/usr/bin/id -u)" -gt 0 ] || exit 1
umask 077
[ -d ./macos ] && [ ! -L ./macos ] || exit 1
for f in ./uw-vessel ./uw-vessel-job ./macos/uw-vessel-start ./org.underswell.vessel.plist
do
  [ -f "$f" ] && [ ! -L "$f" ] && [ -s "$f" ] || exit 1
done
/bin/mkdir ./macos-root
bin=./macos-root/usr/local/libexec
daemons=./macos-root/Library/LaunchDaemons
/bin/mkdir -p "$bin" "$daemons"
stage_bin() {
  /usr/bin/install -m 0755 "$1" "$bin/$2"
}
stage_bin ./uw-vessel uw-vessel
stage_bin ./uw-vessel-job uw-vessel-job
stage_bin ./macos/uw-vessel-start uw-vessel-start
/usr/bin/install -m 0644 ./org.underswell.vessel.plist "$daemons/org.underswell.vessel.plist"
