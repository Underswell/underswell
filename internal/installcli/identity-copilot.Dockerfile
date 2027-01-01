# The copilot identity image, built on the person's machine: the vendor's program from the GitHub
# release and from npm, each checked against the pin before anything of it runs, the vendor's
# licence as it is, the unpacked cache and the two server files, all root-owned.
FROM @BASE@ AS fetch
USER 0:0
ADD --checksum=sha256:@GITHUB_ASSET_SHA256@ @GITHUB_URL@ /fetch/asset.tar.gz
ADD @NPM_URL@ /fetch/npm.tgz
RUN --network=none echo "@NPM_SHA512@  /fetch/npm.tgz" | sha512sum -c - && mkdir /fetch/gh /fetch/npm
RUN --network=none tar -xzf /fetch/asset.tar.gz -C /fetch/gh --no-same-owner -- @GITHUB_MEMBER@
RUN --network=none tar -xzf /fetch/npm.tgz -C /fetch/npm --no-same-owner -- @NPM_MEMBER@ package/LICENSE.md
RUN --network=none echo "@SHA256@  /fetch/gh/@GITHUB_MEMBER@" | sha256sum -c -
RUN --network=none echo "@SHA256@  /fetch/npm/@NPM_MEMBER@" | sha256sum -c -
RUN --network=none install -m 0755 /fetch/gh/@GITHUB_MEMBER@ /copilot && install -m 0444 /fetch/npm/package/LICENSE.md /LICENSE.md

FROM @BASE@
USER 0:0
COPY --from=fetch --chmod=0755 /copilot /usr/local/bin/copilot
RUN --network=none echo "@SHA256@  /usr/local/bin/copilot" | sha256sum -c -
RUN --network=none install -d -m 0755 /usr/share/doc/copilot
COPY --from=fetch --chmod=0444 /LICENSE.md /usr/share/doc/copilot/LICENSE.md
# The program unpacks its cache here; at run time it is root's and nobody writes it.
RUN --network=none HOME=/tmp/h COPILOT_HOME=/tmp/h/.copilot COPILOT_CACHE_HOME=/opt/copilot-cache COPILOT_AUTO_UPDATE=false copilot --version && rm -rf /tmp/h && chmod -R a-w,a+rX /opt/copilot-cache
COPY --chmod=0444 copilot-mcp.json /etc/uw/copilot-mcp.json
COPY --chmod=0444 copilot-mcp-open.json /etc/uw/copilot-mcp-open.json
USER 10001:10100
