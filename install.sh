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

# GitHub only. Refuse other protocols, redirects away from HTTPS, and downloads
# larger than 64 MiB (same cap as the editor extension installer).
gh_curl() {
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --max-time 120 --max-filesize 67108864 "$@"
}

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
  gh_curl "https://api.github.com/repos/${REPO}/releases?per_page=50" |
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
else
  VERSION="$(latest_cli_tag || true)"
  [ -n "$VERSION" ] || fail "could not find the latest CLI release; set ICM_VERSION to a vX.Y.Z tag"
fi
if ! printf '%s' "$VERSION" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$'; then
  fail "invalid release tag: ${VERSION} (expected vX.Y.Z)"
fi
base_url="https://github.com/${REPO}/releases/download/${VERSION}"

tmpdir="$(mktemp -d)"
cleanup() { rm -rf "$tmpdir"; }
trap cleanup EXIT HUP INT TERM

say "Downloading ${asset} from ${base_url} ..."
gh_curl -o "${tmpdir}/${asset}" "${base_url}/${asset}" || fail "failed to download ${asset}"
gh_curl -o "${tmpdir}/SHA256SUMS" "${base_url}/SHA256SUMS" || fail "failed to download SHA256SUMS"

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
