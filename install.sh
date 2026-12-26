#!/bin/sh
# Install the icm binary from GitHub Releases.
# Usage: curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh
# Optional environment variables:
#   ICM_VERSION      Release tag to install, for example v1.4.0 (default: latest CLI release)
#   ICM_INSTALL_DIR  Install directory (default: $HOME/.local/bin)
set -eu

REPO="Akashdeep-Patra/icm-agent-memory"
VERSION="${ICM_VERSION:-}"
INSTALL_DIR="${ICM_INSTALL_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$*"; }
fail() { printf 'error: %s\n' "$*" >&2; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

need uname
need curl
need mktemp

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  darwin|linux) ;;
  *) fail "unsupported operating system: $os (supported: macOS, Linux)" ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) fail "unsupported architecture: $arch (supported: amd64, arm64)" ;;
esac

asset="icm-${os}-${arch}"
latest_cli_tag() {
  # The repository also publishes extension releases with extension-v tags, so
  # releases/latest can point to an extension release. Pick the newest stable
  # vX.Y.Z tag from the release list instead.
  curl -fsSL "https://api.github.com/repos/${REPO}/releases?per_page=50" |
    tr -d '\r\n' |
    grep -o '"tag_name"[[:space:]]*:[[:space:]]*"v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*"' |
    head -n 1 |
    sed -E 's/.*"([^"]+)"$/\1/'
}
if [ -n "$VERSION" ]; then
  case "$VERSION" in
    v*) ;;
    *) VERSION="v$VERSION" ;;
  esac
  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
else
  VERSION="$(latest_cli_tag || true)"
  [ -n "$VERSION" ] || fail "could not find the latest CLI release; set ICM_VERSION to a vX.Y.Z tag"
  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
fi

tmpdir="$(mktemp -d)"
cleanup() { rm -rf "$tmpdir"; }
trap cleanup EXIT HUP INT TERM

say "Downloading ${asset} from ${base_url} ..."
curl -fsSL -o "${tmpdir}/${asset}" "${base_url}/${asset}" || fail "failed to download ${asset}"
curl -fsSL -o "${tmpdir}/SHA256SUMS" "${base_url}/SHA256SUMS" || fail "failed to download SHA256SUMS"

expected="$(awk -v name="$asset" '$2 == name || $2 == "*" name { print $1; exit }' "${tmpdir}/SHA256SUMS")"
[ -n "$expected" ] || fail "checksum for ${asset} not found in SHA256SUMS"

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "${tmpdir}/${asset}" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "${tmpdir}/${asset}" | awk '{ print $1 }')"
else
  fail "need sha256sum or shasum to verify the download"
fi

[ "$actual" = "$expected" ] || fail "checksum mismatch for ${asset} (expected ${expected}, got ${actual})"
say "Checksum verified."

mkdir -p "$INSTALL_DIR" || fail "cannot create install directory: ${INSTALL_DIR}"
dest="${INSTALL_DIR}/icm"
chmod +x "${tmpdir}/${asset}"
mv -f "${tmpdir}/${asset}" "$dest" || fail "cannot install to ${dest}"

say "Installed icm to ${dest}"
if [ -x "$dest" ]; then
  "$dest" version || true
fi

case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *) say "Add ${INSTALL_DIR} to your PATH to run icm from any shell." ;;
esac
