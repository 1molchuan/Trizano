package theme

import (
	"io/fs"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"

	"github.com/1molchuan/trizano/native/app/icon"
)

// copiedFor is how long a code block's copy button shows a check, as
// the web's copyToClipboard does.
const copiedFor = 2 * time.Second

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

// Markdown shows replies as .chat-markdown does, 0.9375rem on 1.3125rem:
// Options for every view of Markdown in the timeline. MarkdownXS is it in
// text-xs, as a prompt's body.
var (
	Markdown   = &markdown.Options{Theme: mdTheme(15, 21), CodeBlock: codeBlock}
	MarkdownXS = &markdown.Options{Theme: mdTheme(12, 16), CodeBlock: codeBlock}
)

// Editor colors the code of editors and diff viewers as Markdown's.
var Editor = func() *editor.Theme {
	th := &editor.Theme{Text: codeText, Added: DiffAdd, Deleted: DiffDel}
	for k, t := range tokens {
		th.Tokens[k] = editor.TokenStyle{Color: t.color, Italic: t.italic, Bold: t.bold}
	}
	return th
}()

// FontFiles are the fonts embedded, by their file names, for pages that
// lay text out as MyGo draws it (the mermaid child's).
var FontFiles, _ = fs.Sub(fonts, "fonts")

// MarkdownTheme is .chat-markdown's look in text size DIPs on lines line
// high, a new one each call.
func MarkdownTheme(size, line float32) *markdown.Theme { return mdTheme(size, line) }

// mdTheme is .chat-markdown's look in text size DIPs on lines line high;
// its lengths are in ems of size.
func mdTheme(size, line float32) *markdown.Theme {
	cc := &markdown.CodeColors{Text: codeText}
	for k, t := range tokens {
		cc.Tokens[k] = markdown.TokenStyle{Color: t.color, Italic: t.italic, Bold: t.bold}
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
		CodeBlockBackground: Code,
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

var (
	codeBox  = s.Of(s.Background(Code), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(RadiusLG), s.Overflow(s.Clip))
	codeHead = s.Of(s.Height(32), s.Padding(0, 8, 0, 14))
	codeLang = s.Of(Text2XS, s.TextColor(s.Palette.TextMuted), s.Grow(1))
	// A button of an icon alone, as the code block's copy: size-6, muted,
	// the foreground on the hover's face.
	IconButton = s.Of(s.Width(24), s.Height(24), s.Radius(RadiusMD), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.64)))
)

// codeBlock is a fenced block as the web's: a head of its language and a
// copy button over the code.
func codeBlock(b *markdown.CodeBlockView) {
	c := ui.Current()
	copied := ui.NewSignal(false)
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	ui.Column().Style(codeBox).Role(ui.RoleGroup).Label("代码 " + b.Language).Children(func() {
		ui.Row().Style(codeHead).Children(func() {
			ui.Text(b.Language).Style(codeLang).Unselectable()
			ui.ButtonBase().Style(IconButton).Disabled(b.Open).
				Label(func() string {
					if copied.Get() {
						return "已复制"
					}
					return "复制代码"
				}).
				OnClick(func() {
					c.WriteClipboard(b.Code())
					copied.Set(true)
					cancel()
					cancel = c.After(copiedFor, func() { copied.Set(false) })
				}).
				Children(func() {
					ui.Show(copied, func() { icon.Of(icon.Check, 12) }, func() { icon.Of(icon.Copy, 12) })
				})
		})
		b.Body()
	})
}
