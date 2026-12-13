// Derived from github.com/Licoy/huncrow (internal/app/languages.go, v0.6.0, commit 9d6b5c0),
// licensed AGPL-3.0. Modified for Trizano, 2026-12-09: ported to the editor
// package's language table, defensive checks removed.

package editor

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

const (
	// astroFrontmatterState marks a line inside Astro's frontmatter fence.
	// The low bits hold the TypeScript tokenizer's state.
	astroFrontmatterState = uint64(1) << 63
	// astroStartedState marks that the first line was read, so a later line
	// of dashes does not open frontmatter again. MyGo's markup tokenizer
	// state uses bits 0-55, leaving both bits free.
	astroStartedState = uint64(1) << 62
)

// astroLanguage is Astro: MyGo does not list it, so its markup is
// highlighted with MyGo's Svelte tokenizer, which already handles HTML,
// {...} expressions, <script> and <style>.
func astroLanguage() *editor.Language {
	svelte := editor.LanguageFor("component.svelte")
	typescript := editor.LanguageFor("component.ts")
	return &editor.Language{
		Name:           "Astro",
		Extensions:     []string{".astro"},
		BlockComment:   [2]string{"<!--", "-->"},
		Brackets:       svelte.Brackets,
		AutoClose:      svelte.AutoClose,
		IncreaseIndent: svelte.IncreaseIndent,
		DecreaseIndent: svelte.DecreaseIndent,
		WordChars:      svelte.WordChars,
		TabSize:        svelte.TabSize,
		Tokenizer:      astroTokenizer{markup: svelte.Tokenizer, typescript: typescript.Tokenizer},
	}
}

// astroTokenizer reads Astro files: the frontmatter between the opening
// and closing --- lines is TypeScript, and the rest is Svelte-like markup.
type astroTokenizer struct {
	markup     editor.Tokenizer
	typescript editor.Tokenizer
}

func (t astroTokenizer) Tokenize(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
	if state&astroFrontmatterState != 0 {
		if astroFence(line) {
			return append(tokens, editor.Token{End: len(line), Kind: editor.TokenMeta}), astroStartedState
		}
		tokens, inner := t.typescript.Tokenize(line, state&^astroFrontmatterState, tokens)
		return tokens, astroFrontmatterState | inner
	}
	if state&astroStartedState == 0 && astroFence(line) {
		return append(tokens, editor.Token{End: len(line), Kind: editor.TokenMeta}), astroFrontmatterState
	}
	tokens, inner := t.markup.Tokenize(line, state&^astroStartedState, tokens)
	return tokens, astroStartedState | inner
}

// astroFence reports whether line is a frontmatter fence.
func astroFence(line string) bool {
	return strings.TrimSpace(line) == "---"
}
