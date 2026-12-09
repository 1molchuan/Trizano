#!/bin/sh
# Puts in place the third-party files the desktop program embeds and the
# repository leaves out, copied from the web client's node_modules (install
# them first): mermaid's build for the child process that renders diagrams
# (desktop/mermaid_other.go), with MathJax's from web/mathjax, which the same
# child typesets formulas with, and the Word document page's libraries
# (web/embed). Build.sh runs it too, for the browser build's copies.
set -eu
cd "$(dirname "$0")/.."
mermaid=../web/node_modules/mermaid/dist/mermaid.min.js
mkdir -p desktop/mermaid/vendor
cp "$mermaid" web/mathjax/tex-svg.js desktop/mermaid/vendor/
docx=$(cd ../web/node_modules/docx-preview && pwd -P)
cp "$docx/dist/docx-preview.min.js" "$docx/../jszip/dist/jszip.min.js" web/embed/vendor/
