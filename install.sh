#!/bin/sh
# Installs the o2 CLI from a GitHub release after checking its SHA-256 checksum.
# Usage: curl -fsSL https://raw.githubusercontent.com/openobserve/o2-cli/main/install.sh | sh
# Environment: VERSION (default: latest release tag), INSTALL_DIR (default: /usr/local/bin)
set -eu

REPO="openobserve/o2-cli"
VERSION="${VERSION:-latest}"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux|darwin) ;;
  *) echo "Unsupported OS: $os (download the Windows build from the releases page)" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

if [ "$VERSION" = "latest" ]; then
  VERSION=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)
  [ -n "$VERSION" ] || { echo "Could not determine the latest release" >&2; exit 1; }
fi

case "$VERSION" in
  v1.*|1.*)
    echo "${VERSION} predates checksummed archives; download o2-${os}-${arch}.tar.gz from https://github.com/${REPO}/releases/tag/${VERSION}" >&2
    exit 1 ;;
esac

archive="o2_${os}_${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/${VERSION}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading o2 ${VERSION} for ${os}/${arch}"
curl -fsSL "${base}/${archive}" -o "${tmp}/${archive}"
curl -fsSL "${base}/checksums.txt" -o "${tmp}/checksums.txt"

expected=$(awk -v f="$archive" '$2 == f {print $1}' "${tmp}/checksums.txt")
[ -n "$expected" ] || { echo "${archive} is not listed in checksums.txt" >&2; exit 1; }
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "${tmp}/${archive}" | awk '{print $1}')
else
  actual=$(shasum -a 256 "${tmp}/${archive}" | awk '{print $1}')
fi
[ "$expected" = "$actual" ] || { echo "Checksum mismatch for ${archive}" >&2; exit 1; }

tar -xzf "${tmp}/${archive}" -C "$tmp" o2
if [ -w "$INSTALL_DIR" ]; then
  install -m 0755 "${tmp}/o2" "${INSTALL_DIR}/o2"
else
  sudo install -m 0755 "${tmp}/o2" "${INSTALL_DIR}/o2"
fi
echo "Installed ${INSTALL_DIR}/o2"
"${INSTALL_DIR}/o2" --version
