#!/usr/bin/env bash
set -euo pipefail

# Build the six cross-platform trizano-h3 binaries and lay them out under
# desktop-go/resources/ for `mygo build`:
#   - resources/dist/trizano-h3_<os>_<arch>[.exe]  (shipped to every target)
#   - resources/<os>-<arch>/trizano-h3[.exe]       (shipped to that target only)

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
DESKTOP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
ROOT_DIR="$(cd "$DESKTOP_DIR/.." && pwd)"
RES_DIR="${RESOURCES_DIR:-$DESKTOP_DIR/resources}"

VERSION="${1:-${VERSION:-$(sed -nE 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' "$DESKTOP_DIR/mygo.json" | head -n 1)}}"
VERSION="${VERSION#v}"
LDFLAGS="-s -w -X github.com/1molchuan/1molchuan-code/server/internal/version.Version=${VERSION}"

TARGETS=(
  linux/amd64
  linux/arm64
  darwin/amd64
  darwin/arm64
  windows/amd64
  windows/arm64
)

rm -rf "$RES_DIR"
mkdir -p "$RES_DIR/dist"

cd "$ROOT_DIR/server"
for target in "${TARGETS[@]}"; do
  goos="${target%/*}"
  goarch="${target#*/}"
  ext=""
  if [[ "$goos" == "windows" ]]; then
    ext=".exe"
  fi
  dist_bin="$RES_DIR/dist/trizano-h3_${goos}_${goarch}${ext}"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags "$LDFLAGS" -o "$dist_bin" ./cmd/trizano-h3

  mkdir -p "$RES_DIR/${goos}-${goarch}"
  cp "$dist_bin" "$RES_DIR/${goos}-${goarch}/trizano-h3${ext}"
done
