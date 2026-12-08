// Package icon has the icons of the web client: lucide's (ISC License, see
// LICENSE-lucide), drawn in the color of the text, the two the composer
// draws itself, Trizano's logo, and the agents' marks in their own colors
// (brand/SOURCES).
package icon

import (
	"bytes"
	"embed"
	"hash/fnv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed logo.svg lucide/*.svg web/*.svg brand/*.svg brand/antigravity.png
var files embed.FS

func svg(path string) *ui.SVG {
	data, _ := files.ReadFile(path)
	return ui.MustParseSVG(data)
}

func lucide(name string) *ui.SVG { return svg("lucide/" + name + ".svg") }

// lucide's icons, by their names in lucide-react.
var (
	ChevronRight   = lucide("chevron-right")
	ChevronDown    = lucide("chevron-down")
	Folder         = lucide("folder")
	FolderOpen     = lucide("folder-open")
	Server         = lucide("server")
	PanelLeft      = lucide("panel-left")
	X              = lucide("x")
	ListTodo       = lucide("list-todo")
	CircleCheck    = lucide("circle-check")
	Circle         = lucide("circle")
	CircleAlert    = lucide("circle-exclamation-point")
	TriangleAlert  = lucide("triangle-exclamation-point")
	ShieldQuestion = lucide("shield-question-mark")
	Copy           = lucide("copy")
	Check          = lucide("check")
	Clock          = lucide("clock")
	Globe          = lucide("globe")
	LoaderCircle   = lucide("loader-circle")
	MessagesSquare = lucide("messages-square")
	KeyRound       = lucide("key-round")
	Laptop         = lucide("laptop")
	Paperclip      = lucide("paperclip")
	Bookmark       = lucide("bookmark")
	Trash2         = lucide("trash-2")
	Zap            = lucide("zap")
	MessageSquare  = lucide("message-square")
	File           = lucide("file")
)

// The send button's arrow and the stop button's square, which
// web/src/components/session/composer/SendButton.tsx draws.
var (
	Send = svg("web/arrow-up.svg")
	Stop = svg("web/stop.svg")
)

// Logo is Trizano's mark, the web client's favicon.svg, in its own colors:
// show it with ui.Image.
var Logo = svg("logo.svg")

// Of shows an icon size DIPs square, in the color of the text.
func Of(icon *ui.SVG, size float32) ui.Element {
	return ui.Icon(icon).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

// spinTime is a turn of a spinner: Tailwind's animate-spin.
const spinTime = time.Second

// Spinner is the web's: Loader2 turning, size DIPs square, named label for
// assistive technology.
func Spinner(size float32, label string) ui.Element {
	turn := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: spinTime, Value: 360}}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	return Of(LoaderCircle, size).Style(ui.LivePose(ui.AnimatedPose{Rotate: turn})).Label(label)
}

// marks are the agents' marks, by agent id, but Antigravity's, a bitmap.
var marks = func() map[string]*ui.SVG {
	m := map[string]*ui.SVG{}
	for _, a := range []string{"claude", "codex", "opencode", "copilot", "kimi", "grok", "pi", "omp", "hermes", "zcode"} {
		m[a] = svg("brand/" + a + ".svg")
	}
	return m
}()

var antigravity = func() *ui.Bitmap {
	data, _ := files.ReadFile("brand/antigravity.png")
	bm, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return bm
}()

// badges are the faces of the letter that stands for an agent without a
// mark, as AgentIcon.tsx and the Android app pick them.
var badges = []s.Color{
	s.Hex("#2563EB"), s.Hex("#7C3AED"), s.Hex("#0F766E"), s.Hex("#B45309"),
	s.Hex("#DC2626"), s.Hex("#047857"), s.Hex("#DB2777"), s.Hex("#4F46E5"),
}

// clay is the discussion mark's color: --clay.
var clay = s.LightDark(s.Hex("#3b82f6"), s.Hex("#5b8ef4"))

// tinted are the marks that say currentColor, which a painter draws in
// the color given, as the text's is to an element.
var tinted = func() map[string]bool {
	m := map[string]bool{}
	for a := range marks {
		data, _ := files.ReadFile("brand/" + a + ".svg")
		m[a] = bytes.Contains(data, []byte("currentColor"))
	}
	return m
}()

// PaintAgent paints the mark of an agent in r as Agent shows it, in text
// of color current, for what draws itself, as the composer's chips. A mark
// that says currentColor is drawn in that color alone.
func PaintAgent(p *ui.Painter, agent string, r ui.Rect, current s.Color) {
	if mark, ok := marks[agent]; ok && tinted[agent] {
		p.Icon(mark, r, current)
		return
	} else if ok {
		p.Image(mark, r, ui.Contain)
		return
	}
	switch agent {
	case "antigravity":
		p.Image(antigravity, r, ui.Contain)
		return
	case "discussion":
		p.Icon(MessagesSquare, r, clay)
		return
	}
	h := fnv.New32a()
	h.Write([]byte(agent))
	p.Fill(r, badges[h.Sum32()%uint32(len(badges))], r.W/4)
	l := p.ShapeText(string([]rune(strings.ToUpper(agent))[:1]), s.Of(s.FontSize(r.W*13.5/24), s.FontWeight(s.Semibold)), 0)
	p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, s.Hex("#ffffff"))
}

// Agent shows the mark of an agent, size DIPs square: its own colors, the
// text's where it has none, or a letter on a color for an agent without one.
func Agent(agent string, size float32) ui.Element {
	box := s.Of(s.Width(size), s.Height(size), s.NoShrink(true))
	if mark, ok := marks[agent]; ok {
		return ui.Image(mark).Style(box)
	}
	switch agent {
	case "antigravity":
		return ui.Image(antigravity).Style(box)
	case "discussion":
		return Of(MessagesSquare, size).Style(s.TextColor(clay))
	}
	h := fnv.New32a()
	h.Write([]byte(agent))
	letter := string([]rune(strings.ToUpper(agent))[:1])
	return ui.Box().Style(box, s.Radius(size/4), s.Background(badges[h.Sum32()%uint32(len(badges))]), s.Align(s.Center), s.Justify(s.Center)).
		Children(func() {
			ui.Text(letter).Style(s.FontSize(size*13.5/24), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")), s.FixedLineHeight(size))
		})
}
