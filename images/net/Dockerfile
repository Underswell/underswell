# The forwarder image of the simple installation: one static Go binary, no shell and nothing
# else. Its container owns the network namespace the database and the application join; the
# composition gives it its two arguments, LISTEN and TARGET. UID 10005: the inside port is
# above 1024.
FROM scratch
COPY --chmod=0755 uw-fwd /uw-fwd
USER 10005:10005
ENTRYPOINT ["/uw-fwd"]
