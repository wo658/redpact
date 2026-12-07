#!/bin/sh
# Installs the redpact binary from a GitHub Release.
#
#   curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh
#
# REDPACT_VERSION picks a release tag (default: edge, the newest build of
# main; `latest` is the newest stable release once there is one).
# REDPACT_INSTALL_DIR picks the folder (default: $HOME/.local/bin).
# REDPACT_DOWNLOAD_URL replaces the release download folder (mirrors, tests).
set -eu

repo="wo658/redpact"
version="${REDPACT_VERSION:-edge}"
install_dir="${REDPACT_INSTALL_DIR:-$HOME/.local/bin}"

fail() {
	echo "redpact install: $*" >&2
	exit 1
}

case "$(uname -s)" in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) fail "unsupported system $(uname -s); Redpact runs on macOS and Linux" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "unsupported processor $(uname -m)" ;;
esac

if [ "$version" = latest ]; then
	base="https://github.com/$repo/releases/latest/download"
else
	base="https://github.com/$repo/releases/download/$version"
fi
base="${REDPACT_DOWNLOAD_URL:-$base}"

command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"
if command -v sha256sum >/dev/null 2>&1; then
	sha256="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
	sha256="shasum -a 256"
else
	fail "sha256sum or shasum is required to check the download"
fi

archive="redpact_${os}_${arch}.tar.gz"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Downloading $archive ($version)"
curl -fsSL -o "$tmp/$archive" "$base/$archive" || fail "could not download $base/$archive"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || fail "could not download $base/checksums.txt"

expected="$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")"
[ -n "$expected" ] || fail "checksums.txt has no entry for $archive"
actual="$(cd "$tmp" && $sha256 "$archive" | awk '{ print $1 }')"
[ "$expected" = "$actual" ] || fail "checksum mismatch for $archive"

tar -xzf "$tmp/$archive" -C "$tmp" redpact
mkdir -p "$install_dir"
# Replace the file instead of writing into it, so a running redpact keeps working.
mv -f "$tmp/redpact" "$install_dir/redpact"
chmod 755 "$install_dir/redpact"

echo "Installed $("$install_dir/redpact" version) to $install_dir/redpact"

case ":$PATH:" in
*":$install_dir:"*) ;;
*)
	echo
	echo "$install_dir is not on your PATH. Add this line to your shell profile:"
	echo "  export PATH=\"$install_dir:\$PATH\""
	;;
esac

if ! command -v docker >/dev/null 2>&1; then
	echo
	echo "Docker was not found. Install and start it before running tests that use"
	echo "a container workspace or services."
fi

echo
echo "Next: run 'redpact open' to open the dashboard, then 'redpact connect' in the"
echo "repository you want to test."
