# The core image uw-core of the dynamic sandbox: debian:12-slim (sh, GNU tar, chown, glibc), a static local-only git
# instead of Debian's, the dashed git links, the empty templates directory, the nine Underswell static binaries and
# the link trees a composed image copies. No toolchain, no compiler, no package manager, no credential.
# scripts/build-images.sh builds it; its Id is approved by the owner at an image sitting, and composing copies from it
# by that Id only.
#
# Stage git: git's release tarball from kernel.org, checked against the SHA256 of images/uw-core/git.pin before it is
# unpacked, built with musl on alpine:3 as one static binary without curl, openssl, expat, perl, python, tcl, gettext,
# iconv or Rust (spike change 1: 4.58 MB). Base: alpine:3 by the digest the spike pulled on 2026-12-14.
FROM alpine@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc AS git
ARG GIT_VERSION
ARG GIT_SHA256
RUN apk add --no-cache build-base zlib-dev zlib-static curl xz linux-headers
RUN cd /tmp && curl -fsSLO https://mirrors.edge.kernel.org/pub/software/scm/git/git-${GIT_VERSION}.tar.xz && echo "${GIT_SHA256}  git-${GIT_VERSION}.tar.xz" | sha256sum -c - && tar xf git-${GIT_VERSION}.tar.xz
RUN cd /tmp/git-${GIT_VERSION} && make -j4 prefix=/usr NO_CURL=1 NO_OPENSSL=1 NO_PERL=1 NO_PYTHON=1 NO_TCLTK=1 NO_GETTEXT=1 NO_EXPAT=1 NO_ICONV=1 NO_INSTALL_HARDLINKS=1 NO_REGEX=NeedsStartEnd NO_RUST=1 CFLAGS=-O2 LDFLAGS=-static git && strip git && install -D -m 0755 git /out/git && /out/git --version
# Stage roots: Debian's CA roots at one pinned ca-certificates version, on the digest below; only the bundle is copied out (no package manager, no apt state).
FROM debian@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc AS roots
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates=20250419~deb12u2 && rm -rf /var/lib/apt/lists/*
# The image: debian:12-slim, the digest of images/app/Dockerfile and images/identity/Dockerfile.step1.
FROM debian@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc
COPY --from=git /out/git /usr/bin/git
COPY --from=roots /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --chmod=0755 uw-toolserver uw-test-observer uw-vitest-observer uw-source uw-target-read uw-land uw-export uw-prep uw-open-judge /usr/local/bin/
# The dashed links (a clone or fetch from a local path runs git-upload-pack), the templates directory git init reads,
# and the link trees: /opt/uw/links/<ecosystem>/ is copied to / of a composed image (jvm, dotnet, python, rust; Node and Go have none).
RUN mkdir -p /usr/libexec/git-core /usr/share/git-core/templates /opt/uw/links/jvm/opt/uw /opt/uw/links/dotnet/opt/uw /opt/uw/links/python/usr/bin && ln -s /usr/bin/git /usr/libexec/git-core/git-upload-pack && ln -s /usr/bin/git /usr/libexec/git-core/git-receive-pack && ln -s /usr/bin/git /usr/libexec/git-core/git-upload-archive && ln -s /opt/java/openjdk /opt/uw/links/jvm/opt/uw/jdk && ln -s /usr/share/dotnet /opt/uw/links/dotnet/opt/uw/dotnet && ln -s /usr/local/bin/python3 /opt/uw/links/python/usr/bin/python3 && git --version
RUN mkdir -p /opt/uw/links/rust/opt/uw && ln -s /usr/local/rustup/toolchains/1.98.1-$(uname -m)-unknown-linux-gnu /opt/uw/links/rust/opt/uw/rust
# The start step module-seed copies /opt/uw/modseed: empty here, for the products that run on this image itself.
RUN mkdir -p /opt/uw/modseed
ENTRYPOINT ["/usr/local/bin/uw-toolserver"]
USER 10002:10100
WORKDIR /work
