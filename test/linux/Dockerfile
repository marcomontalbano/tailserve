# A Linux machine on your tailnet that runs tailserve and serves a dev server on port 8000.
FROM tailscale/tailscale:stable
RUN apk add --no-cache lsof python3
ARG TAILSERVE_ARCHIVE
ADD ${TAILSERVE_ARCHIVE} /usr/local/bin/
COPY entrypoint.sh /entrypoint.sh
ENTRYPOINT ["/bin/sh", "/entrypoint.sh"]
