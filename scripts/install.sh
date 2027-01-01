#!/bin/sh
# Installs the underswell command of release @VERSION@ for the account that runs it. The
# release page's one instruction:
#   curl -fsSL @URL@/install.sh | sh
# It downloads the command, images.txt, release.txt and the release's SHA256SUMS over https,
# refuses a file whose SHA-256 is not the listed one, and places the release in
# ~/.local/share/underswell/releases/VERSION/. On a new installation ~/.local/bin/underswell
# becomes a link to its command; an installed command is never replaced: underswell upgrade
# VERSION switches to the new release. It needs no root and changes nothing else. There is no
# signature yet: the checksum shows that the files are the ones the release page lists, not who
# made them (recorded limit 4).
set -eu
version="@VERSION@"
url="${UNDERSWELL_RELEASE_URL:-@URL@}"
bin="${UNDERSWELL_BIN_DIR:-$HOME/.local/bin}"
data="${UNDERSWELL_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/underswell}"
stop() { echo "install: $*" >&2; exit 1; }
case "$url" in
  https://*|file:///*) ;;
  *) stop "$url is not an https address; refusing" ;;
esac
case "$(uname -s) $(uname -m)" in
  "Linux x86_64") command=underswell-linux-amd64 images=images.txt ;;
  "Linux aarch64") command=underswell-linux-arm64 images=images-arm64.txt ;;
  *) stop "this release is for Linux on x86_64 or aarch64 only" ;;
esac
for tool in curl sha256sum mktemp ln cmp; do
  command -v "$tool" > /dev/null || stop "$tool is needed and was not found"
done
rel="$data/releases/$version"
mkdir -p "$data/releases"
work="$(mktemp -d "$data/releases/.$version.XXXXXX")"
trap 'rm -rf "$work"' EXIT
for f in "$command" SHA256SUMS "$images" release.txt; do
  curl --proto '=https,file' --speed-limit 1 --speed-time 60 -fsSL -o "$work/$f" "$url/$f" || stop "$f could not be downloaded from $url; nothing was installed"
done
for f in "$command" "$images" release.txt; do
  want="$(grep -E "^[0-9a-f]{64}  $f\$" "$work/SHA256SUMS" | cut -d' ' -f1)"
  got="$(sha256sum < "$work/$f" | cut -d' ' -f1)"
  [ -n "$want" ] || stop "SHA256SUMS does not list $f; nothing was installed"
  [ "$got" = "$want" ] || stop "the download $f has SHA-256 $got, SHA256SUMS says $want; nothing was installed"
done
# A release built with a console names its digest and lists its archive, both or neither; the archive is taken only
# as a tree of plain files and folders.
lines="$(grep -E '[ *]console\.tar\.gz$' "$work/SHA256SUMS")" || [ $? = 1 ] || stop "SHA256SUMS cannot be read; nothing was installed"
named="$(grep -E '^CONSOLE=' "$work/release.txt")" || [ $? = 1 ] || stop "release.txt cannot be read; nothing was installed"
digest=
if [ -n "$lines$named" ]; then
  want="$(printf '%s\n' "$lines" | sed -n 's/^\([0-9a-f]\{64\}\)  console\.tar\.gz$/\1/p')"
  digest="$(printf '%s\n' "$named" | sed -n 's/^CONSOLE=\(sha256:[0-9a-f]\{64\}\)$/\1/p')"
  { [ -n "$want" ] && [ "$lines" = "$want  console.tar.gz" ] && [ -n "$digest" ] && [ "$named" = "CONSOLE=$digest" ]; } ||
    stop "release.txt and SHA256SUMS do not agree about the console; nothing was installed"
  command -v tar > /dev/null || stop "tar is needed and was not found"
  curl --proto '=https,file' --speed-limit 1 --speed-time 60 -fsSL -o "$work/console.tar.gz" "$url/console.tar.gz" || stop "console.tar.gz could not be downloaded from $url; nothing was installed"
  got="$(sha256sum < "$work/console.tar.gz" | cut -d' ' -f1)"
  [ "$got" = "$want" ] || stop "the download console.tar.gz has SHA-256 $got, SHA256SUMS says $want; nothing was installed"
  names="$(tar -tzf "$work/console.tar.gz")" && kinds="$(tar -tvzf "$work/console.tar.gz")" || stop "console.tar.gz cannot be read; nothing was installed"
  if printf '%s\n' "$names" | grep -qE '^/|(^|/)\.\.(/|$)' || printf '%s\n' "$kinds" | grep -q '^[^-d]'; then
    stop "console.tar.gz holds a link or a path outside its folder; nothing was installed"
  fi
  mkdir "$work/console"
  tar -xzf "$work/console.tar.gz" -C "$work/console" --no-same-owner --no-same-permissions || stop "console.tar.gz could not be unpacked; nothing was installed"
fi
[ "$images" = images.txt ] || mv "$work/$images" "$work/images.txt"
got="$(sha256sum < "$work/$command" | cut -d' ' -f1)"
mv "$work/$command" "$work/underswell"
chmod 0755 "$work/underswell" "$work"
# A folder of other files stops the installation before anything is placed.
if [ -e "$rel" ]; then
  for f in underswell SHA256SUMS images.txt release.txt; do
    cmp -s "$work/$f" "$rel/$f" || stop "$rel holds other files than this release's; nothing was installed"
  done
fi
# A new installation gets the console now; an installed one gets it from underswell upgrade. The command keeps the
# one that the user chose, and stops when it cannot tell.
if [ -n "$digest" ] && [ ! -e "$bin/underswell" ] && [ ! -L "$bin/underswell" ]; then
  UNDERSWELL_DATA_DIR="$data" "$work/underswell" console release "$work/console" "$digest" ||
    stop "the console of this release failed its check or could not be placed (see the line above); nothing was installed"
fi
[ -e "$rel" ] || mv "$work" "$rel"
if [ -e "$bin/underswell" ] || [ -L "$bin/underswell" ]; then
  # Ours is a link to releases/VERSION/underswell, in whatever folder, or a program that names its own code.
  # What is neither a link nor a regular file is never opened.
  ours=no
  if [ -L "$bin/underswell" ]; then
    target="$(readlink "$bin/underswell")"
    dir="${target%/*}"
    above="${dir%/*}"
    if [ "${target##*/}" = underswell ] && [ "${above##*/}" = releases ] &&
      printf '%s\n' "${dir##*/}" | grep -qE '^v[0-9]+[.][0-9]+[.][0-9]+(-[a-z0-9.]+)?$'; then ours=yes; fi
  elif [ -f "$bin/underswell" ] && grep -q -a 'underswell/internal/installcli' "$bin/underswell" 2> /dev/null; then
    ours=yes
  fi
  [ "$ours" = yes ] || stop "$bin/underswell was not put there by Underswell and was not changed; $version is placed in $rel. Move that file away and run this again, or set UNDERSWELL_BIN_DIR to another folder"
  echo "placed: $rel ($version, SHA-256 $got); $bin/underswell was not changed"
  echo "next: underswell upgrade $version"
  exit 0
fi
mkdir -p "$bin"
ln -s "$rel/underswell" "$bin/underswell"
echo "installed: $bin/underswell ($version, SHA-256 $got)"
case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo "next: add $bin to your PATH: open a new terminal, or run: export PATH=$bin:"'$PATH' ;;
esac
echo "next: underswell up"
