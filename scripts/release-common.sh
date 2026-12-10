#!/bin/sh

# Les scripts appelants exécutent ces opérations avec un environnement root contrôlé.
release_repository=alexandrebouttierdev/supportaps

prepare_release() {
  release_version=$1
  case "$(uname -m)" in
    x86_64) release_arch=amd64 ;;
    aarch64|arm64) release_arch=arm64 ;;
    *) echo "Architecture non prise en charge." >&2; exit 1 ;;
  esac
  printf '%s\n' "$release_version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'
  for command in curl cosign sha256sum install systemctl; do
    command -v "$command" >/dev/null || { echo "Outil requis : $command" >&2; exit 1; }
  done
  release_binary="supportops-linux-$release_arch"
  release_work=$(mktemp -d)
  trap 'rm -rf "$release_work"' EXIT
  release_url="https://github.com/$release_repository/releases/download/$release_version"
  for artifact in "$release_binary" supportops.service SHA256SUMS SHA256SUMS.sigstore.json; do
    curl -fsSL --retry 2 --proto '=https' --tlsv1.2 "$release_url/$artifact" -o "$release_work/$artifact"
  done
  cosign verify-blob --bundle "$release_work/SHA256SUMS.sigstore.json" \
    --certificate-identity "https://github.com/$release_repository/.github/workflows/release.yml@refs/tags/$release_version" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    "$release_work/SHA256SUMS"
  (
    cd "$release_work"
    for artifact in "$release_binary" supportops.service; do
      awk -v file="$artifact" '$2 == file && length($1)==64 {print; matches++} END {exit(matches!=1)}' SHA256SUMS > asset.sum
      sha256sum -c asset.sum
    done
  )
}

require_root() {
  [ "$(id -u)" -eq 0 ] || { echo "Exécuter ce script avec les privilèges root." >&2; exit 1; }
}

wait_ready() {
  attempt=0
  until /usr/local/bin/supportops healthcheck; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 20 ] || return 1
    sleep 1
  done
}
