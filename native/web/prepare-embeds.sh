#!/bin/sh
# Puts in place the third-party files the desktop program embeds and the
# repository leaves out, copied from the web client's node_modules (install
# them first): MathJax's build from web/mathjax, which the child process that
# typesets formulas loads (desktop/mermaid_other.go), and the Word document
# page's libraries (web/embed). Diagrams need no file here: the desktop's are
# laid out by limu. Build.sh runs it too, for the browser build's copies.
set -eu
cd "$(dirname "$0")/.."
mkdir -p desktop/mermaid/vendor
cp web/mathjax/tex-svg.js desktop/mermaid/vendor/
docx=$(cd ../web/node_modules/docx-preview && pwd -P)
cp "$docx/dist/docx-preview.min.js" "$docx/../jszip/dist/jszip.min.js" web/embed/vendor/
