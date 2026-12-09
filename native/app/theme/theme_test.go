package theme_test

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// near reports whether two colors are the same to 1/255 a channel, the
// rounding the web's own mixing and the conversions leave.
func near(a, b s.Color) bool {
	d := func(x, y uint8) bool { return math.Abs(float64(x)-float64(y)) <= 1 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

// TestDerive checks every color of every preset, light and dark, and of custom
// colors over presets, against what Chromium computes from web/src/index.css
// with the properties web/src/lib/colorTheme.ts adds to the root (testdata is
// made by running both).
func TestDerive(t *testing.T) {
	var cases []struct {
		Name     string
		Variant  theme.Variant
		BaseDark bool
		Custom   struct{ Background, Accent string }
		Dark     bool
		Vars     map[string]string
	}
	data, err := os.ReadFile("testdata/derive.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			bg, _ := theme.NormalizeHex(c.Custom.Background)
			accent, _ := theme.NormalizeHex(c.Custom.Accent)
			got, dark := theme.Derive(c.Variant, theme.Custom{Background: bg, Accent: accent}, c.BaseDark)
			if dark != c.Dark {
				t.Errorf("dark is %v, want %v", dark, c.Dark)
			}
			for name, want := range c.Vars {
				if g, w := got.Color(name), theme.ParseColor(want); !near(g, w) {
					t.Errorf("%s is %v (%s), want %s", name, g, got[name], want)
				}
			}
		})
	}
}

// look is a window over a store of its own, with boxes of three colors that
// follow the theme: the page's background, its text, and a card, which is not
// a color of the window's theme.
type look struct {
	tt  *ui.Tester
	st  *store.Store
	set *settings.Settings
	a   *theme.Appearance
}

func newLook(t *testing.T, st *store.Store, body func()) *look {
	l := &look{st: st}
	l.tt = ui.NewTester(func() {
		l.set = settings.New(st)
		theme.UseIn(st, l.set)
		l.a = theme.Current()
		ui.Row().Children(func() {
			ui.Box().Style(s.Width(20), s.Height(20), s.Background(s.Palette.Background))
			ui.Box().Style(s.Width(20), s.Height(20), s.Background(s.Palette.Text))
			ui.Box().Style(s.Width(20), s.Height(20), s.Background(theme.Card))
			if body != nil {
				body()
			}
		})
	}, 600, 200)
	l.tt.SetLocale(theme.Locale)
	return l
}

// shows checks the three boxes against a palette.
func (l *look) shows(t *testing.T, v theme.Variant, c theme.Custom, baseDark bool) {
	t.Helper()
	vars, _ := theme.Derive(v, c, baseDark)
	img := l.tt.Image()
	for i, name := range []string{"--background", "--foreground", "--card"} {
		px := img.RGBAAt(10+20*i, 10)
		got := s.RGBA(px.R, px.G, px.B, 1)
		if want := vars.Color(name); !near(got, want) {
			t.Errorf("%s shows %v, want %v", name, got, want)
		}
	}
}

func TestDefaults(t *testing.T) {
	st := store.NewMemory()
	l := newLook(t, st, nil)
	if l.a.Mode.Peek() != theme.System || l.a.Variant.Peek() != theme.Codex || l.a.Custom.Peek() != (theme.Custom{}) {
		t.Errorf("defaults are %v %v %v", l.a.Mode.Peek(), l.a.Variant.Peek(), l.a.Custom.Peek())
	}
	l.tt.SetDark(false)
	l.shows(t, theme.Codex, theme.Custom{}, false)
	l.tt.SetDark(true)
	l.shows(t, theme.Codex, theme.Custom{}, true)
	for _, key := range []string{"trizano:theme", "trizano:theme-variant", "trizano:custom-colors"} {
		if v, ok := st.Local.Get(key); ok {
			t.Errorf("%s was stored as %q", key, v)
		}
	}
}

func TestStoredChoice(t *testing.T) {
	st := store.NewMemory()
	st.Local.Set("trizano:theme", "dark")
	st.Local.Set("trizano:theme-variant", "ocean")
	st.Local.Set("trizano:custom-colors", `{"accent":"#ff5500"}`)
	l := newLook(t, st, nil)
	if l.a.Mode.Peek() != theme.Dark || l.a.Variant.Peek() != theme.Ocean || l.a.Custom.Peek() != (theme.Custom{Accent: "#ff5500"}) {
		t.Fatalf("read %v %v %v", l.a.Mode.Peek(), l.a.Variant.Peek(), l.a.Custom.Peek())
	}
	l.shows(t, theme.Ocean, theme.Custom{Accent: "#ff5500"}, true)

	// Each write is what the page's setTheme, setVariant and setCustomColors
	// store: a bare word, and JSON.stringify of the colors, a color the page
	// did not have last.
	for _, step := range []struct {
		do   func()
		key  string
		want string
	}{
		{func() { l.a.Mode.Set(theme.Light) }, "trizano:theme", "light"},
		{func() { l.a.Variant.Set(theme.ClaudeCode) }, "trizano:theme-variant", "claude-code"},
		{func() { l.a.SetCustom("#112233", "#ff5500") }, "trizano:custom-colors", `{"accent":"#ff5500","background":"#112233"}`},
		{func() { l.a.SetCustom("#AbC", "#00ff00") }, "trizano:custom-colors", `{"background":"#aabbcc","accent":"#00ff00"}`},
		{func() { l.a.SetCustom("", "#00ff00") }, "trizano:custom-colors", `{"accent":"#00ff00"}`},
		{func() { l.a.SetCustom("zzz", "") }, "trizano:custom-colors", ""},
	} {
		step.do()
		l.tt.Frame()
		if got, _ := st.Local.Get(step.key); got != step.want {
			t.Errorf("%s is %q, want %q", step.key, got, step.want)
		}
	}
}

func TestSwitchRepaintsWithoutRebuilding(t *testing.T) {
	l := newLook(t, store.NewMemory(), nil)
	l.tt.SetDark(false)
	for _, step := range []struct {
		do       func()
		variant  theme.Variant
		custom   theme.Custom
		baseDark bool
	}{
		{func() { l.a.Variant.Set(theme.Grove) }, theme.Grove, theme.Custom{}, false},
		{func() { l.a.Mode.Set(theme.Dark) }, theme.Grove, theme.Custom{}, true},
		{func() { l.a.SetCustom("#0a1f44", "#22c55e") }, theme.Grove, theme.Custom{Background: "#0a1f44", Accent: "#22c55e"}, true},
		{func() { l.a.Mode.Set(theme.Light) }, theme.Grove, theme.Custom{Background: "#0a1f44", Accent: "#22c55e"}, false},
		{func() { l.a.SetCustom("", "") }, theme.Grove, theme.Custom{}, false},
		{func() { l.a.Mode.Set(theme.System) }, theme.Grove, theme.Custom{}, false},
	} {
		before := l.tt.Stats()
		step.do()
		l.tt.Frame()
		if made := l.tt.Stats().Made - before.Made; made != 0 {
			t.Errorf("made %d nodes", made)
		}
		l.shows(t, step.variant, step.custom, step.baseDark)
	}
	// A system following mode takes the system's change too.
	l.tt.SetDark(true)
	l.shows(t, theme.Grove, theme.Custom{}, true)
}

func TestFontSizeScalesTheInterface(t *testing.T) {
	l := newLook(t, store.NewMemory(), func() {
		ui.Text("正文").Style(theme.Body)
		ui.Button("确定").Style(theme.Secondary)
	})
	height := func(text string) float32 {
		r, ok := l.tt.Find(text)
		if !ok {
			t.Fatalf("no %q", text)
		}
		return r.H
	}
	text, button := height("正文"), height("确定")
	l.set.UIFontSize.Set(16)
	l.tt.Frame()
	for _, c := range []struct {
		name      string
		was, grew float32
	}{{"text", text, height("正文")}, {"button", button, height("确定")}} {
		if want := c.was * 16 / 14; math.Abs(float64(c.grew-want)) > 0.5 {
			t.Errorf("%s is %v high, want %v", c.name, c.grew, want)
		}
	}
}

func TestChatWidth(t *testing.T) {
	key := state.SessionKey{Node: "mac-mini", Session: "s1"}
	var set *settings.Settings
	tt := ui.NewTester(func() {
		st := store.NewMemory()
		set = settings.New(st)
		theme.UseIn(st, set)
		m := state.New()
		act := fixture.NewInstant(m)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { timeline.View(m, act, key, timeline.Hooks{}) })
	}, 1400, 3000)
	tt.SetLocale(theme.Locale)
	tt.Advance(time.Second)

	// The user's message is a card across the column, edged by its border.
	column := func() float32 {
		r, ok := tt.Find("把时间线换成原生列表，然后跑一下测试。")
		if !ok {
			t.Fatal("no message")
		}
		img := tt.Image()
		y := int(r.Y + r.H/2)
		first, last := -1, -1
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y) != img.RGBAAt(0, y) {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		return float32(last - first + 1)
	}
	for _, c := range []struct {
		width settings.ChatWidth
		want  float32
	}{
		// 46rem and 60rem of 16, and the window less a lane of 48 on each side.
		{settings.WidthComfortable, 736},
		{settings.WidthWide, 960},
		{settings.WidthFull, 1400 - 2*48},
		{settings.WidthComfortable, 736},
	} {
		set.ChatWidth.Set(c.width)
		tt.Frame()
		if got := column(); got != c.want {
			t.Errorf("%s: the column is %v wide, want %v", c.width, got, c.want)
		}
	}
}

// Under Tailwind's sm (640) the web's buttons, fields and menu items are a
// step larger, the window's width deciding as it changes.
func TestControlsGrowOnAPhone(t *testing.T) {
	tt := ui.NewTester(func() {
		theme.UseIn(store.NewMemory(), settings.New(store.NewMemory()))
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Button("按钮").Style(theme.Outline)
			ui.Button("小按钮").Style(theme.Outline, theme.ButtonXS)
			ui.TextInput(ui.NewSignal("")).Label("输入").Style(theme.Field)
			// Latin text: the test's fallback font for Chinese is taller than the line.
			ui.Row().Label("菜单项").Style(menu.Web.Row()).Children(func() { ui.Text("Item") })
		})
	}, 1200, 400)
	tt.SetLocale(theme.Locale)
	tt.Frame()
	heights := func() [4]float32 {
		var out [4]float32
		for i, label := range []string{"按钮", "小按钮", "输入", "菜单项"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("no %q", label)
			}
			out[i] = r.H
		}
		return out
	}
	if got, want := heights(), [4]float32{32, 24, 32, 28}; got != want {
		t.Errorf("on a desktop %v, want %v", got, want)
	}
	tt.Resize(390, 800)
	tt.Advance(time.Second)
	if got, want := heights(), [4]float32{36, 28, 36, 32}; got != want {
		t.Errorf("on a phone %v, want %v", got, want)
	}
}
