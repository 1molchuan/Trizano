package webannotations

// The web notes, as a user sees them (each test is one line of it):
//
//  1. The cases of web/src/lib/webAnnotations.test.ts: the notes go before
//     the words, an element's with its source and selector, a region's with
//     what it hit, body and html left out, the screenshots numbered as they
//     go (TestFormatsElementAndRegionNotes).
//  2. With no note the dock shows nothing (TestNoNotesNoDock).
//  3. A note's card tells its number, what it is of, where it is and the
//     comment; a region's card its size and, with no ancestor worth naming,
//     how many elements it holds (TestCardTexts).
//  4. A note's screenshot shows on its card, and its button takes the
//     screenshot off the note, which stays (TestScreenshotGoesAlone).
//  5. A card's cross lets its note go, the rest renumbered, and no card of
//     the others is made again (TestRemoveRenumbers).
//  6. With more than one note, 清空批注 lets them all go (TestClear).
//  7. The notes of a message go with it, their screenshots before its own
//     attachments, and notes taken meanwhile stay (TestOutgoing).

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "webannotations-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const scope = "mac-mini/sessions/s1"

var button = Annotation{
	TabName: "tabs/t1", URL: "http://localhost:5733/settings", ViewportW: 1280, ViewportH: 800, DPR: 2,
	Bounds: Rect{100, 200, 96, 36},
	Element: &Element{Tag: "button", Text: "保存设置", Selector: "#settings-modal > footer > button:nth-of-type(2)",
		Component: "SettingsFooter", Source: "src/components/SettingsModal.tsx:142"},
	Comment:    "按钮右边距太窄",
	Attachment: &Attachment{ID: "att-1", Name: "annotation.png", MimeType: "image/png", Size: 1234}, IncludeScreenshot: true,
}

var card_ = Annotation{
	TabName: "tabs/t1", URL: "http://localhost:5733/settings", ViewportW: 1280, ViewportH: 800, DPR: 2,
	Bounds:           Rect{40, 80, 320, 180},
	AncestorSelector: "div.pricing-card",
	Items:            []Element{{Tag: "h3", Text: "Pro"}, {Tag: "span", Text: "$20"}, {Tag: "button", Text: "升级"}},
	Comment:          "垂直居中对齐一下",
	Attachment:       &Attachment{ID: "att-2", Name: "annotation.png", MimeType: "image/png", Size: 2345}, IncludeScreenshot: true,
}

var body_ = Annotation{
	TabName: "tabs/t1", URL: "http://localhost:5733/settings", ViewportW: 1280, ViewportH: 800, DPR: 2,
	Bounds:           Rect{10, 10, 200, 100},
	AncestorSelector: "body",
	Items:            []Element{{Tag: "h1", Text: "标题"}},
	Comment:          "字号偏大",
}

func TestFormatsElementAndRegionNotes(t *testing.T) {
	text, shots := ForPrompt([]*Annotation{&button, &card_, &body_}, "请按上面修改")
	if len(shots) != 2 || shots[0].ID != "att-1" || shots[1].ID != "att-2" {
		t.Errorf("shots %+v", shots)
	}
	want := "[网页批注] http://localhost:5733/settings (1280×800@2x)\n\n" +
		"#1 <button> \"保存设置\"（见附图 #1）\n" +
		"- 源码：src/components/SettingsModal.tsx:142 (SettingsFooter)\n" +
		"- 选择器：#settings-modal > footer > button:nth-of-type(2)\n" +
		"- 意见：按钮右边距太窄\n\n" +
		"#2 [框选区域 320×180]（见附图 #2）\n" +
		"- 命中：div.pricing-card（h3 \"Pro\"、span \"$20\"、button \"升级\"）\n" +
		"- 意见：垂直居中对齐一下\n\n" +
		"#3 [框选区域 200×100]\n" +
		"- 命中：h1 \"标题\"\n" +
		"- 意见：字号偏大\n\n" +
		"请按上面修改"
	if text != want {
		t.Errorf("got\n%s\nwant\n%s", text, want)
	}
}

// rig is a dock over the sample data, whose node answers off the main
// thread.
type rig struct {
	t   *testing.T
	tt  *ui.Tester
	act state.Actions
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		store.Use()
		m := state.New()
		r.act = fixture.Async(fixture.NewInstant(m))
		Clear(scope)
		ui.Column().Children(func() { Dock(m, r.act, m.Session(state.SessionKey{Node: "mac-mini", Session: "s1"})) })
	}, 800, 300)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(r.tt.Close)
	r.tt.Frame()
	return r
}

// add takes a note, and shows it.
func (r *rig) add(a Annotation) {
	Add(scope, a)
	r.tt.Frame()
}

func (r *rig) has(text string) bool { return r.tt.HasText(text) }

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

// named says an element of the label shows.
func (r *rig) named(label string) bool {
	_, ok := r.tt.AccessNamed(label)
	return ok
}

func TestNoNotesNoDock(t *testing.T) {
	r := newRig(t)
	if r.named("待发送的网页批注") {
		t.Error("the dock shows with no note")
	}
	r.add(button)
	if !r.named("待发送的网页批注") {
		t.Error("the dock does not show a note")
	}
}

func TestCardTexts(t *testing.T) {
	r := newRig(t)
	r.add(button)
	r.add(card_)
	r.add(body_)
	for _, text := range []string{`<button> "保存设置"`, "src/components/SettingsModal.tsx:142", "按钮右边距太窄",
		"框选区域 320×180", "div.pricing-card", "框选区域 200×100", "1 个元素", "字号偏大"} {
		if !r.has(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
}

func TestScreenshotGoesAlone(t *testing.T) {
	r := newRig(t)
	r.add(button)
	for range 400 {
		r.tt.Frame()
		if r.named("移除批注 #1 的截图") {
			break
		}
		time.Sleep(time.Millisecond)
	}
	r.click("移除批注 #1 的截图")
	if r.named("移除批注 #1 的截图") || !r.has("按钮右边距太窄") {
		t.Errorf("the screenshot stays, or the note went: %q", r.tt.Texts())
	}
	if got := Of(scope).Peek(); len(got) != 1 || got[0].IncludeScreenshot {
		t.Errorf("notes %+v", got)
	}
}

func TestRemoveRenumbers(t *testing.T) {
	r := newRig(t)
	r.add(button)
	r.add(card_)
	r.add(body_)
	before := r.tt.Stats()
	r.click("删除网页批注 #2")
	if r.has("垂直居中对齐一下") || !r.has("按钮右边距太窄") || !r.has("字号偏大") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	if !r.named("删除网页批注 #2") || r.named("删除网页批注 #3") {
		t.Error("the cards were not renumbered")
	}
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a note went and %d nodes were made", made)
	}
}

func TestClear(t *testing.T) {
	r := newRig(t)
	r.add(button)
	if r.has("清空批注") {
		t.Error("clearing is offered for one note")
	}
	r.add(body_)
	r.click("清空批注")
	if r.named("待发送的网页批注") || len(Of(scope).Peek()) != 0 {
		t.Error("the notes stay")
	}
}

func TestOutgoing(t *testing.T) {
	r := newRig(t)
	r.add(card_)
	r.add(body_)
	text, shots, sent := Outgoing(scope, "好")
	if len(shots) != 1 || shots[0] != "att-2" || text == "好" {
		t.Errorf("shots %v, text %q", shots, text)
	}
	r.add(button)
	sent()
	r.tt.Frame()
	if got := Of(scope).Peek(); len(got) != 1 || got[0].Element == nil {
		t.Errorf("after sending: %+v", got)
	}
}
