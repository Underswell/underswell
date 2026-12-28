#!/bin/sh
set -eu
export LC_ALL=C
[ "$#" -eq 4 ] || exit 1
uid=$(/usr/bin/id -u)
[ "$uid" -gt 0 ] || exit 1
root=./macos-root
bin=$root/usr/local/libexec
pl=$root/Library/LaunchDaemons/org.underswell.vessel.plist
for d in "$root" "$root/usr" "$root/usr/local" "$bin" "$root/Library" "$root/Library/LaunchDaemons"
do
  [ -d "$d" ] && [ ! -L "$d" ] || exit 1
  [ "$(/usr/bin/stat -f '%Lp:%u' "$d")" = "700:$uid" ] || exit 1
done
verify() {
  [ -f "$1" ] && [ ! -L "$1" ] && [ -s "$1" ] || exit 1
  [ "$(/usr/bin/stat -f '%Lp:%l:%u' "$1")" = "$2:1:$uid" ] || exit 1
  got=$(/usr/bin/shasum -a 256 < "$1") || exit 1
  [ "$got" = "$3  -" ] || exit 1
}
verify "$bin/uw-vessel" 755 "$1"
verify "$bin/uw-vessel-job" 755 "$2"
verify "$bin/uw-vessel-start" 755 "$3"
verify "$pl" 644 "$4"
check_count() {
  paths=$(/usr/bin/find "$root" -print) || exit 1
  count=$(/usr/bin/printf '%s' "$paths" | /usr/bin/wc -l)
  [ "$count" -eq 9 ] || exit 1
}
check_count
