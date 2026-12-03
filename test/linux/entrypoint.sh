#!/bin/sh
set -e
mkdir -p /var/run/tailscale /var/lib/tailscale
# Userspace networking needs no special container privileges; the state folder holds the HTTPS certificate.
tailscaled --tun=userspace-networking --statedir=/var/lib/tailscale >/var/log/tailscaled.log 2>&1 &
until tailscale up --authkey="$TS_AUTHKEY" --hostname=tailserve-linux-test; do sleep 1; done

python3 -m http.server 8000 >/dev/null 2>&1 &
tailserve allow --port 8000 --note "linux test"
exec tailserve start
