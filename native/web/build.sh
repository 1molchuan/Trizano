#!/bin/sh
# Builds the client for browsers into native/web/dist: a static site of
# index.html, Go's loader and the program as WebAssembly. The flags and tags
# are those of `mygo build -platform web`, which leave out what a production
# build in a browser has no use for.
#
# With --parity it builds for the parity bench (web/parity) instead: with
# MyGo's automation, which the inspector's tag would leave out.
set -eu
cd "$(dirname "$0")/.."
tags=mygo_nodownload,mygo_noinspector
if [ "${1-}" = --parity ]; then
	tags=mygo_nodownload,parity
fi
# What the desktop program embeds, in place (prepare-embeds.sh), then the
# browser build's own copies of it.
web/prepare-embeds.sh
# mermaid's build, and MathJax's for formulas, kept in web/mathjax (it is not
# among the web client's dependencies): the page loads each as the first
# diagram or formula asks for it (app/markdown/mermaid_js.go, math_js.go).
mermaid=../web/node_modules/mermaid/dist/mermaid.min.js
mkdir -p web/dist/vendor
cp "$mermaid" web/mathjax/tex-svg.js web/dist/vendor/
# The Word document page's libraries: the hub serves them beside the browser
# build.
mkdir -p web/dist/embed/vendor
cp web/embed/docx.html web/dist/embed/
cp web/embed/vendor/docx-preview.min.js web/embed/vendor/jszip.min.js web/dist/embed/vendor/
GOOS=js GOARCH=wasm go build -trimpath -tags "$tags" \
	-ldflags '-s -w -X github.com/egoist/mygo.production=1' -o web/dist/app.wasm ./cmd/trizano-native
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/index.html web/dist/
# The terminals' xterm.js, and the web client's symbols font its page loads.
mkdir -p web/dist/fonts
cp -r web/xterm web/dist/
cp ../web/public/fonts/SymbolsNerdFontMono-Regular.woff2 ../web/public/fonts/LICENSE-NerdFontsSymbols.txt web/dist/fonts/
