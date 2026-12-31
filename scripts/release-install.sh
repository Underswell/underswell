#!/usr/bin/env bash
# release-install.sh: the release build of the simple installation. Run from a clean
# checkout, as the normal user:
#   scripts/release-install.sh VERSION REGISTRY URL [CONSOLE]
# CONSOLE is the built folder of the console: the release then holds console.tar.gz, its line in SHA256SUMS and the
# console's digest in release.txt. VERSION is vMAJOR.MINOR.PATCH, with an optional suffix after a dash. REGISTRY is
# where the images will be published, such as ghcr.io/OWNER. URL is where the release's files will be downloaded from,
# such as https://github.com/OWNER/REPO/releases/download/VERSION. It builds the eight images
# (scripts/build-install-images.sh) and names each by the digest the registry will answer: with the containerd image
# store an image's id is that digest. PostgreSQL comes from images/postgres.pin. The table and the version are linked
# into the host command, which is built twice and must come out with the same bytes. dist/VERSION/ then holds
# underswell-linux-amd64, install.sh, images.txt, release.txt (with the schema the command runs on and the one-step
# product's workflow digest the upgrade's drain check names), install-windows.ps1 (Windows, docs/windows.md) and
# SHA256SUMS. images.txt lists the table only: the release carries no profile image, the toolchains come on use. It
# pushes and publishes NOTHING: the publication is the owner's own hands, with scripts/release-install-publish.sh. A
# STOP prints its reason and exits 1.
set -euo pipefail
stop() { echo "STOP: $*"; exit 1; }
[ "$#" = 3 ] || [ "$#" = 4 ] || stop "usage: release-install.sh VERSION REGISTRY URL [CONSOLE]"
version=$1; registry=$2; url=$3; console=${4:-}
[ -z "$console" ] || console=$(cd "$console" && pwd) || stop "CONSOLE is not a folder: ${4:-}"
[[ "$version" =~ ^v[0-9]+[.][0-9]+[.][0-9]+(-[a-z0-9.]+)?$ ]] || stop "VERSION is not vMAJOR.MINOR.PATCH: $version"
[[ "$registry" =~ ^[a-z0-9][a-z0-9.:/-]*[a-z0-9]$ ]] || stop "REGISTRY is not a registry path: $registry"
[[ "$url" =~ ^(https://|file:///)[A-Za-z0-9._/:-]+$ ]] || stop "URL is not a plain https address: $url"
# Only the path says a version, never the server's name; a "." or ".." step would name another folder than it reads.
path=${url#*://}
[[ "$path" == */* ]] && path=/${path#*/} || path=/
[[ ! "$path" =~ /[.][.]?(/|$) ]] || stop "URL has a . or .. step in its path: nothing was built; give the address as it is"
last=${path%"${path##*[!/]}"}
last=${last##*/}
[[ ! "$last" =~ ^v[0-9]+[.][0-9]+[.][0-9]+(-[a-z0-9.]+)?$ || "$last" = "$version" ]] ||
  stop "URL ends in $last and the release built is $version: nothing was built; give the address of $version"
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
out=dist/$version
[ ! -e "$out" ] || stop "$out exists: a release is built once; remove it yourself to build again"
# UW_ARCH=arm64 builds the release for arm64 too (UW_BUILDER: scripts/build-install-images.sh).
case "${UW_ARCH:-}" in ""|amd64) arm= ;; arm64) arm=yes ;; *) stop "UW_ARCH is amd64 or arm64: $UW_ARCH" ;; esac
export UW_VERSION=$version
[ -z "$arm" ] || UW_ARCH=arm64 bash scripts/build-install-images.sh
UW_ARCH= bash scripts/build-install-images.sh
mkdir -p "$out"
list() { # list <file> <tag suffix> <architecture>
table=""
for name in uw-net postgres uw-app uw-sandbox uw-proxy-codex uw-proxy-claude uw-identity-base uw-core uw-proxy-deps; do
  if [ "$name" = postgres ]; then
    ref=$(grep -E '^IMAGE=' images/postgres.pin | cut -d= -f2)
    tag=-
  else
    id=$(docker image inspect --format '{{.Id}}' "$name:install$2")
    tag=$registry/$name:$version$2
    [ -z "$arm" ] || [ "$(docker image inspect --format '{{.Architecture}}' "$name:install$2")" = "$3" ] || stop "$name:install$2 is not an image for $3"
    ref=$registry/$name@$id
    docker tag "$name:install$2" "$tag"
    [ "$(docker image inspect --format '{{.Id}}' "$ref")" = "$id" ] || stop "the daemon does not name $name by its digest: its containerd image store is needed"
  fi
  [[ "$ref" =~ ^[a-z0-9][a-z0-9.:/-]*@sha256:[0-9a-f]{64}$ ]] || stop "$name is not name@sha256:digest: $ref"
  table="$table $ref"
  echo "$name $ref $tag" >> "$out/$1"
done
table=${table# }
}
[ -z "$arm" ] || { list images-arm64.txt -arm64 arm64; arm_table=$table; }
list images.txt "" amd64
build() { # build <file> [table] [architecture]
  local table=${2:-$table}
  CGO_ENABLED=0 GOOS=linux GOARCH=${3:-amd64} go build -trimpath -buildvcs=false -ldflags "-buildid= -X 'underswell/internal/installcli.released=$table' -X underswell/internal/installcli.version=$version" -o "$1" ./internal/installcli/cmd/underswell-install
}
build "$out/underswell-linux-amd64"
build "$out/again"
cmp -s "$out/underswell-linux-amd64" "$out/again" || stop "the host command did not build to the same bytes twice"
rm "$out/again"
if [ -n "$arm" ]; then # it cannot run here: its table and version are read from its bytes
  arm_command=$out/underswell-linux-arm64
  build "$arm_command" "$arm_table" arm64
  build "$out/again" "$arm_table" arm64
  cmp -s "$arm_command" "$out/again" || stop "the arm64 command did not build to the same bytes twice"
  rm "$out/again"
  for word in "$version" $arm_table; do
    grep -a -q -F -- "$word" "$arm_command" || stop "the arm64 command lacks $word"
  done
fi
said=$("$out/underswell-linux-amd64" version)
[ "$(echo "$said" | head -n 1)" = "underswell $version" ] || stop "the host command does not name the release: $said"
for ref in $table; do
  echo "$said" | grep -q -F " $ref" || stop "the host command's table lacks $ref"
done
schema=$(echo "$said" | sed -n 's/^schema \([0-9][0-9]*\)$/\1/p')
[ -n "$schema" ] || stop "the host command does not name its schema: $said"
workflow=$(sed -n 's/^const OneStepWorkflow = "\([0-9a-f]\{64\}\)"$/\1/p' internal/draincheck/manifest.go)
[[ "$workflow" =~ ^[0-9a-f]{64}$ ]] || stop "internal/draincheck/manifest.go does not name the one-step product's workflow once"
digest=
if [ -n "$console" ]; then
  # A copy of our own is checked, named and archived: the folder may be built again meanwhile.
  work=$(mktemp -d)
  trap 'chmod -R u+w "$work" && rm -r "$work"' EXIT
  cp -R "$console" "$work/console"
  program() { XDG_STATE_HOME="$work/state" UNDERSWELL_DATA_DIR="$work/data" "$out/underswell-linux-amd64" console "$work/console" "$1" 2>&1; }
  # the zero digest is never the folder's: the answer names the build, and the check of that build must then pass
  checked=$(program "sha256:$(printf %064d 0)" || true)
  digest=$(echo "$checked" | sed -n 's/.*console bundle: build \(sha256:[0-9a-f]\{64\}\), want .*/\1/p')
  [ -n "$digest" ] || stop "the console in $console is not one the program takes: $checked"
  checked=$(program "$digest") || stop "the console in $console is not one the program takes: $checked"
  # names in one order, no time, owner or mode of this machine: the same folder gives the same bytes
  tar -C "$work/console" --sort=name --format=ustar --mtime=@0 --owner=0 --group=0 --numeric-owner --mode=u=rwX,go=rX --hard-dereference -cf - . |
    gzip -n > "$out/console.tar.gz"
fi
sed -e "s#@VERSION@#$version#g" -e "s#@URL@#$url#g" scripts/install.sh > "$out/install.sh"
! grep -q '@VERSION@' "$out/install.sh" || stop "install.sh was not filled"
sed -e "s#@URL@#$url#g" scripts/install-windows.ps1 > "$out/install-windows.ps1"
! grep -q '@URL@' "$out/install-windows.ps1" || stop "install-windows.ps1 was not filled"
if [ -n "$arm" ]; then
  sed -e "s#@URL@#$url#g" scripts/install-mac.sh > "$out/install-mac.sh"
  ! grep -q '@URL@' "$out/install-mac.sh" || stop "install-mac.sh was not filled"
fi
commit=$(git rev-parse --verify HEAD 2>/dev/null || echo unknown)
tree=clean
[ -z "$(git status --porcelain 2>/dev/null || echo unknown)" ] || tree=changed
{
  echo "VERSION=$version"
  echo "SCHEMA=$schema"
  echo "WORKFLOW=$workflow"
  echo "REGISTRY=$registry"
  echo "URL=$url"
  echo "COMMIT=$commit"
  echo "TREE=$tree"
  echo "OPEN=yes"
  echo "OPEN_TASKS=yes"
  echo "OPEN_NAMES=yes"
  echo "SHALLOW=yes"
  [ -z "$digest" ] || echo "CONSOLE=$digest"
} > "$out/release.txt"
(cd "$out" && sha256sum underswell-linux-amd64 install.sh install-windows.ps1 images.txt release.txt ${console:+console.tar.gz} ${arm:+underswell-linux-arm64 images-arm64.txt install-mac.sh} > SHA256SUMS)
echo "built $out (commit $commit, tree $tree):"
cat "$out/SHA256SUMS"
echo "$said"
echo "Nothing was pushed. The publication is the owner's: scripts/release-install-publish.sh $out"
