package markdown

import (
	"sync"
	"syscall/js"
)

// mathScript is MathJax's build, beside the page (web/build.sh copies it).
const mathScript = "vendor/tex-svg.js"

// mathjax is the page's MathJax: its script, loaded once as the first
// formula asks for it.
var mathjax struct {
	sync.Mutex
	loaded bool
}

// typeset typesets a formula with the page's MathJax, the SVG of its glyphs
// as paths: no fonts to load, and nothing for it to scan the page for.
var typeset = func(tex string, display bool) (string, error) {
	mathjax.Lock()
	defer mathjax.Unlock()
	if !mathjax.loaded {
		js.Global().Set("MathJax", map[string]any{
			"startup": map[string]any{"typeset": false},
			"svg":     map[string]any{"fontCache": "none"},
			// An undefined macro is an error, as KaTeX's: MathJax would show it
			// in red as text, which a mask of glyphs cannot color.
			"tex": map[string]any{"packages": map[string]any{"[-]": []any{"noundefined"}}},
		})
		if err := loadScript(mathScript); err != nil {
			return "", err
		}
		if _, err := await(js.Global().Get("MathJax").Get("startup").Get("promise")); err != nil {
			return "", err
		}
		mathjax.loaded = true
	}
	node, err := await(js.Global().Get("MathJax").Call("tex2svgPromise", tex, map[string]any{"display": display}))
	if err != nil {
		return "", err
	}
	return node.Call("querySelector", "svg").Get("outerHTML").String(), nil
}
