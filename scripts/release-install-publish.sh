#!/usr/bin/env bash
# release-install-publish.sh: the publication of a release of the simple installation. It is
# the OWNER's own hands: no agent of Underswell and no other program runs it with its flag.
#   scripts/release-install-publish.sh DIST                    prints the commands, runs nothing, exits 1
#   scripts/release-install-publish.sh DIST --owner-publishes  runs them, one by one
# DIST is what scripts/release-install.sh wrote; both forms check it against its SHA256SUMS.
# The commands: one docker push per image of this repository (PostgreSQL is not pushed), one
# read of each pushed image by its digest, and one gh release create when URL is a GitHub
# release address. The sign-ins (docker login, gh auth login) are the owner's, not this script's.
set -euo pipefail
stop() { echo "STOP: $*"; exit 1; }
dist=${1:-}; flag=${2:-}
[ "$#" -ge 1 ] && [ "$#" -le 2 ] && [ -d "$dist" ] || stop "usage: release-install-publish.sh DIST [--owner-publishes]"
[ -z "$flag" ] || [ "$flag" = --owner-publishes ] || stop "usage: release-install-publish.sh DIST [--owner-publishes]"
[[ "$dist" =~ ^[A-Za-z0-9._/-]+$ ]] || stop "DIST is not a plain path: $dist"
files=(underswell-linux-amd64 install.sh images.txt release.txt)
# a release of before Windows has neither install-windows.ps1 nor a line for it
if [ -e "$dist/install-windows.ps1" ] || grep -qsE '[ *]install-windows\.ps1$' "$dist/SHA256SUMS"; then
  files=(underswell-linux-amd64 install.sh install-windows.ps1 images.txt release.txt)
fi
# A release built with a console names its digest and lists its archive, both or neither.
digest=$(grep -sE '^CONSOLE=' "$dist/release.txt") || [ $? = 1 ] || [ ! -e "$dist/release.txt" ] || stop "$dist/release.txt cannot be read: nothing is published"
if [ -n "$digest" ] || [ -e "$dist/console.tar.gz" ] || grep -qsE '[ *]console\.tar\.gz$' "$dist/SHA256SUMS"; then
  files+=(console.tar.gz)
fi
# A release built for arm64 too has its command and its list, both or neither.
lists=("$dist/images.txt")
if [ -e "$dist/underswell-linux-arm64" ] || [ -e "$dist/images-arm64.txt" ] || [ -e "$dist/install-mac.sh" ] || grep -qsE '[ *](underswell-linux-arm64|images-arm64[.]txt|install-mac[.]sh)$' "$dist/SHA256SUMS"; then
  files+=(underswell-linux-arm64 images-arm64.txt install-mac.sh)
  lists+=("$dist/images-arm64.txt")
fi
for f in "${files[@]}" SHA256SUMS; do
  [ -f "$dist/$f" ] || stop "$dist/$f is missing: run scripts/release-install.sh first"
done
(cd "$dist" && sha256sum --quiet --strict -c SHA256SUMS) || stop "$dist does not match its SHA256SUMS: nothing is published"
for f in "${files[@]}"; do
  # install.sh reads the name as a regular expression: none that it would find twice is let through
  named=$(grep -cE "[ *]$f\$" "$dist/SHA256SUMS" || true)
  # and the name is one whole word: in that expression its dots would match any byte
  hash=$(awk -v f="$f" 'substr($0, 65) == "  " f { print substr($0, 1, 64) }' "$dist/SHA256SUMS")
  [ "$named" = 1 ] && [[ "$hash" =~ ^[0-9a-f]{64}$ ]] ||
    stop "$dist/SHA256SUMS has no line for $f, or not exactly one as install.sh reads it (64 hex, two spaces, the name): nothing is published"
done
[[ " ${files[*]} " != *" console.tar.gz "* ]] || [[ "$digest" =~ ^CONSOLE=sha256:[0-9a-f]{64}$ ]] ||
  stop "$dist/release.txt and SHA256SUMS do not agree about the console: nothing is published"
value() { grep -E "^$1=" "$dist/release.txt" | cut -d= -f2-; }
version=$(value VERSION); url=$(value URL); commit=$(value COMMIT)
commands=()
for list in "${lists[@]}"; do
  [ "$(cut -d' ' -f1 "$list")" = "$(cut -d' ' -f1 "$dist/images.txt")" ] || stop "$list and images.txt do not name the same images: nothing is published"
  while read -r name ref tag; do
    [ "$tag" = - ] && continue
    commands+=("docker push $tag" "docker buildx imagetools inspect $ref")
  done < "$list"
done
[[ " ${files[*]} " != *" install-mac.sh "* ]] || grep -q -F -- ":-$url}" "$dist/install-mac.sh" ||
  stop "$dist/install-mac.sh does not download from $url: nothing is published"
# a version with a suffix is a prerelease: else GitHub would name it its latest, which the notice and underswell upgrade ask
pre=""
[[ "$version" =~ ^v[0-9]+[.][0-9]+[.][0-9]+$ ]] || pre=" --prerelease"
if [[ "$url" =~ ^https://github.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/releases/download/ ]]; then
  target=""
  [ "$commit" = unknown ] || target=" --target $commit"
  commands+=("gh release create $version ${files[*]/#/$dist/} $dist/SHA256SUMS --repo ${BASH_REMATCH[1]} --title $version --notes-file $dist/release.txt$target$pre")
else
  echo "URL is not a GitHub release address ($url): the files of $dist are to be placed there by hand"
fi
if [ "$flag" != --owner-publishes ]; then
  echo "The publication is the owner's own. Nothing was run. The commands, in order:"
  for c in "${commands[@]}"; do echo "  $c"; done
  echo "To run them yourself: scripts/release-install-publish.sh $dist --owner-publishes"
  exit 1
fi
for c in "${commands[@]}"; do
  echo "+ $c"
  $c
done
echo "published $version"
