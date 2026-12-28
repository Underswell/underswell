# The general base image of the open mode: Debian, git, curl, the CA roots, the common build tools and the Underswell
# binaries of uw-core; nothing of one language. socat carries the published port to a server that listens on the
# container's own localhost only.
ARG UW_CORE
FROM ${UW_CORE} AS uw
FROM debian:12-slim@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc
RUN apt-get update && apt-get install -y --no-install-recommends git curl ca-certificates build-essential unzip xz-utils socat sudo iproute2 openssh-client && rm -rf /var/lib/apt/lists/*
# The user for what will not run as root; it owns /project, and git takes the folder from either of the two.
RUN useradd --create-home --uid 1000 --shell /bin/bash dev && echo 'dev ALL=(ALL) NOPASSWD:ALL' >/etc/sudoers.d/dev && git config --system safe.directory '*'
# A project on another machine (--on) has its key and its "ssh win" in a volume there; without one this reads nothing.
RUN echo 'Include /uw/on/config' >/etc/ssh/ssh_config.d/uw-on.conf
COPY --from=uw /usr/local/bin/ /usr/local/bin/
RUN mkdir -p /project /uw/log && chown dev:dev /project /uw && chmod 1777 /uw/log
WORKDIR /project
