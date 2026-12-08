package settingsui

// What the settings do, as the web's SettingsModal, SettingsNav and pages:
//
//  1. mod+, opens 通用 over the page shown, which stays the route's page,
//     in an entry of the history of their own; mod+/ opens 快捷键.
//                                     TestShortcutsOpenSettingsOverThePage
//  2. Closing (×, Escape, a press beside the dialog) goes back over the
//     entry the settings took; settings opened from a link close in place
//     of their entry.                 TestClosingGoesBackOrReplaces
//  3. A page of the navigation replaces the one shown, which the
//     breadcrumb names; a section no page has shows 通用.
//                                     TestNavigationReplacesThePage
//  4. Typing in the search lists the rows that match by page, in the
//     navigation's order; nothing matching says so; a result clicked goes
//     to its row; emptied, the pages show again.
//                                     TestSearchListsRowsByPage
//  5. The arrows move the highlighted result, round its ends, and the page
//     follows it; the pointer over a result highlights it; Enter goes to
//     the row and empties the search. TestSearchKeysPreviewAndPick
//  6. "/" outside a field takes the focus to the search, but not while the
//     navigation hides.               TestSlashFocusesTheSearch
//  7. Escape closes the settings with the search typed in, and only the
//     options of a select open.       TestEscapeClosesSettingsButFirstAnOpenSelect
//  8. A row the route names comes into view and is lit for 1.2 s; every
//     row of the index on the pages here is one a link can name.
//                                     TestRouteRowComesIntoViewLit
//  9. Narrower than 768 the navigation hides and a select of the pages
//     replaces the breadcrumb; narrower than 640 the dialog is the window;
//     a narrow row puts its control under its title, but a switch.
//                                     TestNarrowWindow
// 10. A switch, a select, a segmented control, a number and a text field
//     set their device setting at once, and a row offers its setting back
//     to its default while it differs; stepping a number again makes no
//     nodes.                          TestControlsSetTheirSettings
// 11. Every device setting's row follows it as it changes elsewhere.
//                                     TestEveryRowFollowsItsSetting
// 12. 恢复设备默认设置 is off while all is default; it asks, and puts back
//     the settings, the theme and the IDE's extra keys, or nothing on
//     取消.                            TestRestoreDefaults
// 13. Appearance: the scheme, a preset (which drops the custom colors), a
//     swatch, a hex typed (whole as typed, short once done, back when bad),
//     back to the preset's; the background's words follow its darkness.
//                                     TestAppearanceColors
// 14. The shortcuts in their five groups, where each works hidden under
//     640.                            TestKeybindingsTable
// 15. Chat: a row of each machine online names its new sessions on or off
//     and keeps instructions, saved and cleared; none online says so.
//                                     TestAutoTitlePerMachine
// 16. New session: a row of each machine online, its pickers the hook's;
//     another agent starts in its default mode without plan mode; a machine
//     without agents says so.         TestNewSessionDefaults
// 17. Editor: the preferred editor; a machine's ssh host, its placeholder
//     by its kind, saved on Enter and dropped emptied.
//                                     TestEditorHosts
// 18. 打开 settings.json and the notifications' test go to the hooks; the
//     test says what it did.          TestHooksOfThePages
// 19. A page still to come says so.  TestPagesStillToComeSaySo

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/settingsui/sections"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "settingsui-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type env struct {
	t   *testing.T
	tt  *ui.Tester
	m   *state.App
	n   *nav.Nav
	set *settings.Settings
	st  *store.Store
	act state.Actions
	log []string
}

// window opens the sample data at the route, w by h, with the settings and
// the window's shortcuts and layers, its hooks logging what they are asked.
func window(t *testing.T, w, h float32, route string) *env { return windowWith(t, w, h, route, nil) }

// windowWith is window with hooks that more changes, unless nil.
func windowWith(t *testing.T, w, h float32, route string, more func(*Hooks)) *env {
	e := &env{t: t}
	e.tt = ui.NewTester(func() {
		st := store.Use()
		for _, k := range []string{"trizano:theme", "trizano:theme-variant", "trizano:custom-colors", "trizano:settings:v1", ideExtraKey, "trizano:new-session:mac-mini"} {
			st.Local.Remove(k)
		}
		theme.Use()
		e.m, e.n, e.set, e.st = state.New(), nav.Use(), settings.Use(), st
		act := fixture.NewInstant(e.m)
		e.act = act
		ui.Text("页面之下")
		hooks := Hooks{
			Pickers: func(n *state.Node, value func() *settings.NewSessionPrefs, choose func(*settings.NewSessionPrefs)) {
				ui.Text(func() string { return n.ID + " " + value().Agent + " " + value().Mode })
				ui.Button("换成 Codex").OnClick(func() { choose(&settings.NewSessionPrefs{Agent: "codex", Model: "gpt-5.5", Mode: "full", Plan: true}) })
			},
			OpenSettingsJSON: func() { e.log = append(e.log, "settings.json") },
			Beep:             func() { e.log = append(e.log, "beep") },
			Notify:           func(title, body string, _ func(error)) { e.log = append(e.log, "notify "+title) },
		}
		if more != nil {
			more(&hooks)
		}
		View(e.m, act, hooks)
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	t.Cleanup(e.tt.Close)
	e.tt.SetLocale(theme.Locale)
	e.tt.Frame()
	if route != "/" {
		e.n.Go(nav.Parse(route))
	}
	e.settle()
	return e
}

// settle runs the frames a change takes to lay out, and the motion to end.
func (e *env) settle() { e.tt.Advance(300 * time.Millisecond) }

func (e *env) at(want string) {
	e.t.Helper()
	if got := e.n.Current().String(); got != want {
		e.t.Fatalf("at %q, want %q", got, want)
	}
}

func (e *env) shown() bool { return e.tt.HasExactText("恢复设备默认设置") }

func (e *env) click(s string) {
	e.t.Helper()
	if err := e.tt.Click(s); err != nil {
		e.t.Fatalf("click %q: %v in %q", s, err, e.tt.Texts())
	}
	e.settle()
}

// press clicks the control of a role named s: a row's title has its name too.
func (e *env) press(role ui.AccessRole, s string) {
	e.t.Helper()
	a, ok := e.tt.AccessByRole(role, s)
	if !ok {
		e.t.Fatalf("no %v %q", role, s)
	}
	e.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
	e.settle()
}

func (e *env) key(mods ui.Modifiers, k ui.Key) {
	e.tt.Key(mods, k)
	e.settle()
}

func (e *env) has(texts ...string) {
	e.t.Helper()
	for _, s := range texts {
		if !e.tt.HasExactText(s) {
			e.t.Errorf("no %q in %q", s, e.tt.Texts())
		}
	}
}

func (e *env) lacks(texts ...string) {
	e.t.Helper()
	for _, s := range texts {
		if e.tt.HasExactText(s) {
			e.t.Errorf("%q shows", s)
		}
	}
}

// typeIn replaces what the field labeled name holds with text.
func (e *env) typeIn(name, text string) {
	e.t.Helper()
	e.press(ui.RoleTextField, name)
	e.tt.Command("selectAll")
	e.tt.Key(0, ui.KeyBackspace)
	e.tt.Type(text)
	e.settle()
}

func (e *env) count(s string) int {
	n := 0
	for _, t := range e.tt.Texts() {
		if t == s {
			n++
		}
	}
	return n
}

func (e *env) y(s string) float32 {
	e.t.Helper()
	r, ok := e.tt.Find(s)
	if !ok {
		e.t.Fatalf("no %q", s)
	}
	return r.Y
}

func TestShortcutsOpenSettingsOverThePage(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	e.key(ui.Ctrl, ui.KeyComma)
	e.at("/s/mac-mini/s1?settings=general")
	if !e.shown() {
		t.Fatal("settings not shown")
	}
	e.has("页面之下", "会话通知")
	e.n.Back()
	e.settle()
	e.at("/s/mac-mini/s1")
	if e.shown() {
		t.Error("Back left the settings shown")
	}
	e.key(ui.Ctrl, ui.KeySlash)
	e.at("/s/mac-mini/s1?settings=keybindings")
	e.has("命令面板")
}

func TestClosingGoesBackOrReplaces(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	for _, close := range map[string]func(){
		"×":        func() { e.click("关闭设置") },
		"Escape":   func() { e.key(0, ui.KeyEscape) },
		"backdrop": func() { e.tt.ClickAt(ui.Point{X: 10, Y: 400}); e.settle() },
	} {
		e.key(ui.Ctrl, ui.KeyComma)
		e.click("外观")
		close()
		e.at("/s/mac-mini/s1")
		if e.shown() {
			t.Fatal("still shown")
		}
	}
	e.n.Back()
	e.settle()
	e.at("/")

	// From a link: the settings' entry is replaced, which Back then skips.
	e.n.Go(nav.Parse("/s/mac-mini/s2?settings=appearance"))
	e.settle()
	e.click("关闭设置")
	e.at("/s/mac-mini/s2")
	e.n.Back()
	e.settle()
	e.at("/")
}

func TestNavigationReplacesThePage(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	e.key(ui.Ctrl, ui.KeyComma)
	e.click("终端")
	e.at("/s/mac-mini/s1?settings=terminal")
	e.has("回滚行数")
	e.click("差异")
	e.at("/s/mac-mini/s1?settings=diffs")
	e.has("词级差异")
	e.n.Back()
	e.settle()
	e.at("/s/mac-mini/s1")

	e.n.Go(nav.Parse("/?settings=nope"))
	e.settle()
	e.has("会话通知")
}

func TestSearchListsRowsByPage(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	e.typeIn("搜索设置", "字号")
	e.has("外观", "界面字号", "代码字号", "终端", "字号")
	if a, b, c := e.y("界面字号"), e.y("代码字号"), e.y("字号"); !(a < b && b < c) {
		t.Errorf("results at %v, %v, %v", a, b, c)
	}
	e.lacks("快捷键")
	e.typeIn("搜索设置", "没有这一项")
	e.has("没有匹配的设置")
	e.typeIn("搜索设置", "回滚")
	e.click("回滚行数")
	e.at("/?row=terminal-scrollback&settings=terminal")
	e.has("快捷键")
	e.lacks("没有匹配的设置")
}

func TestSearchKeysPreviewAndPick(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	e.typeIn("搜索设置", "字号")
	e.at("/?settings=appearance")
	e.key(0, ui.KeyUp)
	e.at("/?settings=terminal")
	e.key(0, ui.KeyDown)
	e.at("/?settings=appearance")
	if err := e.tt.Hover("字号"); err != nil {
		t.Fatal(err)
	}
	e.settle()
	e.at("/?settings=terminal")
	if err := e.tt.Hover("代码字号"); err != nil {
		t.Fatal(err)
	}
	e.settle()
	e.at("/?settings=appearance")
	e.key(0, ui.KeyEnter)
	e.at("/?row=code-font-size&settings=appearance")
	e.has("快捷键")
}

func TestSlashFocusesTheSearch(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	e.key(0, ui.KeySlash)
	if !e.tt.Focused("搜索设置") {
		t.Error("the search lacks the focus")
	}
	e.tt.Resize(700, 800)
	e.settle()
	e.n.Go(nav.Parse("/?settings=chat"))
	e.settle()
	e.key(0, ui.KeySlash)
	if e.tt.Focused("搜索设置") {
		t.Error("the hidden search took the focus")
	}
}

func TestEscapeClosesSettingsButFirstAnOpenSelect(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	e.key(ui.Ctrl, ui.KeyComma)
	e.press(ui.RolePopUpButton, "侧栏分组")
	e.has("状态")
	e.key(0, ui.KeyEscape)
	e.lacks("状态")
	if !e.shown() {
		t.Fatal("Escape closed the settings with the options")
	}
	e.typeIn("搜索设置", "字号")
	e.key(0, ui.KeyEscape)
	if e.shown() {
		t.Error("Escape in the search left the settings shown")
	}
	e.at("/s/mac-mini/s1")
}

func TestRouteRowComesIntoViewLit(t *testing.T) {
	e := window(t, 1200, 500, "/?row=code-wrap&settings=appearance")
	r, ok := e.tt.Find("代码自动换行")
	if !ok || r.Y < 0 || r.Y+r.H > 500 {
		t.Fatalf("the row is at %v", r)
	}
	if d, ok := e.tt.NextTimer(); !ok || d > flashTime {
		t.Errorf("next timer %v %v, want the flash's", d, ok)
	}
	e.tt.Advance(flashTime)
	if _, ok := e.tt.NextTimer(); ok {
		t.Error("still lit")
	}
	// Every row of the index on the pages here is lit as a link names it.
	for _, en := range sections.Entries {
		if _, ok := pages[en.Section]; !ok {
			continue
		}
		e.n.Replace(nav.Route{Settings: en.Section, Row: en.ID})
		e.settle()
		if _, ok := e.tt.NextTimer(); !ok {
			t.Errorf("no row %q on %q", en.ID, en.Section)
		}
		e.tt.Advance(flashTime)
	}
}

func TestNarrowWindow(t *testing.T) {
	e := window(t, 700, 800, "/?settings=general")
	if _, ok := e.tt.Find("搜索设置"); ok {
		t.Error("the navigation shows at 700")
	}
	e.press(ui.RolePopUpButton, "设置页面")
	e.click("外观")
	e.at("/?settings=appearance")

	e = window(t, 390, 844, "/?settings=general")
	if r, _ := e.tt.Find("设置"); r != (ui.Rect{W: 390, H: 844}) {
		t.Errorf("the dialog is %v", r)
	}
	title := e.y("侧栏分组")
	sel, _ := e.tt.AccessByRole(ui.RolePopUpButton, "侧栏分组")
	if sel.Bounds.Y <= title {
		t.Errorf("the select is beside its title at 390: %v, %v", sel.Bounds.Y, title)
	}
	sw, _ := e.tt.AccessByRole(ui.RoleSwitch, "应用内通知")
	if row := e.y("应用内通知"); sw.Bounds.Y > row+20 {
		t.Errorf("the switch went under its title: %v, %v", sw.Bounds.Y, row)
	}
}

func TestControlsSetTheirSettings(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	e.press(ui.RoleSwitch, "隐藏子会话")
	if !e.set.HideChildSessions.Peek() {
		t.Error("the switch set nothing")
	}
	e.press(ui.RolePopUpButton, "侧栏分组")
	e.click("时间")
	if e.set.SidebarGroup.Peek() != settings.GroupTime {
		t.Errorf("the select set %q", e.set.SidebarGroup.Peek())
	}
	if raw, _ := e.st.Local.Get("trizano:settings:v1"); raw != `{"hideChildSessions":true,"sidebarGroup":"time"}` {
		t.Errorf("stored %s", raw)
	}
	if n := e.count("恢复默认"); n != 2 {
		t.Errorf("%d rows offer their default, want 2", n)
	}
	e.click("恢复默认")
	e.click("恢复默认")
	if !e.set.HideChildSessions.IsDefault() || !e.set.SidebarGroup.IsDefault() {
		t.Error("恢复默认 left a setting changed")
	}

	e.n.Replace(nav.Route{Settings: "terminal"})
	e.settle()
	e.click("竖线")
	if e.set.TerminalCursorStyle.Peek() != settings.CursorBar {
		t.Errorf("the segment set %q", e.set.TerminalCursorStyle.Peek())
	}
	e.click("增大")
	before := e.tt.Stats()
	e.click("增大")
	if made := e.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("stepping again made %d nodes", made)
	}
	if e.set.TerminalFontSize.Peek() != 15 {
		t.Errorf("font size %d", e.set.TerminalFontSize.Peek())
	}
	e.typeIn("字体", "  Fira Code  ")
	e.key(0, ui.KeyEnter)
	if e.set.TerminalFontFamily.Peek() != "Fira Code" {
		t.Errorf("font %q", e.set.TerminalFontFamily.Peek())
	}
}

// changed is a value of a setting's type other than v: another choice, one
// more, a name, a host.
func changed(st reflect.Value, v reflect.Value) reflect.Value {
	if choices := st.Elem().FieldByName("Choices"); choices.Len() > 0 {
		for i := range choices.Len() {
			if c := choices.Index(i); !c.Equal(v) {
				return c
			}
		}
	}
	switch v.Kind() {
	case reflect.Bool:
		return reflect.ValueOf(!v.Bool()).Convert(v.Type())
	case reflect.Int:
		return reflect.ValueOf(int(v.Int()) + 1).Convert(v.Type())
	case reflect.String:
		return reflect.ValueOf("Fira Code").Convert(v.Type())
	}
	return reflect.ValueOf(map[string]string{"vps": "me@vps"})
}

func TestEveryRowFollowsItsSetting(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	ids := map[string]string{}
	for _, en := range sections.Entries {
		ids[en.ID] = en.Section
	}
	set := reflect.ValueOf(e.set).Elem()
	for i := range set.NumField() {
		f := set.Type().Field(i)
		if !f.IsExported() || f.Name == "EditorHosts" {
			continue
		}
		id := strings.ToLower(strings.Join(splitWords(f.Name), "-"))
		e.n.Replace(nav.Route{Settings: ids[id]})
		e.settle()
		st := set.Field(i)
		st.MethodByName("Set").Call([]reflect.Value{changed(st, st.MethodByName("Peek").Call(nil)[0])})
		e.settle()
		if n := e.count("恢复默认"); n != 1 {
			t.Errorf("%s on %q: %d rows offer their default", f.Name, ids[id], n)
		}
		e.set.Reset()
		e.settle()
	}
}

// splitWords splits a field's name into its words, an acronym one.
func splitWords(name string) []string {
	var out []string
	start := 0
	for i := 1; i < len(name); i++ {
		upper := func(j int) bool { return name[j] >= 'A' && name[j] <= 'Z' }
		if upper(i) && (!upper(i-1) || i+1 < len(name) && !upper(i+1)) {
			out = append(out, name[start:i])
			start = i
		}
	}
	return append(out, name[start:])
}

func TestRestoreDefaults(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	off := func() bool { a, _ := e.tt.AccessNamed("恢复设备默认设置"); return a.Disabled }
	if !off() {
		t.Error("on with everything default")
	}
	theme.Current().Variant.Set(theme.Ocean)
	e.settle()
	if off() {
		t.Error("off with another preset")
	}
	e.set.CodeWrap.Set(true)
	e.st.Local.Set(ideExtraKey, `{"files.autoSave":"off"}`)
	e.click("恢复设备默认设置")
	e.has("恢复设备默认设置？", "这台设备上的全部设置和主题都会回到默认值，且无法撤销。机器上的设置和新会话的选择不受影响。")
	e.click("取消")
	if !e.set.CodeWrap.Peek() {
		t.Error("取消 restored")
	}
	e.click("恢复设备默认设置")
	e.click("恢复默认")
	if a := theme.Current(); e.set.CodeWrap.Peek() || a.Variant.Peek() != theme.Codex {
		t.Error("not restored")
	}
	if _, ok := e.st.Local.Get(ideExtraKey); ok {
		t.Error("the IDE's extra keys stay")
	}
	if !off() {
		t.Error("on once restored")
	}
}

func TestAppearanceColors(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=appearance")
	a := theme.Current()
	e.click("深色")
	if a.Mode.Peek() != theme.Dark {
		t.Errorf("mode %v", a.Mode.Peek())
	}
	e.click("系统强调色：翠绿")
	if a.Custom.Peek().Accent != "#10b981" {
		t.Errorf("accent %q", a.Custom.Peek().Accent)
	}
	e.click("深海（Ocean）")
	if a.Variant.Peek() != theme.Ocean || a.Custom.Peek() != (theme.Custom{}) {
		t.Errorf("preset %v, custom %v", a.Variant.Peek(), a.Custom.Peek())
	}
	e.typeIn("系统强调色十六进制色值", "#123456")
	if a.Custom.Peek().Accent != "#123456" {
		t.Errorf("typed accent %q", a.Custom.Peek().Accent)
	}
	e.typeIn("系统强调色十六进制色值", "#abc")
	if a.Custom.Peek().Accent != "#123456" {
		t.Error("a short hex applied while typing")
	}
	e.key(0, ui.KeyEnter)
	if a.Custom.Peek().Accent != "#aabbcc" {
		t.Errorf("entered accent %q", a.Custom.Peek().Accent)
	}
	e.typeIn("系统强调色十六进制色值", "zz")
	e.key(0, ui.KeyEnter)
	if v, _ := e.tt.AccessNamed("系统强调色十六进制色值"); v.Value != "#aabbcc" {
		t.Errorf("the field kept %q", v.Value)
	}
	e.click("恢复默认")
	if a.Custom.Peek().Accent != "" {
		t.Error("恢复默认 kept the accent")
	}
	a.Mode.Set(theme.Light)
	e.settle()
	e.has("当前为浅色底色：所有正文与卡片文字自动切换为深墨色显示；选纯黑或深色将自动翻白。")
	e.click("背景底色：纯黑 OLED")
	e.has("当前为深色底色：所有正文、卡片与侧栏文字自动切换为纯白高对比显示。")
}

func TestKeybindingsTable(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=keybindings")
	e.has("通用", "会话", "窗格", "输入框", "终端", "命令面板", "跳转到文件", "终端外", "任何时候")
	if n := e.count("命令面板"); n != 2 {
		t.Errorf("命令面板 %d times, want its two keys", n)
	}
	e.tt.Resize(390, 844)
	e.settle()
	e.lacks("终端外", "任何时候")
}

func TestAutoTitlePerMachine(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=chat")
	e.has("Mac mini · 新会话自动重命名", "VPS · 新会话自动重命名")
	e.lacks("家里电脑 · 新会话自动重命名")
	vps := e.m.Nodes.Peek()[1]
	if e.tt.Checked("启用 VPS 新会话自动命名") {
		t.Error("VPS's naming shows on")
	}
	e.press(ui.RoleSwitch, "启用 VPS 新会话自动命名")
	if vps.Settings.Peek().GetDisableAutoTitle() {
		t.Error("the switch saved nothing")
	}
	mac := e.m.Nodes.Peek()[0]
	if a, _ := e.tt.AccessNamed("保存指令"); !a.Disabled {
		t.Error("保存指令 on with nothing changed")
	}
	e.typeIn("标题生成补充指令（可选）", " 用英文 ")
	e.click("保存指令")
	if got := mac.Settings.Peek().GetTitleInstructions(); got != "用英文" {
		t.Errorf("instructions %q", got)
	}
	e.has("自动命名指令已保存")
	e.click("清空")
	if got := mac.Settings.Peek().GetTitleInstructions(); got != "" {
		t.Errorf("cleared to %q", got)
	}
	for _, n := range e.m.Nodes.Peek() {
		n.Info.Set(&hubv1.Node{Name: "nodes/" + n.ID, Title: n.ID, State: hubv1.NodeState_NODE_STATE_OFFLINE})
	}
	e.settle()
	e.has("没有在线的机器")
}

func TestNewSessionDefaults(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=new-session")
	e.has("Mac mini", "VPS", "mac-mini claude ask", "在这台机器上新建会话时预选这些。新建页上换了选择，这里也跟着变。")
	e.click("换成 Codex")
	if p := e.set.Prefs("mac-mini").Peek(); p.Agent != "codex" || p.Mode != "ask" || p.Plan {
		t.Errorf("prefs %+v", p)
	}
	e.has("mac-mini codex ask")
	e.m.Nodes.Peek()[1].Agents.Set(nil)
	e.settle()
	e.has("这台机器上没有可用的智能体。")
}

func TestEditorHosts(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=editor")
	e.press(ui.RolePopUpButton, "首选编辑器")
	e.click("Zed")
	if e.set.Editor.Peek() != settings.EditorZed {
		t.Errorf("editor %q", e.set.Editor.Peek())
	}
	if f, _ := e.tt.AccessNamed("VPS 的 SSH 主机"); f.Placeholder != "vps" {
		t.Errorf("VPS's placeholder %q", f.Placeholder)
	}
	e.has("这台设备的 SSH 配置里连到 VPS 的主机名或 user@host。VS Code 需要装 Remote-SSH 扩展。")
	e.typeIn("VPS 的 SSH 主机", "me@vps")
	e.key(0, ui.KeyEnter)
	if got := e.set.EditorHosts.Peek(); !reflect.DeepEqual(got, map[string]string{"vps": "me@vps"}) {
		t.Errorf("hosts %v", got)
	}
	e.typeIn("VPS 的 SSH 主机", "")
	e.key(0, ui.KeyEnter)
	if got := e.set.EditorHosts.Peek(); len(got) != 0 {
		t.Errorf("hosts %v", got)
	}
}

func TestHooksOfThePages(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=ide")
	e.click("打开 settings.json")
	e.n.Replace(nav.Route{Settings: "general"})
	e.settle()
	e.click("测试")
	if want := []string{"settings.json", "beep", "notify Trizano 测试通知"}; !slices.Equal(e.log, want) {
		t.Errorf("hooks asked %q, want %q", e.log, want)
	}
	e.has("已发送系统测试通知")
	e.press(ui.RolePopUpButton, "会话通知")
	e.click("提示音")
	e.click("测试")
	e.has("已播放测试提示音")
}

func TestPagesStillToComeSaySo(t *testing.T) {
	for _, sec := range sections.All {
		if _, ok := pages[sec.ID]; ok {
			continue
		}
		e := window(t, 1200, 800, fmt.Sprintf("/?settings=%s", sec.ID))
		e.has("这个页面还在迁移中")
	}
}
