# MathJax

`tex-svg.js` is `es5/tex-svg.js` of the `mathjax` npm package, version 3.2.2
(https://registry.npmjs.org/mathjax/-/mathjax-3.2.2.tgz), unchanged: the TeX
input and the SVG output in one file, with the MathJax TeX fonts' glyphs as
paths. `LICENSE` is the package's: Apache-2.0.

`web/build.sh` copies it beside the browser build and into the desktop's
typesetting child (see app/markdown/math.go), which load it as the first
formula asks for it.
