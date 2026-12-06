#!/bin/sh
# Installs tailserve from its latest GitHub release, on Linux or macOS:
#
#     curl -fsSL https://raw.githubusercontent.com/marcomontalbano/tailserve/main/install.sh | sh
#
# It downloads the archive for this machine, checks it against the release's
# checksums.txt and puts `tailserve` in ~/.local/bin, no sudo needed.
# Run it again, or run `tailserve update`, to update.
#
# TAILSERVE_INSTALL_DIR  installs somewhere else than ~/.local/bin
# TAILSERVE_VERSION      installs that version, such as 0.3.0, instead of the latest
set -eu

repository="marcomontalbano/tailserve"
releases_url="https://github.com/${repository}/releases"
install_dir="${TAILSERVE_INSTALL_DIR:-$HOME/.local/bin}"

fail() {
	echo "tailserve: $*" >&2
	exit 1
}

command -v curl >/dev/null 2>&1 || fail "curl is needed to install tailserve"
command -v tar >/dev/null 2>&1 || fail "tar is needed to install tailserve"

case "$(uname -s)" in
Linux) goos="linux" ;;
Darwin) goos="darwin" ;;
*) fail "$(uname -s) is not supported: tailserve runs on Linux and macOS" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) goarch="amd64" ;;
arm64 | aarch64) goarch="arm64" ;;
*) fail "the $(uname -m) architecture is not supported: tailserve runs on amd64 and arm64" ;;
esac
# A terminal running under Rosetta reports x86_64 on an Apple Silicon Mac, which runs the arm64 build natively.
if [ "$goos" = "darwin" ] && [ "$goarch" = "amd64" ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = "1" ]; then
	goarch="arm64"
fi

version="${TAILSERVE_VERSION:-}"
if [ -z "$version" ]; then
	# GitHub redirects releases/latest to the page of the latest tag, such as .../releases/tag/v0.3.0.
	latest_url="$(curl -fsS -o /dev/null -w '%{redirect_url}' "${releases_url}/latest")" ||
		fail "could not find the latest release at ${releases_url}/latest"
	version="${latest_url##*/}"
fi
version="${version#v}"

archive="tailserve_${version}_${goos}_${goarch}.tar.gz"
download_url="${releases_url}/download/v${version}"

temporary_dir="$(mktemp -d)"
trap 'rm -rf "$temporary_dir"' EXIT INT TERM

echo "Downloading tailserve ${version} for ${goos}/${goarch}..."
curl -fsSL -o "${temporary_dir}/${archive}" "${download_url}/${archive}" ||
	fail "could not download ${download_url}/${archive}"
curl -fsSL -o "${temporary_dir}/checksums.txt" "${download_url}/checksums.txt" ||
	fail "could not download ${download_url}/checksums.txt"

expected_checksum="$(awk -v name="$archive" '$2 == name { print $1 }' "${temporary_dir}/checksums.txt")"
[ -n "$expected_checksum" ] || fail "checksums.txt has no entry for ${archive}"
if command -v sha256sum >/dev/null 2>&1; then
	actual_checksum="$(sha256sum "${temporary_dir}/${archive}" | awk '{ print $1 }')"
else
	actual_checksum="$(shasum -a 256 "${temporary_dir}/${archive}" | awk '{ print $1 }')"
fi
[ "$actual_checksum" = "$expected_checksum" ] ||
	fail "the checksum of ${archive} does not match checksums.txt: the download is corrupted, try again"

tar -xzf "${temporary_dir}/${archive}" -C "$temporary_dir" tailserve
mkdir -p "$install_dir"
# Moving the new file over the old one replaces a running tailserve safely: it keeps running the old file.
cp "${temporary_dir}/tailserve" "${install_dir}/.tailserve.new"
chmod 755 "${install_dir}/.tailserve.new"
mv -f "${install_dir}/.tailserve.new" "${install_dir}/tailserve"

echo "Installed tailserve ${version} in ${install_dir}/tailserve"

if ! command -v lsof >/dev/null 2>&1; then
	echo
	echo "tailserve finds your dev servers with lsof, which is not installed. Install it with your package manager:"
	echo "    sudo apt install lsof    # Debian, Ubuntu"
	echo "    sudo dnf install lsof    # Fedora, RHEL"
fi

case ":${PATH}:" in
*":${install_dir}:"*) ;;
*)
	echo
	echo "${install_dir} is not on your PATH. Add this line to your shell's startup file, such as ~/.bashrc or ~/.zshrc, then open a new terminal:"
	echo "    export PATH=\"\$PATH:${install_dir}\""
	;;
esac
