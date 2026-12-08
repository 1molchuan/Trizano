package icon

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A file's Seti icon: the font and the icon theme come from
// microsoft/vscode's extensions/theme-seti (MIT License, see seti/LICENSE-seti),
// as web/src/assets/seti has them, the font as TrueType.

//go:embed seti/seti.ttf
var setiFont []byte

//go:embed seti/vs-seti-icon-theme.json
var setiThemeJSON []byte

func init() {
	if err := ui.RegisterFont(setiFont, "seti"); err != nil {
		panic(err)
	}
}

// setiToShiki maps the highlighting languages whose id in the theme's
// languageIds differs.
var setiToShiki = map[string]string{
	"ts": "typescript", "tsx": "typescriptreact", "js": "javascript", "mjs": "javascript", "cjs": "javascript", "jsx": "javascriptreact",
	"py": "python", "rs": "rust", "rb": "ruby", "cs": "csharp", "fs": "fsharp", "md": "markdown", "mdx": "markdown", "yml": "yaml",
	"sh": "shellscript", "bash": "shellscript", "zsh": "shellscript", "fish": "shellscript", "ps1": "powershell", "kt": "kotlin",
	"kts": "kotlin", "pl": "perl", "ex": "elixir", "exs": "elixir", "hs": "haskell", "clj": "clojure", "tf": "terraform", "hcl": "terraform",
	"ml": "ocaml", "ini": "properties", "viml": "properties",
}

var (
	ignoreFiles   = setOf(".gitignore", ".dockerignore", ".npmignore", ".eslintignore", ".prettierignore", ".cursorignore")
	dockerCompose = regexp.MustCompile(`^(?:docker-)?compose(?:\.[^/]+)?\.ya?ml$`)
)

type setiTable struct {
	File           string            `json:"file"`
	FileNames      map[string]string `json:"fileNames"`
	FileExtensions map[string]string `json:"fileExtensions"`
	LanguageIDs    map[string]string `json:"languageIds"`
}

type setiTheme struct {
	setiTable
	IconDefinitions map[string]struct {
		FontCharacter string `json:"fontCharacter"`
		FontColor     string `json:"fontColor"`
	} `json:"iconDefinitions"`
	Light setiTable `json:"light"`
}

var theme = sync.OnceValue(func() *setiTheme {
	t := &setiTheme{}
	if err := json.Unmarshal(setiThemeJSON, t); err != nil {
		panic(err)
	}
	return t
})

// SetiIcon is the icon of a file: its id in the theme, its glyph in the
// font, and its color (unset for the text's).
type SetiIcon struct {
	ID    string
	Glyph string
	Color s.Color
}

func setiLangOf(path, name string) string {
	switch {
	case ignoreFiles[name]:
		return "ignore"
	case dockerCompose.MatchString(name):
		return "dockercompose"
	}
	lang := LangOf(path)
	if mapped, ok := setiToShiki[lang]; ok {
		return mapped
	}
	return lang
}

// lookup is the id of a file's icon in the table, which falls back to the
// dark table's entries for what the light one lacks.
func lookup(path string, table setiTable, fallback *setiTable) string {
	get := func(m func(setiTable) map[string]string, key string) (string, bool) {
		if id, ok := m(table)[key]; ok {
			return id, true
		}
		if fallback != nil {
			id, ok := m(*fallback)[key]
			return id, ok
		}
		return "", false
	}
	name := nameOf(path)
	if id, ok := get(func(t setiTable) map[string]string { return t.FileNames }, name); ok {
		return id
	}
	for i := 0; i < len(name); i++ {
		if name[i] != '.' {
			continue
		}
		if id, ok := get(func(t setiTable) map[string]string { return t.FileExtensions }, name[i+1:]); ok {
			return id
		}
	}
	if lang := setiLangOf(path, name); lang != "" {
		if id, ok := get(func(t setiTable) map[string]string { return t.LanguageIDs }, lang); ok {
			return id
		}
	}
	return table.File
}

// SetiOf is the icon of a file under the dark theme, or the light one
// (setiIconOf).
func SetiOf(path string, light bool) SetiIcon {
	t := theme()
	id := lookup(path, t.setiTable, nil)
	if light {
		id = lookup(path, t.Light, &t.setiTable)
	}
	def := t.IconDefinitions[id]
	code, _ := strconv.ParseInt(strings.TrimPrefix(def.FontCharacter, `\`), 16, 32)
	out := SetiIcon{ID: id, Glyph: string(rune(code))}
	if def.FontColor != "" {
		out.Color = s.Hex(def.FontColor)
	}
	return out
}

// seti's text: .seti-icon is 1.45em of the text beside it, one line tall,
// centered in the box the icon's size gives it.
const setiScale = 1.45

// Seti shows a file's icon in a box DIPs square, its glyph 1.45 times the
// size of the text it stands beside, text (fileIcon): in the colors of its
// type, light and dark, or the text's where it has none.
func Seti(path string, box, text float32) ui.Element {
	dark, light := SetiOf(path, false), SetiOf(path, true)
	look := s.Of(s.Font("seti"), s.FontSize(text*setiScale), s.FixedLineHeight(text*setiScale))
	if dark.Color.IsSet() && light.Color.IsSet() {
		look = s.Of(look, s.TextColor(s.LightDark(light.Color, dark.Color)))
	}
	// The glyph is wider than the box, as the font's advance is the em: it overflows both sides alike.
	over := max(0, (text*setiScale-box)/2)
	return ui.Row().Style(s.Width(box), s.Height(box), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(dark.Glyph).Style(look, s.Margin(0, -over), s.NoShrink(true))
	})
}
