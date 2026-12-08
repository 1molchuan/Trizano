#!/bin/sh
# Builds the client for browsers into native/web/dist: a static site of
# index.html, Go's loader and the program as WebAssembly.
set -eu
cd "$(dirname "$0")/.."
mkdir -p web/dist
GOOS=js GOARCH=wasm go build -tags mygo_noinspector -ldflags '-s -w' -o web/dist/app.wasm ./cmd/trizano-native
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/index.html web/dist/
