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
# mermaid's build, from the web client's node_modules: the page loads it as
# the first diagram asks for it (app/markdown/mermaid_js.go), and desktop
# builds embed it for the child that renders diagrams
# (desktop/mermaid_other.go). MathJax's, kept in web/mathjax (it is not among
# the web client's dependencies), goes the same way for formulas
# (app/markdown/math_js.go).
mermaid=../web/node_modules/mermaid/dist/mermaid.min.js
mathjax=web/mathjax/tex-svg.js
mkdir -p web/dist/vendor desktop/mermaid/vendor
cp "$mermaid" "$mathjax" web/dist/vendor/
cp "$mermaid" "$mathjax" desktop/mermaid/vendor/
# The Word document page's libraries, from the same: the desktop program embeds
# them (web/embed), and the hub serves them beside the browser build.
docx=$(cd ../web/node_modules/docx-preview && pwd -P)
mkdir -p web/dist/embed/vendor
cp "$docx/dist/docx-preview.min.js" "$docx/../jszip/dist/jszip.min.js" web/embed/vendor/
cp web/embed/docx.html web/dist/embed/
cp web/embed/vendor/docx-preview.min.js web/embed/vendor/jszip.min.js web/dist/embed/vendor/
GOOS=js GOARCH=wasm go build -trimpath -tags "$tags" \
	-ldflags '-s -w -X github.com/egoist/mygo.production=1' -o web/dist/app.wasm ./cmd/trizano-native
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/index.html web/dist/
# The terminals' xterm.js, and the web client's symbols font its page loads.
mkdir -p web/dist/fonts
cp -r web/xterm web/dist/
cp ../web/public/fonts/SymbolsNerdFontMono-Regular.woff2 ../web/public/fonts/LICENSE-NerdFontsSymbols.txt web/dist/fonts/
