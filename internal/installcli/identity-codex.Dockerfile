# The codex identity image, built on the person's machine by underswell login codex: the
# published base and the vendor's command line, fetched and checked as scripts/fetch-codex.sh
# does it (both vendor channels, the asset's SHA-256, the npm tarball's sha512, the binary's
# SHA-256 in each), then the model catalog read offline, as in
# images/identity/Dockerfile.codex.
FROM @BASE@ AS fetch
USER 0:0
ADD --checksum=sha256:@GITHUB_ASSET_SHA256@ @GITHUB_URL@ /fetch/asset.tar.gz
ADD @NPM_URL@ /fetch/npm.tgz
RUN --network=none echo "@NPM_SHA512@  /fetch/npm.tgz" | sha512sum -c - && mkdir /fetch/gh /fetch/npm
RUN --network=none tar -xzf /fetch/asset.tar.gz -C /fetch/gh --no-same-owner -- @GITHUB_MEMBER@
RUN --network=none tar -xzf /fetch/npm.tgz -C /fetch/npm --no-same-owner -- @NPM_MEMBER@
RUN --network=none echo "@SHA256@  /fetch/gh/@GITHUB_MEMBER@" | sha256sum -c -
RUN --network=none echo "@SHA256@  /fetch/npm/@NPM_MEMBER@" | sha256sum -c -
RUN --network=none install -m 0755 /fetch/gh/@GITHUB_MEMBER@ /codex && mkdir -m 0700 /tmp/ch
RUN --network=none CODEX_HOME=/tmp/ch HOME=/tmp /codex debug models --bundled > /bundled.json
RUN --network=none uw-codex-catalog < /bundled.json > /catalog.json

FROM @BASE@
COPY --from=fetch --chmod=0755 /codex /usr/local/bin/codex
RUN echo "@SHA256@  /usr/local/bin/codex" | sha256sum -c -
COPY --from=fetch --chmod=0444 /catalog.json /etc/uw/codex-catalog.json
