#!/bin/sh
# Puts in place the third-party files the desktop program embeds and the
# repository leaves out, copied from the web client's node_modules (install
# them first): the Word document page's libraries (web/embed). Build.sh runs
# it too, for the browser build's copies.
set -eu
cd "$(dirname "$0")/.."
docx=$(cd ../web/node_modules/docx-preview && pwd -P)
cp "$docx/dist/docx-preview.min.js" "$docx/../jszip/dist/jszip.min.js" web/embed/vendor/
