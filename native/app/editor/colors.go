package editor

import (
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// CodeTheme follows the palette and editor settings.
func CodeTheme(set *settings.Settings, language string) *editor.Theme {
	vs, dark := vars()
	brackets := hasBrackets(syntaxOf(language))
	th := colors(vs, dark, language == "plaintext", brackets, set.FileColors(language))
	if brackets && !set.EditorBracketColors.For(language) {
		for _, kind := range bracketKinds {
			th.Tokens[kind] = editor.TokenStyle{Color: th.Text}
		}
	}
	return th
}

// colors are the editor's colors of a palette, as the web's theme.ts maps
// index.css's properties onto Monaco's over Shiki's colors of code
// (theme.Editor's tokens, which follow light and dark as they paint). The
// editor mixes the tints of changed lines from Background, Added and Deleted
// as plain colors, so these are the palette's values, not its tokens: a
// memo makes them again as the palette or the appearance changes.
// Plain text is in the foreground, as Monaco shows a language Shiki does not
// color. The brackets of a language that has them colored (hasBrackets) take
// Monaco's colors by depth.
func colors(v theme.Vars, dark, plain, brackets bool, c *settings.CodeColors) *editor.Theme {
	th := *theme.Editor
	th.Text = theme.CodeText(dark)
	if plain {
		th.Text = v.Color("--foreground")
	}
	th.Background = v.Color("--background")
	th.LineNumber = v.Color("--muted-foreground")
	th.ActiveLineNumber = v.Color("--foreground")
	th.Cursor = v.Color("--foreground")
	th.ActiveLine = v.Color("--accent")
	th.Selection = v.Color("--info-surface")
	th.InactiveSelection = v.Color("--accent")
	th.Match = v.Color("--info-surface")
	th.IndentGuide = v.Color("--border")
	th.ActiveIndentGuide = v.Color("--border-strong")
	th.Error = v.Color("--destructive-foreground")
	th.Warning = v.Color("--warning-foreground")
	th.Info = v.Color("--info-foreground")
	th.Hint = v.Color("--muted-foreground")
	th.Added = v.Color("--diff-addition-foreground")
	th.Deleted = v.Color("--diff-deletion-foreground")
	// The scroll bar marks a change in Modified, where Monaco's overview
	// ruler marks the lines a change adds.
	th.Modified = th.Added
	theme.ApplyCode(&th, c)
	if brackets {
		bracketColors(&th, dark, c.Scheme)
	}
	return &th
}

// scrollbar is the editor's scroll bar in the palette's thumb color.
func scrollbar(v theme.Vars) editor.ScrollbarStyle {
	return editor.ScrollbarStyle{Thumb: v.Color("--scrollbar-thumb")}
}

// vars are the palette's properties the window shows now, and whether it
// is dark.
func vars() (theme.Vars, bool) {
	a := theme.Current()
	return theme.Derive(a.Variant.Get(), a.Custom.Get(), a.Dark.Get())
}
