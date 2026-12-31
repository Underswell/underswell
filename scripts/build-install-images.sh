#!/usr/bin/env bash
# Builds the eight images of the simple installation. Runs as the normal user; needs rootless
# Docker, never sudo. scripts/build-images.sh is not changed: it builds the reference host's
# images, among them the identity images, which need the vendors' files on the building machine.
# Nothing here needs or holds a vendor's file.
#   uw-app:install   the application image (images/app): the server, uw-setup, uw-auth,
#                    uw-deliver, uw-migrate, uw-drain-check, git and the docker client of images/docker-cli.pin, fetched
#                    and checked by scripts/fetch-docker-cli.sh
#   uw-net:install   the forwarder image (images/net): uw-fwd alone
#   uw-identity-base:install   what a login builds an identity image from (images/identity/Dockerfile.base)
#   uw-proxy-claude:install, uw-proxy-codex:install   the egress proxy with each provider's
#                    allowlist (images/proxy/Dockerfile.step1 and Dockerfile.codex)
#   uw-sandbox:install   the tool sandbox (images/sandbox)
#   uw-core:install   the core image of the dynamic sandbox (images/uw-core: the static git of images/uw-core/git.pin and the
#                    nine static binaries, uw-prep among them), as scripts/build-images.sh builds uw-core:candidate
#   uw-proxy-deps:install   the proxy of a dependency preparation (images/proxy/Dockerfile.deps)
# Nothing is pushed: scripts/release-install.sh names the images by digest for a release.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
# UW_ARCH=arm64 builds the same images for arm64, tagged NAME:install-arm64, by the buildx builder UW_BUILDER.
case "${UW_ARCH:-amd64}" in
  amd64) pin=images/docker-cli.pin ;;
  arm64)
    pin=images/arm64/docker-cli.pin
    offered=$([ -z "${UW_BUILDER:-}" ] || command docker buildx inspect --bootstrap "$UW_BUILDER") || offered=
    [[ "$offered" == *linux/arm64* ]] || {
      echo "build-install-images: for arm64, UW_BUILDER must name a buildx builder that offers linux/arm64 (docker buildx create --name uw-arm64 --driver docker-container), and it does not; nothing was built" >&2
      exit 1
    }
    go() { GOARCH=arm64 command go "$@"; }
    docker() { command docker buildx build --builder "$UW_BUILDER" --platform linux/arm64 --provenance=false --load -q -t "$4-arm64" "${@:5}"; }
    ;;
  *) echo "build-install-images: UW_ARCH is amd64 or arm64, not $UW_ARCH; nothing was built" >&2; exit 1 ;;
esac
docker_version=$(grep -E '^VERSION=' "$pin" | cut -d= -f2)
docker_sha=$(grep -E '^SHA256=' "$pin" | cut -d= -f2)
bash scripts/fetch-docker-cli.sh "$pin" "build/docker-cli/$docker_version"
git_version=$(grep -E '^VERSION=' images/uw-core/git.pin | cut -d= -f2)
git_sha=$(grep -E '^SHA256=' images/uw-core/git.pin | cut -d= -f2)
if ! printf '%s' "$git_sha" | grep -Eqx '[0-9a-f]{64}'; then
  echo "build-install-images: images/uw-core/git.pin holds no SHA-256 of git $git_version; refusing to build uw-core" >&2
  exit 1
fi
# UW_VERSION, the release's name (scripts/release-install.sh), is linked into the server.
[ -z "${UW_VERSION:-}" ] || export GOFLAGS="-ldflags=-X=underswell/internal/newer.release=$UW_VERSION"
mkdir -p build/install
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/underswell ./internal/server/cmd/underswell
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-setup ./internal/setupcmd/cmd/uw-setup
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-auth ./internal/authcmd/cmd/uw-auth
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-deliver ./internal/deliver/cmd/uw-deliver
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-fwd ./internal/fwd/cmd/uw-fwd
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-migrate ./internal/migratecmd/cmd/uw-migrate
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-drain-check ./internal/draincheck/cmd/uw-drain-check
for program in uw-bridge:bridge uw-codex-catalog:codexrun uw-proxy:proxy uw-toolserver:toolserver uw-source:sourcedriver uw-target-read:sourcedriver uw-land:sourcedriver uw-export:sourcedriver; do
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "build/install/${program%%:*}" "./internal/${program##*:}/cmd/${program%%:*}"
done
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-test-observer ./products/tdd/cmd/uw-test-observer
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-vitest-observer ./products/tdd/cmd/uw-vitest-observer
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-prep ./internal/prep/cmd/uw-prep
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/install/uw-open-judge ./internal/openjudge/cmd/uw-open-judge
cp go.mod go.sum images/proxy/allowlist images/proxy/allowlist.codex build/install/
docker build -q -t uw-app:install -f images/app/Dockerfile --build-context docker-cli="build/docker-cli/$docker_version" --build-arg DOCKER_SHA256="$docker_sha" build/install
docker build -q -t uw-net:install -f images/net/Dockerfile build/install
docker build -q -t uw-identity-base:install -f images/identity/Dockerfile.base build/install
docker build -q -t uw-proxy-claude:install -f images/proxy/Dockerfile.step1 build/install
docker build -q -t uw-proxy-codex:install -f images/proxy/Dockerfile.codex build/install
docker build -q -t uw-proxy-deps:install -f images/proxy/Dockerfile.deps build/install
docker build -q -t uw-core:install -f images/uw-core/Dockerfile --build-arg GIT_VERSION="$git_version" --build-arg GIT_SHA256="$git_sha" build/install
docker build -q -t uw-sandbox:install -f images/sandbox/Dockerfile build/install
