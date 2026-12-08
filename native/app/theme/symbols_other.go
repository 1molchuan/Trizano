//go:build !js

package theme

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// symbols is Symbols Nerd Font Mono (symbols/LICENSE-NerdFontsSymbols.txt),
// web/public/fonts' as TrueType, for the icons of prompts. A browser loads
// the page's woff2 instead (native/web/index.html).
//
//go:embed symbols/SymbolsNerdFontMono-Regular.ttf
var symbols []byte

func init() {
	if err := ui.RegisterFont(symbols, "Symbols Nerd Font Mono"); err != nil {
		panic(err)
	}
}
