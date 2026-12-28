# The claude identity image, built on the person's machine by underswell login claude: the
# published base and the vendor's command line, downloaded from the vendor at the pinned
# version and refused unless it has the pinned SHA-256 (images/claude-code.pin). It is
# images/identity/Dockerfile.step1 from the base on.
FROM @BASE@
ADD --checksum=sha256:@SHA256@ --chmod=0755 @URL@ /usr/local/bin/claude
RUN echo "@SHA256@  /usr/local/bin/claude" | sha256sum -c -
