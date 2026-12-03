# Testing tailserve on Linux

Build a snapshot first, from the project folder:

```sh
HOMEBREW_TAP_TOKEN=dummy goreleaser release --snapshot --clean
```

## Packages

CI runs this on every pull request. To run it yourself, with Docker:

```sh
sh test/linux/test-packages.sh
```

It installs the `.deb` in Debian and the `.rpm` in Fedora, starts a dev server on
port 8000, and checks that `tailserve status --all` finds it.

## On your tailnet

A container that joins your tailnet, runs a dev server on port 8000 and serves it
with tailserve. Create an ephemeral auth key in the Tailscale admin console
(Settings → Keys → Generate auth key, tick *Ephemeral*), then:

```sh
cp dist/tailserve_*_linux_arm64.tar.gz test/linux/tailserve.tar.gz   # linux_amd64 on Intel
docker build --build-arg TAILSERVE_ARCHIVE=tailserve.tar.gz -t tailserve-linux-test test/linux
docker run --rm -it -e TS_AUTHKEY=tskey-auth-… tailserve-linux-test
```

Open `https://tailserve-linux-test.<your-tailnet>.ts.net:8000` from another
device. Ctrl-C stops it, and the machine leaves your tailnet by itself.
