#!/bin/sh
# Builds the client for browsers into native/web/dist: a static site of
# index.html, Go's loader and the program as WebAssembly. The flags and tags
# are those of `mygo build -platform web`, which leave out what a production
# build in a browser has no use for.
set -eu
cd "$(dirname "$0")/.."
mkdir -p web/dist
GOOS=js GOARCH=wasm go build -trimpath -tags mygo_nodownload,mygo_noinspector \
	-ldflags '-s -w -X github.com/egoist/mygo.production=1' -o web/dist/app.wasm ./cmd/trizano-native
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/index.html web/dist/
