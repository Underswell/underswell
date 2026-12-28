#!/usr/bin/env bash
# Fetches the pinned docker client for the application image of the simple installation,
# the way scripts/fetch-codex.sh fetches Codex.
#   fetch-docker-cli.sh <pin file> <output dir>
# It downloads the archive the pin names, checks the archive's SHA-256, takes the one member
# and checks its SHA-256, and only then writes <output dir>/docker. A client already there
# with the pinned SHA-256 is reused. Any mismatch refuses and leaves no client. The URL must
# be https (file:// is accepted for the offline test only). Nothing is copied from the
# machine that builds.
set -euo pipefail
pin="$1"; out="$2"

value() { # value <KEY>: the pin's value, exactly one line
  local v
  v="$(grep -E "^$1=" "$pin" | cut -d= -f2- || true)"
  if [ -z "$v" ] || [ "$(grep -cE "^$1=" "$pin")" -ne 1 ]; then
    echo "fetch-docker-cli: the pin must name $1 exactly once" >&2; exit 1
  fi
  printf '%s' "$v"
}
URL="$(value URL)"; ARCHIVE_SHA256="$(value ARCHIVE_SHA256)"; MEMBER="$(value MEMBER)"; SHA256="$(value SHA256)"

case "$URL" in
  https://*|file://*) ;;
  *) echo "fetch-docker-cli: $URL is not an https URL; refusing" >&2; exit 1 ;;
esac

mkdir -p "$out"
if [ -f "$out/docker" ] && [ "$(sha256sum < "$out/docker" | cut -d' ' -f1)" = "$SHA256" ]; then
  echo "fetch-docker-cli: $out/docker already verified ($SHA256)"
  exit 0
fi
rm -f "$out/docker"
work="$(mktemp -d "$out/.fetch.XXXXXX")"
trap 'rm -r "$work"' EXIT

curl --proto '=https,file' -fsSL -o "$work/archive.tgz" "$URL"
got="$(sha256sum < "$work/archive.tgz" | cut -d' ' -f1)"
if [ "$got" != "$ARCHIVE_SHA256" ]; then
  echo "fetch-docker-cli: the archive has SHA-256 $got, ARCHIVE_SHA256 says $ARCHIVE_SHA256; refusing" >&2; exit 1
fi
mkdir "$work/x"
if ! tar -xzf "$work/archive.tgz" -C "$work/x" --no-same-owner -- "$MEMBER" 2>/dev/null; then
  echo "fetch-docker-cli: the archive has no member MEMBER=$MEMBER; refusing" >&2; exit 1
fi
got="$(sha256sum < "$work/x/$MEMBER" | cut -d' ' -f1)"
if [ "$got" != "$SHA256" ]; then
  echo "fetch-docker-cli: $MEMBER has SHA-256 $got, the pin's SHA256 says $SHA256; refusing" >&2; exit 1
fi
install -m 0755 "$work/x/$MEMBER" "$out/docker"
echo "fetch-docker-cli: $out/docker verified ($SHA256)"
