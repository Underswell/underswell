# Offline module seed: the one stage of this image with a Go proxy. It downloads the modules of
# the go.mod and go.sum of the commit the image is built from (scripts/build-images.sh copies the
# pair into the build context) and checks them offline. Nothing of this stage runs in a
# container; the image only copies its result.
FROM golang@sha256:dc0963f32053e4bc451d24d87e3892d42d01021b61f093e98eb95c0352bb84b0 AS go-modules
WORKDIR /seed
COPY go.mod go.sum ./
RUN GOTOOLCHAIN=local GOWORK=off GOENV=off GOPATH=/seed/gopath GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org go mod download \
 && GOTOOLCHAIN=local GOWORK=off GOENV=off GOPATH=/seed/gopath GOPROXY=off go mod verify

# Tool sandbox of step 1 ("Images"): the official Go 1.27.3 toolchain image (Debian bookworm), pinned by
# digest, plus git, the tool server and the two S2 drivers. No CLI, no credentials, no network tools:
# the ones the base image ships are removed below (the list before and after is in
# docs/findings/2026-11-09-c1-sandbox.md). UID 10002, group 10100.
#
# Base: golang:1.27.3-bookworm, digest read from `docker image inspect` after
# `docker pull golang:1.27.3-bookworm` on 2026-11-09.
FROM golang@sha256:dc0963f32053e4bc451d24d87e3892d42d01021b61f093e98eb95c0352bb84b0

USER root
# curl, wget, openssh-client (ssh, scp, sftp) and openssl are the network clients of the
# base image. libcurl stays: git links against it, and it is a library, not a client.
RUN apt-get purge -y curl wget openssh-client openssl \
 && rm -rf /var/lib/apt/lists/* \
 && git --version && go version

COPY --chmod=0755 uw-toolserver /usr/local/bin/uw-toolserver
# The two trusted drivers of S2: the source and read containers run them by these paths; nothing
# calls them until the owner approves this image's digest by name.
COPY --chmod=0755 uw-source /usr/local/bin/uw-source
COPY --chmod=0755 uw-target-read /usr/local/bin/uw-target-read
# The project writer: the engine's one-shot landing container runs it by this path; nothing calls
# it until the owner approves this image's digest by name.
COPY --chmod=0755 uw-land /usr/local/bin/uw-land
# The exporter and the test observer of the Go TDD tasks, each run by its path.
COPY --chmod=0755 uw-export /usr/local/bin/uw-export
COPY --chmod=0755 uw-test-observer /usr/local/bin/uw-test-observer
# The offline module seed. It is outside /tmp on purpose: the sandbox and the verifier mount an
# empty tmpfs over /tmp, so a seed there would be hidden. It reaches the module cache
# (GOPATH=/tmp/gopath) only by a copy at container start, which no code does yet.
COPY --from=go-modules /seed/gopath/pkg/mod/ /opt/uw/modseed/pkg/mod/
USER 10002:10100
WORKDIR /work
ENTRYPOINT ["/usr/local/bin/uw-toolserver"]
