# The application image of the simple installation: the server, which is PID 1 in the composition, with uw-setup,
# uw-auth and uw-deliver, git, getent and the docker client the engine uses on the mounted rootless socket; uw-migrate
# and uw-drain-check, which underswell upgrade runs in a one-shot container. No compiler, no shell tool beyond the base
# image's, no credential. It runs as uid 0, which a rootless daemon maps to the account that runs it (recorded limit 2).
#
# Base: debian:12-slim, the digest of images/identity/Dockerfile.step1.
FROM debian@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc
ARG DOCKER_SHA256
RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates && rm -rf /var/lib/apt/lists/*
# uid 0 keeps the base image's name: uw-setup runs with its container profile, which does not
# ask the account's name. The home and the server's paths are the reference host's. The mount
# points of the secrets volume and the backups volume, private to uid 0.
RUN install -d -m 0700 /srv/underswell /srv/underswell/.config /srv/underswell/.config/underswell /srv/underswell/.config/underswell/secrets-production /srv/underswell/landing-backups
# The docker client is the one scripts/fetch-docker-cli.sh verified against
# images/docker-cli.pin; the build checks it again. Nothing comes from the building machine.
COPY --from=docker-cli --chmod=0755 docker /usr/local/bin/docker
RUN echo "${DOCKER_SHA256}  /usr/local/bin/docker" | sha256sum -c -
COPY --chmod=0755 underswell uw-setup uw-auth uw-deliver uw-migrate uw-drain-check /usr/local/bin/
ENV HOME=/srv/underswell PATH=/usr/local/bin:/usr/bin:/bin DOCKER_HOST=unix:///run/docker.sock
WORKDIR /srv/underswell
