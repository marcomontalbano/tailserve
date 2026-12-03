#!/bin/sh
# Installs the snapshot .deb in Debian and .rpm in Fedora, starts a dev server,
# and checks that tailserve finds it. Needs Docker and a snapshot in dist/:
#   HOMEBREW_TAP_TOKEN=dummy goreleaser release --snapshot --clean
set -eu
arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
check='(python3 -m http.server 8000 >/dev/null 2>&1 &) && sleep 1 && tailserve version && tailserve status --all | tee /dev/stderr | grep -q "^8000 .*python3"'

echo "== Debian (.deb)"
docker run --rm -v "$PWD/dist":/dist debian:stable-slim sh -c \
  "apt-get update -qq && apt-get install -y -qq python3 /dist/tailserve_*_linux_${arch}.deb >/dev/null && $check"

echo "== Fedora (.rpm)"
docker run --rm -v "$PWD/dist":/dist fedora:latest sh -c \
  "dnf install -y -q python3 /dist/tailserve_*_linux_${arch}.rpm >/dev/null && $check"

echo "== Both packages installed tailserve, and it found the dev server on port 8000"
