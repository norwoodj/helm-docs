#!/usr/bin/env sh

set -eu

: "${HELM_PLUGIN_DIR:?HELM_PLUGIN_DIR is not set}"

repo="https://github.com/norwoodj/helm-docs"
version="$(sed -n 's/^version:[[:space:]]*//p' "${HELM_PLUGIN_DIR}/plugin.yaml" | tr -d '"')"

case "$(uname -s)" in
  Linux) os="Linux" ;;
  Darwin) os="Darwin" ;;
  *) echo "unsupported OS: $(uname -s)" >&2; exit 1 ;;
esac

case "$(uname -m)" in
  x86_64 | amd64) arch="x86_64" ;;
  aarch64 | arm64) arch="arm64" ;;
  armv6*) arch="arm6" ;;
  armv7*) arch="arm7" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

archive="helm-docs_${version}_${os}_${arch}.tar.gz"
url="${repo}/releases/download/v${version}"

download() {
  if command -v curl >/dev/null 2>&1; then
    curl -sSfL -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1"
  else
    echo "curl or wget is required" >&2
    exit 1
  fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "${tmp:?}"' EXIT

echo "Downloading ${url}/${archive}"
download "${url}/${archive}" "${tmp}/${archive}"
checksums="${HELM_PLUGIN_DIR}/checksums.txt"
if [ ! -f "$checksums" ]; then
  # Git installations do not include the packaged release manifest.
  checksums="${tmp}/checksums.txt"
  download "${url}/checksums.txt" "$checksums"
fi

expected="$(awk -v f="${archive}" '$2 == f { print $1 }' "$checksums")"
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "${tmp}/${archive}" | awk '{ print $1 }')"
else
  actual="$(shasum -a 256 "${tmp}/${archive}" | awk '{ print $1 }')"
fi
if [ -z "${expected}" ] || [ "${expected}" != "${actual}" ]; then
  echo "checksum mismatch for ${archive}" >&2
  exit 1
fi

mkdir -p "${HELM_PLUGIN_DIR}/bin"
tar -xzf "${tmp}/${archive}" -C "${tmp}" helm-docs
mv "${tmp}/helm-docs" "${HELM_PLUGIN_DIR}/bin/helm-docs"
chmod +x "${HELM_PLUGIN_DIR}/bin/helm-docs"
echo "Installed helm-docs ${version} to ${HELM_PLUGIN_DIR}/bin"
