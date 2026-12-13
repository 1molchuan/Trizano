// Package markdown shows Markdown as the web client's Markdown component
// (web/src/components/Markdown.tsx) does, over MyGo's ui/markdown: agents'
// replies, prompts, plans and notes, styled as .chat-markdown is.
//
// What text names becomes what the caller opens: files (links to paths and
// file:// URLs, and spans of code reading as a path), a terminal's command
// (shell blocks), delegated sessions (trizano-session:// links), the node's
// own web servers (loopback addresses) and images, which open in a
// lightbox. A callback of Options left nil leaves what it would open plain.
// Mermaid blocks show their diagrams (see mermaid.go).
//
// A view follows the code settings (font, size, wrapping), being made anew
// as they change: MyGo's markdown reads its theme as a view is made.
package markdown

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Options are what a view opens and how its text looks. Give each view its
// own, or share one among views of a kind.
type Options struct {
	// OpenFile opens a file the text names, at line from 1, 0 for none.
	OpenFile func(path string, line int)
	// RunCommand runs the command of a shell block in a terminal, or puts it
	// there unrun when insert.
	RunCommand func(command string, insert bool)
	// OpenSubagent opens the delegated session a trizano-session:// link
	// names, whose mark shows whether it runs as App tells.
	OpenSubagent func(key state.SessionKey)
	// OpenURL opens a loopback address (the node's own servers) where the
	// caller previews them. Other addresses, and these without it, open in
	// the system's browser (a tab, in browsers).
	OpenURL func(url string)
	// Media is the address an image at path loads from, its download's when
	// download, "" for none (the web's resolveMediaUrl): /nodes/… addresses
	// load through Act's hub, with the device's ticket. Without it, images
	// that the text names by path show nothing.
	Media func(path string, download bool) string

	// OnTask, when set, makes the check boxes of task items controls: a click
	// calls it with the item's line in the text, from 1, and the state asked
	// for. The box shows what the text says, so the caller writes the change
	// into the text. Without it the boxes only show whether the tasks are done.
	OnTask func(line int, checked bool)

	// App is the model subagent links read, and Act loads images through
	// its hub.
	App *state.App
	Act state.Actions

	// Size and LineHeight are the text's in DIPs, 15 on 21 when zero
	// (.chat-markdown); Color colors it, the foreground when unset.
	Size, LineHeight float32
	Color            s.Color

	// Text, when set, is given the element holding the text each time the
	// view makes it, whose SelectedTexts and Selecting tell what the person
	// selects, as the timeline offers what to do with it.
	Text func(ui.Element)
	// Scroll, when set, is given each time the view makes its text a function
	// that scrolls to the heading of a slug (with or without its "#"), and
	// reports whether the text has one.
	Scroll func(to func(anchor string) bool)
}

// extensions are the web's remark-gfm and remark-math: GitHub's tables,
// task lists, strikethrough, autolinks and footnotes, and math between
// dollars.
const extensions = parser.GFM | parser.ExtFootnotes | parser.ExtMath | parser.ExtDollarMath

// look is what a view's MyGo theme is made of.
type look struct {
	colors     *settings.CodeColors
	size, line float32
	color      s.Color
	codeSize   int
	codeFont   string
	wrap       bool
}

// themes are the MyGo themes of the looks views took, made once each.
// Views are made on the main thread alone.
var themes = map[look]*markdown.Theme{}
var cachedColors *settings.CodeColors

func themeOf(l look) *markdown.Theme {
	if cachedColors != l.colors {
		clear(themes)
		cachedColors = l.colors
	}
	th, ok := themes[l]
	if !ok {
		th = theme.MarkdownTheme(l.size, l.line, l.colors)
		th.CodeFont = l.codeFont
		th.CodeSize = float32(l.codeSize) / l.size
		if l.color.IsSet() {
			th.Text, th.Strong = l.color, l.color
		}
		themes[l] = th
	}
	return th
}

// view is one view's state, which its MyGo options' hooks share.
type view struct {
	o  *Options
	c  *ui.Context
	md *markdown.ViewElement
	// box is the lightbox the view's images open in.
	box *Lightbox
	// size is the text's, and look the view's now, as its blocks of math
	// are made in them.
	size float32
	look look
	math mathState
}

// View shows finished Markdown, src a string or a signal, memo or function
// of one.
func View[V ui.StringValue](src V, o *Options) ui.Element {
	return build(o, func(mo *markdown.Options) *markdown.ViewElement { return markdown.View(src, mo) })
}

// Stream shows Markdown being written until done, as a reply streaming in:
// a fence still open shows as code, and its diagram waits for it to close.
func Stream[V ui.StringValue, D ui.BoolValue](src V, done D, o *Options) ui.Element {
	return build(o, func(mo *markdown.Options) *markdown.ViewElement { return markdown.Stream(src, done, mo) })
}

func build(o *Options, show func(*markdown.Options) *markdown.ViewElement) ui.Element {
	set := settings.Use()
	size, line := o.Size, o.LineHeight
	if size == 0 {
		// .chat-markdown: 0.9375rem on 1.3125rem.
		size, line = 15, 21
	}
	l := ui.NewMemo(func() look {
		return look{set.CodeColors(), size, line, o.Color, set.CodeFontSize.Get(), theme.CodeFontStack(set.CodeFontFamily.Get()), set.CodeWrap.Get()}
	})
	v := &view{o: o, c: ui.Current(), size: size, math: mathState{
		epoch: ui.NewSignal(0), waiting: map[*setting]bool{}, failed: map[failedKey]markdown.InlineObject{}, stop: func() {},
	}}
	// A formula typeset after the view showed its TeX makes the view anew.
	type shown struct {
		look
		formulas int
	}
	return ui.Column().Style(s.MinWidth(0)).Children(func() {
		v.box = NewLightbox(o.Act)
		ui.OnCleanup(func() { v.math.gone = true; v.math.stop() })
		ui.DynamicOn(func() shown { return shown{l.Get(), v.math.epoch.Get()} }, func(k shown) {
			v.md = show(v.options(k.look))
			// A finger going down a long text scrolls what is around it,
			// rather than select (timeline.pans).
			v.md.Element.Style(s.MinWidth(0)).DragAxis(s.Horizontal)
			if o.Text != nil {
				o.Text(v.md.Element)
			}
			if o.Scroll != nil {
				o.Scroll(v.md.ScrollToAnchor)
			}
		})
	})
}

// options are the MyGo options of the view in a look.
func (v *view) options(l look) *markdown.Options {
	v.look = l
	return &markdown.Options{
		Theme:      themeOf(l),
		Extensions: extensions,
		WrapCode:   l.wrap,
		CodeBlock:  v.codeBlock,
		OnLink:     v.follow,
		CodeLink:   v.codeLink,
		LinkColor:  v.linkColor,
		LinkIcon:   v.linkIcon,
		Preview:    v.tip,
		Block:      v.block,
		InlineMath: v.inlineMath,
		Math:       v.mathDisplay,
		OnTask:     v.o.OnTask,
	}
}

// follow does what a click on a link to dest does, as MarkdownLink and
// InlineCode order it.
func (v *view) follow(dest string) {
	o := v.o
	switch {
	case strings.HasPrefix(dest, codeFile):
		n, p, _ := strings.Cut(strings.TrimPrefix(dest, codeFile), ":")
		o.OpenFile(p, atoi(n))
	case strings.HasPrefix(dest, codeImage):
		p := strings.TrimPrefix(dest, codeImage)
		v.open(p, o.Media(p, false), o.OpenFile != nil, 0)
	case strings.HasPrefix(dest, codeWeb):
		v.openWeb(strings.TrimPrefix(dest, codeWeb))
	case strings.HasPrefix(dest, "#"):
		v.md.ScrollToAnchor(dest)
	case strings.HasPrefix(dest, "/nodes/") && isImagePath(dest):
		v.box.Show(&Preview{Src: dest, Title: baseName(strings.SplitN(dest, "?", 2)[0]), Download: download(dest)})
	case strings.HasPrefix(strings.ToLower(dest), "http://") || strings.HasPrefix(strings.ToLower(dest), "https://"):
		v.openWeb(dest)
	case ui.SafeToOpen(dest):
		v.c.OpenURL(dest)
	default:
		if key, ok := parseSession(dest); ok && o.OpenSubagent != nil {
			o.OpenSubagent(key)
			return
		}
		p, line, ok := parseLocal(dest)
		if !ok {
			return
		}
		if src := v.media(p); src != "" && isImagePath(p) {
			v.open(p, src, strings.Contains(src, "/raw?") && o.OpenFile != nil, line)
		} else if o.OpenFile != nil {
			o.OpenFile(p, line)
		}
	}
}

// media is where an image at path loads from, "" for none.
func (v *view) media(p string) string {
	if v.o.Media == nil {
		return ""
	}
	return v.o.Media(p, false)
}

// download is the address that downloads the image a /nodes/ address loads.
func download(src string) string {
	if strings.Contains(src, "?") {
		return src + "&download=1"
	}
	return src + "?download=1"
}

// openWeb opens a web address: a loopback one where the caller previews
// them, others in the system's browser.
func (v *view) openWeb(u string) {
	if v.o.OpenURL != nil && isLoopback(u) {
		v.o.OpenURL(u)
		return
	}
	v.c.OpenURL(u)
}

// codeLink makes a span of code a link where it reads as an image to
// preview, a web address, or a file the caller opens (InlineCode).
func (v *view) codeLink(code string) (string, bool) {
	t := strings.TrimSpace(code)
	if v.o.Media != nil && len(t) <= 400 && isExternalPath(slashPath(t)) && isImagePath(t) && v.o.Media(t, false) != "" {
		return codeImage + t, true
	}
	if u := parseWebRef(code); u != "" {
		return codeWeb + u, true
	}
	if v.o.OpenFile != nil {
		if p, line, ok := parseFileRef(code); ok {
			return codeFile + itoa(line) + ":" + p, true
		}
	}
	return "", false
}

// linkColor keeps the code's color on a span of code that is a link, and
// has a link to a subagent follow its session, whose mark tells whether
// it runs.
func (v *view) linkColor(dest string) (s.Color, bool) {
	if strings.HasPrefix(dest, "trizano-code-") {
		return themeText(v.o), true
	}
	if key, ok := parseSession(dest); ok && v.o.OpenSubagent != nil {
		if se := v.o.App.Session(key); se != nil {
			se.Info.Get()
		}
	}
	return s.Color{}, false
}

func themeText(o *Options) s.Color {
	if o.Color.IsSet() {
		return o.Color
	}
	return s.Palette.Text
}

// The subagent mark: size-3 with gap-1 before the link's words.
const (
	markSize = 12
	markGap  = 4
)

// linkIcon puts a subagent's mark before a link to it: the dots that pulse
// while it runs, else a triangle.
func (v *view) linkIcon(dest string, size float32) (markdown.InlineObject, bool) {
	key, ok := parseSession(dest)
	if !ok || v.o.OpenSubagent == nil {
		return markdown.InlineObject{}, false
	}
	running := ui.Untrack(func() bool {
		se := v.o.App.Session(key)
		return se != nil && se.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING
	})
	looping := theme.Looping(ui.Current())
	return markdown.InlineObject{
		Width: markSize + markGap, Height: size * 0.8, Depth: size * 0.2,
		Draw: func(p *ui.Painter, r ui.Rect) {
			box := ui.Rect{X: r.X, Y: r.Y + (r.H-markSize)/2, W: markSize, H: markSize}
			if !running {
				p.Icon(icon.SubagentDone, box, theme.InfoForeground)
				return
			}
			icon.PaintSubagentSpinner(p, box, theme.InfoForeground, looping.Get())
		},
	}, true
}

// tipLook is MyGo's own look of a tip, which a tip the view fills takes.
var tipLook = s.Of(s.MaxWidth(320), s.Padding(4, 8), s.Radius(5), s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText),
	s.FontSize(13), s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}))

// tip says what a link does where the web's title does: what a span of
// code opens, and that a link to an image previews it.
func (v *view) tip(dest string) func(ui.Element) {
	text := ""
	switch {
	case strings.HasPrefix(dest, codeFile):
		n, p, _ := strings.Cut(strings.TrimPrefix(dest, codeFile), ":")
		text = fileTip(p, atoi(n))
	case strings.HasPrefix(dest, codeImage):
		text = "点击预览图片"
	case strings.HasPrefix(dest, codeWeb):
		text = "打开 " + strings.TrimPrefix(dest, codeWeb)
	case strings.HasPrefix(dest, "/nodes/") && isImagePath(dest):
		text = "点击预览图片"
	default:
		if p, line, ok := parseLocal(dest); ok {
			if isImagePath(p) && v.media(p) != "" {
				text = "点击预览图片"
			} else if v.o.OpenFile != nil {
				text = fileTip(p, line)
			}
		}
	}
	if text == "" {
		return nil
	}
	return func(tip ui.Element) {
		tip.Style(tipLook)
		ui.Text(text)
	}
}
