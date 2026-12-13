#!/usr/bin/env bash
set -euo pipefail

# Stage bundled trizano-h3 resources and invoke `mygo build` with embedweb
# and the matching server version ldflag. Extra arguments are forwarded to
# `mygo build` (e.g. -platform linux/amd64,windows/amd64).
#
# Run `make native-web` first: the in-process hub embeds the web client and
# the native client's browser build from server/hub/webui/dist, and the web
# client's node_modules must be installed for the embedded files below.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
DESKTOP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

VERSION="${VERSION:-$(sed -nE 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' "$DESKTOP_DIR/mygo.json" | head -n 1)}"
VERSION="${VERSION#v}"
MYGO_VERSION="${MYGO_VERSION:-v1.0.0-beta.10}"

ROOT_DIR="$(cd "$DESKTOP_DIR/.." && pwd)"
test -f "$ROOT_DIR/server/hub/webui/dist/native/index.html" || { echo "build.sh: run 'make native-web' first" >&2; exit 1; }
"$ROOT_DIR/native/web/prepare-embeds.sh"
"$SCRIPT_DIR/stage-resources.sh" "$VERSION"

if [[ -n "${MYGO_BIN:-}" ]]; then
  MYGO=("$MYGO_BIN")
else
  MYGO=(go run "github.com/egoist/mygo/cmd/mygo@${MYGO_VERSION}")
fi

VER_LDFLAG="-X github.com/1molchuan/trizano/server/internal/version.Version=${VERSION}"

cd "$DESKTOP_DIR"
# nsis/makensis patches the Windows installer's script before compiling it.
PATH="$SCRIPT_DIR/nsis:$PATH" \
GOFLAGS="${GOFLAGS:+${GOFLAGS} }-tags=embedweb" \
MYGO_LDFLAGS="${MYGO_LDFLAGS:+${MYGO_LDFLAGS} }${VER_LDFLAG}" \
  "${MYGO[@]}" build -version "$VERSION" "$@"
