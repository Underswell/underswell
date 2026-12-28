#!/bin/sh
set -eu
export LC_ALL=C
[ "$#" -eq 1 ] || exit 1
[ "$(/usr/bin/id -u)" -gt 0 ] || exit 1
[ "${#1}" -eq 40 ] || exit 1
case "$1" in
  *[!0-9a-f]*) exit 1 ;;
esac
umask 077
out=./macos-kit
src=./internal/vessel/deploy
/bin/mkdir "$out"
/bin/mkdir "$out/macos"
export GOTOOLCHAIN=local GOENV=off GOFLAGS= GOWORK=off GOPROXY=off GONOPROXY=none
export CGO_ENABLED=0 GOOS=darwin GOARCH=arm64
build() {
  name=$1
  shift
  go build -mod=readonly -trimpath -buildvcs=false "$@" -o "$out/$name" "./internal/vessel/cmd/$name"
}
build uw-vessel -ldflags "-X main.commit=$1"
build uw-vessel-job
copy_asset() {
  [ -f "$src/$1" ] && [ ! -L "$src/$1" ] && [ -s "$src/$1" ] || exit 1
  /usr/bin/install -m 0600 "$src/$1" "$out/$1"
}
for f in org.underswell.vessel.plist macos/uw-vessel-start macos/check-mac-install.sh macos/check-mac-accounts.sh macos/render-mac-helper-rule.sh macos/stage-mac-release.sh macos/verify-mac-stage.sh macos/prepare-mac-install.sh macos/check-mac-destinations.sh
do
  copy_asset "$f"
done
