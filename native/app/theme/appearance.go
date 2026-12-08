package theme

import (
	"encoding/json"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
)

// Mode is how a window picks light or dark (web's Theme).
type Mode uint8

const (
	// System follows the system's appearance.
	System Mode = iota
	Light
	Dark
)

// The localStorage keys of web/src/hooks/useTheme.ts: the mode as light, dark
// or system, the preset's name, and the custom colors as the JSON object
// {"background":"#rrggbb","accent":"#rrggbb"} with the keys it has.
const (
	modeKey    = "trizano:theme"
	variantKey = "trizano:theme-variant"
	customKey  = "trizano:custom-colors"
)

var modeNames = [...]string{System: "system", Light: "light", Dark: "dark"}

const (
	// baseFontSize is the UI font size the web's rem sizes are drawn at
	// (useSettingsEffects BASE_FONT_SIZE); the setting scales them from it.
	baseFontSize = 14
	// rem is 1rem of the web's root font at that size.
	rem = 16
)

// Appearance is what a window shows the look as: the theme the user chose,
// and the settings that restyle the whole page. Changing a signal changes the
// window and what is stored, as the web's hooks do.
type Appearance struct {
	Mode    *ui.Signal[Mode]
	Variant *ui.Signal[Variant]
	// Custom is the user's colors over the preset; SetCustom sets it from
	// text.
	Custom *ui.Signal[Custom]
	// Dark is whether the window shows a dark theme now (useTheme's
	// resolvedTheme).
	Dark *ui.Memo[bool]
	// ChatWidth is the column of the timeline and the composer
	// (--chat-content-max-width).
	ChatWidth *ui.Memo[s.Length]
	// CodeFont is the font of code: the setting's families, then the page's
	// (useSettingsEffects monoFontStack).
	CodeFont *ui.Memo[string]
	// Terminal is the colors of terminals in the palette the window shows.
	Terminal *ui.Memo[TerminalColors]
}

// current is the appearance of the last window Use was called in. A style
// binding runs outside any window's context (ui.Current panics there), and
// styles are package variables, so they read the one appearance of the
// program, which has one window.
var current atomic.Pointer[Appearance]

// Current returns the appearance Use made.
func Current() *Appearance { return current.Load() }

// ChatMax is the width of the chat column, for s.MaxWidth.
func ChatMax() s.Length { return Current().ChatWidth.Get() }

// codeFont is the font of code, for s.Font.
func codeFont() string { return Current().CodeFont.Get() }

// Use gives the window the web's look and what the device settings do to it,
// and returns the mode it follows, which the user's choice changes. Call it
// once, at the top of the window's view.
//
// The font size zooms the window's content (ui.Context.SetZoom): the web sets
// the root's font size, so that every rem follows, and MyGo's lengths are DIPs
// that its zoom scales together, a border and a length of a few pixels
// included, which the web's px sizes are not.
func Use() *ui.Signal[Mode] { return UseIn(store.Use(), settings.Use()) }

// UseIn is Use over a store and the settings it holds, for a window that keeps
// its choices apart from the device's, as a screenshot does.
func UseIn(st *store.Store, set *settings.Settings) *ui.Signal[Mode] {
	c := ui.Current()
	a := &Appearance{
		Mode:    ui.NewSignal(readMode(st)),
		Variant: ui.NewSignal(readVariant(st)),
		Custom:  ui.NewSignal(readCustom(st)),
	}
	a.Dark = ui.NewMemo(func() bool { return c.Theme().Dark })
	a.ChatWidth = ui.NewMemo(func() s.Length {
		switch set.ChatWidth.Get() {
		case settings.WidthWide:
			return 60 * rem
		case settings.WidthFull:
			return s.Percent(100)
		}
		return ChatWidth
	})
	a.CodeFont = ui.NewMemo(func() string { return CodeFontStack(set.CodeFontFamily.Get()) })
	// A custom background is light or dark whatever the mode, and its
	// palette the same either way: the window's darkness picks the side.
	a.Terminal = ui.NewMemo(func() TerminalColors {
		v, _ := Derive(a.Variant.Get(), a.Custom.Get(), a.Dark.Get())
		return terminalOf(v)
	})
	current.Store(a)

	// What another page of the same origin changed is read again.
	st.Local.Watch(func(key string) {
		if key == modeKey || key == variantKey || key == customKey || key == "" {
			c.Post(func() {
				a.Mode.Set(readMode(st))
				a.Variant.Set(readVariant(st))
				a.Custom.Set(readCustom(st))
			})
		}
	})
	// A choice is stored unless the store already says it.
	ui.Watch(a.Mode.Get, func(m, _ Mode) {
		if m != readMode(st) {
			st.Local.Set(modeKey, modeNames[m])
		}
	})
	ui.Watch(a.Variant.Get, func(v, _ Variant) {
		if v != readVariant(st) {
			st.Local.Set(variantKey, string(v))
		}
	})
	ui.Watch(a.Custom.Get, func(cur, _ Custom) { storeCustom(st, readCustom(st), cur) })

	type look struct {
		mode    Mode
		variant Variant
		custom  Custom
	}
	ui.Watch(func() look { return look{a.Mode.Get(), a.Variant.Get(), a.Custom.Get()} }, func(l, _ look) {
		light, lightDark := Derive(l.variant, l.custom, false)
		dark, darkDark := Derive(l.variant, l.custom, true)
		write(light, dark, lightDark, darkDark)
		lt, dt := themeOf(light, lightDark), themeOf(dark, darkDark)
		switch {
		case l.custom.Background != "" || l.mode == Light:
			// A custom background is light or dark whatever the mode asks.
			c.SetTheme(lt)
		case l.mode == Dark:
			c.SetTheme(dt)
		default:
			c.SetThemes(lt, dt)
		}
	})
	ui.Watch(set.UIFontSize.Get, func(n, _ int) { c.SetZoom(float32(n) / baseFontSize) })
	ui.Watch(func() codeLook { return codeLook{set.CodeFontSize.Get(), set.CodeWrap.Get(), a.CodeFont.Get()} }, func(l, _ codeLook) {
		// The Markdown views made from now on take them: their options are
		// read as a view is made.
		for _, o := range []*markdown.Options{Markdown, MarkdownXS} {
			o.Theme.CodeFont = l.font
			o.Theme.CodeSize = float32(l.size) / o.Theme.FontSize
			o.WrapCode = l.wrap
		}
	})
	bindWindowButtons(a.Dark)
	return a.Mode
}

// codeLook is what the code settings do to code.
type codeLook struct {
	size int
	wrap bool
	font string
}

// SetCustom sets the custom colors from text as a person types it: a color
// that is no hex color, or empty, is none (useTheme setCustomColors).
func (a *Appearance) SetCustom(background, accent string) {
	bg, _ := NormalizeHex(background)
	ac, _ := NormalizeHex(accent)
	a.Custom.Set(Custom{bg, ac})
}

func readMode(st *store.Store) Mode {
	raw, _ := st.Local.Get(modeKey)
	for m, name := range modeNames {
		if raw == name {
			return Mode(m)
		}
	}
	return System
}

func readVariant(st *store.Store) Variant {
	raw, _ := st.Local.Get(variantKey)
	for _, v := range Variants {
		if Variant(raw) == v {
			return v
		}
	}
	return Codex
}

// readCustom is the stored object's colors that are hex colors, none when it
// has neither (useTheme customColorsOf).
func readCustom(st *store.Store) Custom {
	raw, _ := st.Local.Get(customKey)
	var o map[string]any
	if json.Unmarshal([]byte(raw), &o) != nil {
		return Custom{}
	}
	bg, _ := o["background"].(string)
	ac, _ := o["accent"].(string)
	bg, _ = NormalizeHex(bg)
	ac, _ = NormalizeHex(ac)
	return Custom{bg, ac}
}

// storeCustom writes the custom colors as the page does when it changes them
// from old to cur: JSON.stringify of the colors it has, the keys of old in
// their order, background before accent, then a key it did not have. Nothing
// is stored for none.
func storeCustom(st *store.Store, old, cur Custom) {
	if cur == old {
		return
	}
	if cur == (Custom{}) {
		st.Local.Remove(customKey)
		return
	}
	var kept, added []string
	for _, k := range [...]struct{ name, old, cur string }{{"background", old.Background, cur.Background}, {"accent", old.Accent, cur.Accent}} {
		switch {
		case k.cur == "":
		case k.old == "":
			added = append(added, `"`+k.name+`":"`+k.cur+`"`)
		default:
			kept = append(kept, `"`+k.name+`":"`+k.cur+`"`)
		}
	}
	st.Local.Set(customKey, "{"+strings.Join(append(kept, added...), ",")+"}")
}

// CodeFontStack is the font of code for a setting of comma-separated
// families: each, unquoted, ahead of the built-in font (useSettingsEffects
// monoFontStack, whose quoting is CSS's).
func CodeFontStack(setting string) string {
	var out []string
	for _, f := range strings.Split(setting, ",") {
		f = strings.TrimSpace(f)
		if q := len(f); q >= 2 && (f[0] == '"' || f[0] == '\'') && f[q-1] == f[0] {
			f = strings.TrimSpace(f[1 : q-1])
		}
		if f != "" {
			out = append(out, f)
		}
	}
	return strings.Join(append(out, Font), ", ")
}
