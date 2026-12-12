package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"

	"github.com/1molchuan/trizano/native/app/settings"
)

// tokens are Shiki's github-light and github-dark-dimmed, which the web
// highlights code with (web/src/lib/highlight.ts), by kind of token.
var tokens = map[syntax.TokenKind]struct {
	color        s.Color
	italic, bold bool
}{
	syntax.TokenKeyword:   {color: pair("#d73a49", "#f47067")},
	syntax.TokenOperator:  {color: pair("#d73a49", "#f47067")},
	syntax.TokenType:      {color: pair("#6f42c1", "#f69d50")},
	syntax.TokenFunction:  {color: pair("#6f42c1", "#dcbdfb")},
	syntax.TokenMeta:      {color: pair("#6f42c1", "#dcbdfb")},
	syntax.TokenProperty:  {color: pair("#005cc5", "#6cb6ff")},
	syntax.TokenConstant:  {color: pair("#005cc5", "#6cb6ff")},
	syntax.TokenNumber:    {color: pair("#005cc5", "#6cb6ff")},
	syntax.TokenAttribute: {color: pair("#6f42c1", "#6cb6ff")},
	syntax.TokenString:    {color: pair("#032f62", "#96d0ff")},
	syntax.TokenEscape:    {color: pair("#005cc5", "#f47067")},
	syntax.TokenRegexp:    {color: pair("#032f62", "#96d0ff")},
	syntax.TokenComment:   {color: pair("#6a737d", "#768390")},
	syntax.TokenTag:       {color: pair("#22863a", "#8ddb8c")},
	syntax.TokenHeading:   {color: pair("#005cc5", "#6cb6ff"), bold: true},
	syntax.TokenEmphasis:  {italic: true},
	syntax.TokenStrong:    {bold: true},
	syntax.TokenLink:      {color: pair("#032f62", "#96d0ff")},
	syntax.TokenCode:      {color: pair("#005cc5", "#6cb6ff")},
	syntax.TokenInserted:  {color: pair("#22863a", "#8ddb8c")},
	syntax.TokenDeleted:   {color: pair("#b31d28", "#ff938a")},
	syntax.TokenInvalid:   {color: pair("#b31d28", "#ff938a"), italic: true},
}

// codeText is the themes' foreground.
var codeText = pair("#24292e", "#adbac7")

// Editor colors the code of editors and diff viewers as Markdown's.
var Editor = func() *editor.Theme {
	th := &editor.Theme{Text: codeText, Added: DiffAdd, Deleted: DiffDel}
	for k, t := range tokens {
		th.Tokens[k] = editor.TokenStyle{Color: t.color, Italic: t.italic, Bold: t.bold}
	}
	return th
}()

// The first kind takes the user's override. Related kinds share its
// preset color but retain their own styles (notably Markdown headings).
var tokenKinds = map[string][]syntax.TokenKind{
	"comments":   {syntax.TokenComment},
	"strings":    {syntax.TokenString, syntax.TokenRegexp, syntax.TokenLink},
	"keywords":   {syntax.TokenKeyword, syntax.TokenOperator},
	"numbers":    {syntax.TokenNumber, syntax.TokenConstant, syntax.TokenEscape},
	"types":      {syntax.TokenType, syntax.TokenTag},
	"functions":  {syntax.TokenFunction, syntax.TokenMeta},
	"variables":  {syntax.TokenVariable},
	"properties": {syntax.TokenProperty, syntax.TokenAttribute, syntax.TokenHeading, syntax.TokenCode},
}

var soft = map[string]s.Color{
	"comments":   pair("#747d76", "#93a199"),
	"strings":    pair("#426954", "#9bc5a5"),
	"keywords":   pair("#885279", "#d7a2c9"),
	"numbers":    pair("#985434", "#dfac86"),
	"types":      pair("#24696c", "#8ac8c6"),
	"functions":  pair("#465f90", "#a1bce6"),
	"variables":  pair("#424958", "#c7cedb"),
	"properties": pair("#625786", "#c0b4df"),
}

func workbenchColors(th *editor.Theme) map[string]*s.Color {
	return map[string]*s.Color{
		"editor.foreground": &th.Text, "editor.background": &th.Background,
		"editor.lineHighlightBackground": &th.ActiveLine, "editor.selectionBackground": &th.Selection,
		"editorLineNumber.foreground": &th.LineNumber, "editorLineNumber.activeForeground": &th.ActiveLineNumber,
		"editorCursor.foreground": &th.Cursor, "editor.inactiveSelectionBackground": &th.InactiveSelection,
		"editor.findMatchBackground": &th.Match, "editorIndentGuide.background1": &th.IndentGuide,
		"editorIndentGuide.activeBackground1": &th.ActiveIndentGuide,
		"editorError.foreground":              &th.Error, "editorWarning.foreground": &th.Warning, "editorInfo.foreground": &th.Info,
	}
}

func CodeColor(th *editor.Theme, key string) s.Color {
	if kinds, ok := tokenKinds[key]; ok {
		return th.TokenColor(kinds[0])
	}
	return *workbenchColors(th)[key]
}

// ApplyCode overlays the scheme and user colors before language-specific
// bracket coloring reuses the Markdown and Diff tokens.
func ApplyCode(th *editor.Theme, c *settings.CodeColors) {
	for key, dst := range workbenchColors(th) {
		if color := c.Rules[key].Color; color.IsSet() {
			*dst = color
		}
	}
	switch c.Scheme {
	case "soft":
		for key, kinds := range tokenKinds {
			for _, k := range kinds {
				th.Tokens[k].Color = soft[key]
			}
		}
	case "plain":
		for k := range th.Tokens {
			if k != int(syntax.TokenInserted) && k != int(syntax.TokenDeleted) && k != int(syntax.TokenInvalid) {
				th.Tokens[k].Color = th.Text
			}
		}
		th.Tokens[syntax.TokenComment].Color = soft["comments"]
	}
	for key, rule := range c.Rules {
		kinds, ok := tokenKinds[key]
		if !ok {
			continue
		}
		t := &th.Tokens[kinds[0]]
		if rule.Color.IsSet() {
			t.Color = rule.Color
		}
		t.Bold, t.Italic = rule.Bold, rule.Italic
	}
}

// MarkdownTheme shares the editor's token styles with fenced code.
func MarkdownTheme(size, line float32, c *settings.CodeColors) *markdown.Theme {
	code := *Editor
	code.Background = Code
	ApplyCode(&code, c)
	cc := &markdown.CodeColors{Text: code.Text}
	for k, t := range code.Tokens {
		cc.Tokens[k] = markdown.TokenStyle(t)
	}
	th := &markdown.Theme{
		FontSize:       size,
		Font:           Font,
		CodeFont:       Font,
		LineHeight:     line / size,
		CodeLineHeight: 1.5,
		Text:           s.Palette.Text,
		// Muted colors the lists' markers: li::marker is --text-secondary.
		Muted:  Subtle,
		Link:   InfoForeground,
		Strong: s.Palette.Text,
		// Browsers draw <strong> bolder than the body's 400.
		StrongWeight:        s.Bold,
		Code:                s.Palette.Text,
		CodeBackground:      InlineCode,
		CodeSize:            13.0 / size,
		InlineCodeSize:      0.9,
		BlockSpacing:        12.0 / size,
		ItemSpacing:         4.0 / size,
		ListIndent:          20.0 / size,
		QuoteBar:            s.Palette.BorderStrong,
		QuoteBarWidth:       2,
		QuoteText:           Subtle,
		Rule:                Divider,
		CodeBlockBackground: code.Background,
		CodeBlockBorder:     s.Palette.Border,
		CodeBlockRadius:     RadiusLG,
		CodeBlockPadding:    14.0 / size,
		CodeColors:          cc,
		TableBorder:         Divider,
		TableHeader:         InlineCode,
		TableCellPadding:    [2]float32{10.0 / size, 10.0 / size},
		// The web's task boxes are disabled check boxes, which browsers draw
		// gray.
		Checkbox: s.Palette.Text.Alpha(0.3),
	}
	for i, em := range [4]float32{1.25, 1.125, 1, 1} {
		th.Headings[i] = markdown.HeadingStyle{Size: em, Weight: s.Semibold, Color: s.Palette.Text, Top: 20.0 / size, Bottom: 8.0 / size}
	}
	// h5 and h6 are as the preflight leaves them: the text's size and
	// weight, the paragraphs' room around them.
	for i := 4; i < 6; i++ {
		th.Headings[i] = markdown.HeadingStyle{Size: 1, Weight: s.Regular, Color: s.Palette.Text, Top: 12.0 / size, Bottom: 12.0 / size}
	}
	return th
}

// IconButton is a button of an icon alone, as a code block's copy: size-6,
// muted, the foreground on the hover's face.
var (
	IconButton = s.Of(s.Width(24), s.Height(24), s.Radius(RadiusMD), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.64)))
)
