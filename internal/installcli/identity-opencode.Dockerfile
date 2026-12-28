# The opencode identity image, built on the person's machine by underswell login opencode: the vendor's file fetched and
# checked as scripts/fetch-opencode.sh does, then the three root-owned files.
FROM @BASE@ AS fetch
USER 0:0
ADD --checksum=sha256:@GITHUB_ASSET_SHA256@ @GITHUB_URL@ /fetch/asset.tar.gz
ADD @NPM_URL@ /fetch/npm.tgz
RUN --network=none echo "@NPM_SHA512@  /fetch/npm.tgz" | sha512sum -c - && mkdir /fetch/gh /fetch/npm
RUN --network=none tar -xzf /fetch/asset.tar.gz -C /fetch/gh --no-same-owner -- @GITHUB_MEMBER@
RUN --network=none tar -xzf /fetch/npm.tgz -C /fetch/npm --no-same-owner -- @NPM_MEMBER@
RUN --network=none echo "@SHA256@  /fetch/gh/@GITHUB_MEMBER@" | sha256sum -c -
RUN --network=none echo "@SHA256@  /fetch/npm/@NPM_MEMBER@" | sha256sum -c -
RUN --network=none install -m 0755 /fetch/gh/@GITHUB_MEMBER@ /opencode

FROM @BASE@
USER 0:0
RUN apt-get update && apt-get install -y --no-install-recommends ripgrep && rm -rf /var/lib/apt/lists/*
COPY --from=fetch --chmod=0755 /opencode /usr/local/bin/opencode
RUN --network=none echo "@SHA256@  /usr/local/bin/opencode" | sha256sum -c -
RUN --network=none install -d -m 0755 /etc/uw/opencode-xdg /etc/uw/opencode-xdg/opencode
COPY --chmod=0444 opencode.json /etc/uw/opencode.json
COPY --chmod=0444 opencode-open.json /etc/uw/opencode-open.json
COPY --chmod=0444 opencode-models.json /etc/uw/opencode-models.json
COPY --chmod=0444 opencode-gitignore /etc/uw/opencode-xdg/opencode/.gitignore
USER 10001:10100
