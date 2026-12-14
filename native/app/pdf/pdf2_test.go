//go:build !js

package pdf_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/pdf"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

func waitCondition(t *testing.T, tt *ui.Tester, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		tt.Advance(25 * time.Millisecond)
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
}

func mountViewer(t *testing.T, data []byte, openURL func(string)) (*ui.Tester, *ui.Signal[int], *settings.Settings) {
	t.Helper()
	var ver *ui.Signal[int]
	var set *settings.Settings
	tt := ui.NewTester(func() {
		theme.Use()
		set = settings.Use()
		keys.Root()
		m := state.New()
		act := fixture.NewInstant(m)
		if data != nil {
			fixture.SetFile(act, "mac-mini", "workspaces/trizano", "docs/spec.pdf", string(data))
		}
		ver = ui.NewSignal(0)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			pdf.View(act, pdf.Options{
				Src: func() string {
					return fmt.Sprintf("/nodes/mac-mini/raw?workspace=workspaces%%2Ftrizano&path=docs%%2Fspec.pdf&v=%d", ver.Get())
				},
				Version:       ver.Get,
				Title:         "spec.pdf",
				FallbackLabel: "用本机默认程序打开",
				Fallback:      func() {},
				OpenURL:       openURL,
			})
		})
	}, 960, 720)
	tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked reads: %v", u)
		}
		tt.Close()
	})
	return tt, ver, set
}

func findWordCharRange(pt *pdf.PageText, word string) (int, int, bool) {
	runes := []rune(word)
	for i := 0; i+len(runes) <= len(pt.Chars); i++ {
		ok := true
		for j, r := range runes {
			if pt.Chars[i+j].Rune != r {
				ok = false
				break
			}
		}
		if ok {
			return i, i + len(runes) - 1, true
		}
	}
	return -1, -1, false
}

// 1. Protocol: page text extraction, point hit-testing, range rectangles,
// 2-level bookmark tree, and both annotation + plain-text web links.
func TestProtocolTextBookmarksAndLinks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	doc, err := pdf.Open(ctx, &bytesSource{fixture.SamplePDF()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	if !doc.HasBookmarks() {
		t.Fatal("HasBookmarks = false, want true")
	}

	// Text extraction, hit testing, and range rects on page 1.
	pt, err := doc.PageText(ctx, 0)
	if err != nil {
		t.Fatalf("PageText(0): %v", err)
	}
	full := pt.Text()
	if !strings.Contains(full, "Trizano Native PDF") || !strings.Contains(full, "PDFium") {
		t.Fatalf("unexpected page 1 text: %q", full)
	}
	start, end, ok := findWordCharRange(pt, "PDFium")
	if !ok {
		t.Fatalf("word PDFium not found in page chars")
	}
	rects := pt.Rects(start, end)
	if len(rects) == 0 {
		t.Fatal("Rects for PDFium returned empty")
	}
	r := rects[0]
	if r.Empty() || r.Left < 0 || r.Right > 1 || r.Top < 0 || r.Bottom > 1 {
		t.Fatalf("invalid normalized rect: %+v", r)
	}
	hitIdx, hit := pt.CharAt((r.Left+r.Right)/2, (r.Top+r.Bottom)/2)
	if !hit || hitIdx < start || hitIdx > end {
		t.Fatalf("CharAt center of PDFium = (%d, %v), want in [%d, %d]", hitIdx, hit, start, end)
	}
	if got := pt.SliceText(start, end); got != "PDFium" {
		t.Fatalf("SliceText = %q, want %q", got, "PDFium")
	}

	// SliceText strips C0 control characters (except '\n'), PDFium's U+0002 soft
	// hyphen sentinel, and U+FFFE/U+FFFF noncharacters while normalizing CRLF.
	dirty := &pdf.PageText{Chars: []pdf.TextChar{
		{Rune: 'v'}, {Rune: 'i'}, {Rune: 'b'}, {Rune: 'e'},
		{Rune: 0x0002}, {Rune: 'c'}, {Rune: 'o'}, {Rune: 'd'}, {Rune: 'e'}, {Rune: 'd'},
		{Rune: '\r'}, {Rune: '\n'},
		{Rune: 0x0000}, {Rune: 0xFFFE}, {Rune: 0xFFFF}, {Rune: 'o'}, {Rune: 'k'},
	}}
	if got := dirty.Text(); got != "vibecoded\nok" {
		t.Fatalf("dirty.Text() = %q, want %q", got, "vibecoded\nok")
	}

	// 2-level bookmarks.
	bms, err := doc.Bookmarks(ctx)
	if err != nil {
		t.Fatalf("Bookmarks: %v", err)
	}
	wantBMs := []pdf.Bookmark{
		{Title: "1. Overview", PageIndex: 0, Depth: 0},
		{Title: "1.1 Architecture", PageIndex: 0, Depth: 1},
		{Title: "1.2 Block Cache", PageIndex: 2, Depth: 1},
		{Title: "2. Performance", PageIndex: 1, Depth: 0},
		{Title: "2.1 Transfer Sizes", PageIndex: 1, Depth: 1},
		{Title: "2.2 Verification", PageIndex: 3, Depth: 1},
	}
	if len(bms) != len(wantBMs) {
		t.Fatalf("Bookmarks len = %d (%+v), want %d", len(bms), bms, len(wantBMs))
	}
	for i, w := range wantBMs {
		if bms[i] != w {
			t.Errorf("bookmark[%d] = %+v, want %+v", i, bms[i], w)
		}
	}

	// Both annotation links (internal GoTo + external URI) and plain-text web link.
	links, err := doc.PageLinks(ctx, 0)
	if err != nil {
		t.Fatalf("PageLinks(0): %v", err)
	}
	var gotGoTo, gotAnnotURI, gotPlainURI bool
	for _, lk := range links {
		if len(lk.Rects) == 0 {
			t.Errorf("link %+v has no rects", lk)
		}
		switch {
		case lk.Kind == pdf.LinkGoTo && lk.PageIndex == 2:
			gotGoTo = true
		case lk.Kind == pdf.LinkURI && lk.URL == "https://example.com/trizano-docs":
			gotAnnotURI = true
		case lk.Kind == pdf.LinkURI && lk.URL == "https://example.com/plain-guide":
			gotPlainURI = true
		}
	}
	if !gotGoTo || !gotAnnotURI || !gotPlainURI {
		t.Fatalf("missing link types: goto=%v annotURI=%v plainURI=%v; links=%+v", gotGoTo, gotAnnotURI, gotPlainURI, links)
	}
}

// 2. UI selection & copy: drag-select text and copy to clipboard; double-click
// selects a single word.
func TestSelectionAndCopy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	doc, err := pdf.Open(ctx, &bytesSource{fixture.SamplePDF()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	pt, err := doc.PageText(ctx, 0)
	doc.Close()
	if err != nil {
		t.Fatalf("PageText: %v", err)
	}

	tt, _, _ := mountViewer(t, nil, nil)
	waitCondition(t, tt, 3*time.Second, "page 1 ready", func() bool {
		return tt.HasText("1 / 4")
	})
	// Allow lazy page 1 text/links load to complete after initial render.
	tt.Advance(250 * time.Millisecond)

	pageBox, ok := tt.Find("第 1 页")
	if !ok {
		t.Fatalf("page 1 box not found")
	}

	// Drag-select "Trizano Native" and copy with Cmd/Ctrl+C.
	sIdx, eIdx, ok := findWordCharRange(pt, "Trizano Native")
	if !ok {
		t.Fatal("Trizano Native not found in sample page 1")
	}
	firstBox := pt.Chars[sIdx].Box
	lastBox := pt.Chars[eIdx].Box
	from := ui.Point{
		X: pageBox.X + (firstBox.Left+firstBox.Right)/2*pageBox.W,
		Y: pageBox.Y + (firstBox.Top+firstBox.Bottom)/2*pageBox.H,
	}
	to := ui.Point{
		X: pageBox.X + (lastBox.Left+lastBox.Right)/2*pageBox.W,
		Y: pageBox.Y + (lastBox.Top+lastBox.Bottom)/2*pageBox.H,
	}
	tt.Drag(from, to)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != "Trizano Native" {
		t.Fatalf("drag copy clipboard = %q, want %q", got, "Trizano Native")
	}

	// Double-click "PDFium" and copy -> clipboard holds just that word.
	wStart, wEnd, ok := findWordCharRange(pt, "PDFium")
	if !ok {
		t.Fatal("PDFium not found in sample page 1")
	}
	wr := pt.Rects(wStart, wEnd)[0]
	wordPt := ui.Point{
		X: pageBox.X + (wr.Left+wr.Right)/2*pageBox.W,
		Y: pageBox.Y + (wr.Top+wr.Bottom)/2*pageBox.H,
	}
	tt.SetClipboard("")
	tt.ClickCount(wordPt, 2)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != "PDFium" {
		t.Fatalf("double-click clipboard = %q, want %q", got, "PDFium")
	}

	// Pinning check: even with a tiny meta cache cap, scrolling away to load other
	// pages must not evict the selected page before copying.
	prevMetaCap := *pdf.TestMaxMetaBytes
	*pdf.TestMaxMetaBytes = 1
	t.Cleanup(func() { *pdf.TestMaxMetaBytes = prevMetaCap })
	if err := tt.Click("页码"); err != nil {
		t.Fatalf("click page pill: %v", err)
	}
	tt.Frame()
	tt.Type("4")
	tt.Key(0, ui.KeyEnter)
	waitCondition(t, tt, 2*time.Second, "jumped to page 4", func() bool {
		return tt.HasText("4 / 4")
	})
	tt.Advance(250 * time.Millisecond)
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != "PDFium" {
		t.Fatalf("clipboard after scrolling away with tiny meta cap = %q, want %q", got, "PDFium")
	}
}

func regionDiffers(a, b *image.RGBA, r ui.Rect) bool {
	bounds := a.Bounds()
	x0 := max(bounds.Min.X, int(r.X))
	y0 := max(bounds.Min.Y, int(r.Y))
	x1 := min(bounds.Max.X, int(r.X+r.W))
	y1 := min(bounds.Max.Y, int(r.Y+r.H))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return true
			}
		}
	}
	return false
}

// 3. Search: typing query shows "第 1 个，共 N 个", Enter advances and scrolls to
// target page, changing query drops old results, closing bar clears highlights.
func TestSearchBarAndHighlights(t *testing.T) {
	tt, _, _ := mountViewer(t, nil, nil)
	waitCondition(t, tt, 3*time.Second, "page 1 ready", func() bool {
		return tt.HasText("1 / 4")
	})

	// Focus viewer and open search bar via Ctrl/Cmd+F.
	page1, ok := tt.Find("第 1 页")
	if !ok {
		t.Fatal("page 1 box not found")
	}
	tt.ClickAt(ui.Point{X: page1.X + 10, Y: page1.Y + 10})
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("PDFium")

	// SamplePDF contains "PDFium" 4 times: twice on page 1, once on page 3, once on page 4.
	waitCondition(t, tt, 3*time.Second, "search results for PDFium", func() bool {
		return tt.HasText("第 1 个，共 4 个")
	})

	// Press Enter twice: hit 2 (page 1) -> hit 3 (page 3), scrolling to page 3.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("第 2 个，共 4 个") {
		t.Fatalf("after 1st Enter expected 第 2 个，共 4 个; texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	waitCondition(t, tt, 2*time.Second, "scroll to page 3 match", func() bool {
		return tt.HasText("第 3 个，共 4 个") && tt.HasText("3 / 4")
	})

	// Change query to "Verification" (only on page 4) -> old results gone.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Verification")
	waitCondition(t, tt, 3*time.Second, "search results for Verification", func() bool {
		return tt.HasText("第 1 个，共 1 个") && tt.HasText("4 / 4")
	})
	if tt.HasText("共 4 个") {
		t.Fatalf("stale result count still visible: %q", tt.Texts())
	}

	page4Box, ok := tt.Find("第 4 页")
	if !ok {
		t.Fatal("page 4 box not found")
	}
	// Ensure page 4 bitmap is rendered before comparing pixels with/without highlight.
	tt.Advance(200 * time.Millisecond)
	withHighlight := tt.Image()

	// Close search bar with Escape -> bar closes and highlight overlay disappears.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("第 1 个，共 1 个") {
		t.Fatalf("search status still visible after Escape: %q", tt.Texts())
	}
	withoutHighlight := tt.Image()
	if !regionDiffers(withHighlight, withoutHighlight, page4Box) {
		t.Fatal("closing search bar did not clear highlight pixels on page 4")
	}

	// Verify total hit cap stops scanning and displays "共 N+ 个".
	// Starting from page 4, outward search hits page 4 first, then inserts page 3
	// ahead of it and stops at the cap of 2 -> "第 2 个，共 2+ 个".
	prevCap := *pdf.TestMaxTotalSearchHits
	*pdf.TestMaxTotalSearchHits = 2
	t.Cleanup(func() { *pdf.TestMaxTotalSearchHits = prevCap })
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("PDFium")
	waitCondition(t, tt, 3*time.Second, "capped search status", func() bool {
		return tt.HasText("第 2 个，共 2+ 个")
	})
}

// 4. Bookmarks: clicking a 2nd-level bookmark updates page number; PDF without
// bookmarks hides the "目录" toggle.
func TestBookmarksAndNoBookmarkPDF(t *testing.T) {
	tt, _, set := mountViewer(t, nil, nil)
	waitCondition(t, tt, 3*time.Second, "page 1 ready", func() bool {
		return tt.HasText("1 / 4")
	})

	if err := tt.Click("目录"); err != nil {
		t.Fatalf("click TOC toggle: %v", err)
	}
	waitCondition(t, tt, 3*time.Second, "2nd-level bookmark visible", func() bool {
		return tt.HasText("1.2 Block Cache")
	})
	// On page 1, only the last bookmark with target <= page 1 ("1.1 Architecture")
	// is highlighted, not both "1. Overview" and "1.1 Architecture".
	ov, ok1 := tt.AccessNamed("1. Overview")
	arch, ok2 := tt.AccessNamed("1.1 Architecture")
	if !ok1 || !ok2 || ov.Selected || !arch.Selected {
		t.Fatalf("page 1 TOC active state: Overview.Selected=%v Architecture.Selected=%v, want false/true", ov.Selected, arch.Selected)
	}
	// Collapsing "1. Overview" transfers the active highlight up to the collapsed parent.
	if err := tt.Click("展开或折叠 1. Overview"); err != nil {
		t.Fatalf("collapse 1. Overview: %v", err)
	}
	tt.Frame()
	if ov, ok := tt.AccessNamed("1. Overview"); !ok || !ov.Selected {
		t.Fatalf("collapsed parent 1. Overview should be highlighted: ok=%v selected=%v", ok, ov.Selected)
	}
	// Re-expand and click the 2nd-level item -> jumps to page 3.
	if err := tt.Click("展开或折叠 1. Overview"); err != nil {
		t.Fatalf("expand 1. Overview: %v", err)
	}
	tt.Frame()
	if err := tt.Click("1.2 Block Cache"); err != nil {
		t.Fatalf("click 2nd-level bookmark: %v", err)
	}
	waitCondition(t, tt, 2*time.Second, "page jumped to 3 / 4", func() bool {
		return tt.HasText("3 / 4")
	})

	// Keyboard check (Item 12): PageDown turns exactly one page (3 -> 4), and
	// rebinding pdf.pageDown stops PageDown and runs on the new key.
	if err := tt.Focus("第 3 页"); err != nil {
		// Focus viewer root by clicking blank margin on page 3.
		if p3, ok := tt.Find("第 3 页"); ok {
			tt.ClickAt(ui.Point{X: p3.X + 4, Y: p3.Y + 4})
			tt.Frame()
		}
	}
	tt.Key(0, ui.KeyPageDown)
	waitCondition(t, tt, 2*time.Second, "PageDown advanced 1 page to 4 / 4", func() bool {
		return tt.HasText("4 / 4")
	})
	tt.Key(0, ui.KeyHome)
	waitCondition(t, tt, 2*time.Second, "Home jumped to 1 / 4", func() bool {
		return tt.HasText("1 / 4")
	})
	// Rebind pdf.pageDown to "j" via settings -> old PageDown stops working, new "j" works.
	prevKB := set.Keybindings.Peek()
	set.Keybindings.Set(keys.Current().Set(keys.PDFPageDown, "j"))
	t.Cleanup(func() { set.Keybindings.Set(prevKB) })
	tt.Frame()
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	if !tt.HasText("1 / 4") {
		t.Fatalf("old PageDown key still turned page after rebind: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyJ)
	waitCondition(t, tt, 2*time.Second, "rebound key j advanced to 2 / 4", func() bool {
		return tt.HasText("2 / 4")
	})

	// PDF without bookmarks hides the "目录" toggle button.
	plain := fixture.BuildSimplePDF([][2]float64{{595, 842}}, "No Bookmarks")
	tt2, _, _ := mountViewer(t, plain, nil)
	waitCondition(t, tt2, 3*time.Second, "plain PDF ready", func() bool {
		return tt2.HasText("1 / 1")
	})
	if _, ok := tt2.Find("目录"); ok {
		t.Fatal("TOC toggle should be hidden for a PDF without bookmarks")
	}
}

// 5. Links: clicking internal link jumps pages; clicking external URL invokes
// the URL opener callback (recorded in test).
func TestLinksInternalAndExternal(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	doc, err := pdf.Open(ctx, &bytesSource{fixture.SamplePDF()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	links, err := doc.PageLinks(ctx, 0)
	doc.Close()
	if err != nil {
		t.Fatalf("PageLinks: %v", err)
	}

	var gotoRect, annotURIRect, plainURIRect pdf.NormRect
	for _, lk := range links {
		switch {
		case lk.Kind == pdf.LinkGoTo && lk.PageIndex == 2:
			gotoRect = lk.Rects[0]
		case lk.Kind == pdf.LinkURI && lk.URL == "https://example.com/trizano-docs":
			annotURIRect = lk.Rects[0]
		case lk.Kind == pdf.LinkURI && lk.URL == "https://example.com/plain-guide":
			plainURIRect = lk.Rects[0]
		}
	}
	if gotoRect.Empty() || annotURIRect.Empty() || plainURIRect.Empty() {
		t.Fatalf("missing link rects: goto=%+v annot=%+v plain=%+v", gotoRect, annotURIRect, plainURIRect)
	}

	var opened []string
	tt, _, _ := mountViewer(t, nil, func(u string) { opened = append(opened, u) })
	waitCondition(t, tt, 3*time.Second, "page 1 ready", func() bool {
		return tt.HasText("1 / 4")
	})
	tt.Advance(250 * time.Millisecond)

	// Scroll page 1 down slightly so all three links in section 3 are inside the 720-DIP viewport.
	listBox, ok := tt.Find("PDF预览")
	if !ok {
		t.Fatal("PDF list not found")
	}
	tt.Scroll(ui.Point{X: listBox.X + listBox.W/2, Y: listBox.Y + listBox.H/2}, 0, 260)
	tt.Frame()

	page1, ok := tt.Find("第 1 页")
	if !ok {
		t.Fatal("page 1 box not found")
	}
	centerOf := func(nr pdf.NormRect) ui.Point {
		return ui.Point{
			X: page1.X + (nr.Left+nr.Right)/2*page1.W,
			Y: page1.Y + (nr.Top+nr.Bottom)/2*page1.H,
		}
	}

	// Click annotation external link and plain-text web link.
	tt.ClickAt(centerOf(annotURIRect))
	tt.Advance(500 * time.Millisecond)
	tt.ClickAt(centerOf(plainURIRect))
	tt.Advance(500 * time.Millisecond)
	if len(opened) != 2 || opened[0] != "https://example.com/trizano-docs" || opened[1] != "https://example.com/plain-guide" {
		t.Fatalf("opened URLs = %v, want both external links", opened)
	}

	// Click internal GoTo link -> jumps from page 1 to page 3.
	tt.ClickAt(centerOf(gotoRect))
	waitCondition(t, tt, 2*time.Second, "internal link jumped to page 3", func() bool {
		return tt.HasText("3 / 4")
	})
}

// 6. Password: encrypted PDF shows "密码不对" on wrong password and opens on
// the right password.
func TestPasswordProtectedPDF(t *testing.T) {
	const secret = "trizano-pdf2!"
	enc := fixture.BuildEncryptedPDF([][2]float64{{595, 842}, {595, 842}}, "Confidential", secret)

	tt, ver, _ := mountViewer(t, enc, nil)
	waitCondition(t, tt, 3*time.Second, "password prompt", func() bool {
		return tt.HasText("此 PDF 受密码保护")
	})
	if !tt.HasText("用本机默认程序打开") {
		t.Fatalf("fallback button missing on password prompt: %q", tt.Texts())
	}

	// Submit wrong password -> shows "密码不对".
	tt.Type("wrong-pass")
	tt.Key(0, ui.KeyEnter)
	waitCondition(t, tt, 3*time.Second, "wrong password message", func() bool {
		return tt.HasText("密码不对")
	})

	// Replace with right password -> document opens.
	if err := tt.Focus("PDF 密码"); err != nil {
		t.Fatalf("focus password input: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(secret)
	if err := tt.Click("打开"); err != nil {
		t.Fatalf("click open button: %v", err)
	}
	waitCondition(t, tt, 3*time.Second, "encrypted PDF opened", func() bool {
		return tt.HasText("1 / 2")
	})

	// Reloading the same file (Version increment) reuses the in-memory password
	// without prompting again.
	ver.Set(1)
	waitCondition(t, tt, 3*time.Second, "encrypted PDF reloaded without re-prompting", func() bool {
		return tt.HasText("1 / 2") && !tt.HasText("此 PDF 受密码保护")
	})
}

type asyncScope struct {
	c   *ui.Context
	ctx context.Context
}

func (s asyncScope) Post(fn func()) {
	s.c.Post(func() {
		if s.ctx.Err() == nil {
			fn()
		}
	})
}

func (s asyncScope) Do(fn func(ctx context.Context) error, done func(err error)) func() {
	ctx, cancel := context.WithCancel(s.ctx)
	go func() {
		err := fn(ctx)
		s.c.Post(func() {
			if ctx.Err() == nil && done != nil {
				done(err)
			}
		})
	}()
	return cancel
}

type slowHubActions struct {
	state.Actions
	hub *state.HubClients
	c   *ui.Context
	ctx context.Context
}

func (s slowHubActions) Hub() *state.HubClients { return s.hub }

func (s slowHubActions) Scope() state.Scope {
	ctx, cancel := context.WithCancel(s.ctx)
	ui.OnCleanup(cancel)
	return asyncScope{c: s.c, ctx: ctx}
}

// buildLargeTextPDF builds a > 2 MiB PDF where each page has a large content
// stream so scanning pages over a throttled HTTP Range server takes real time.
func buildLargeTextPDF(pageCount int) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	totalObjs := 3 + 2*pageCount
	offsets := make([]int, totalObjs+1)
	writeObj := func(id int, body string) {
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
	}
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	var kids strings.Builder
	for i := range pageCount {
		if i > 0 {
			kids.WriteByte(' ')
		}
		fmt.Fprintf(&kids, "%d 0 R", 4+i)
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), pageCount))
	writeObj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := range pageCount {
		pageID := 4 + i
		contentID := 4 + pageCount + i
		writeObj(pageID, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >> >> >>",
			contentID,
		))
	}
	padding := "%" + strings.Repeat("X", 90<<10) + "\n"
	for i := range pageCount {
		contentID := 4 + pageCount + i
		stream := fmt.Sprintf("BT /F1 14 Tf 50 760 Td (Preemption Page %d) Tj ET\n%s", i+1, padding)
		writeObj(contentID, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	}
	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", totalObjs+1)
	for id := 1; id <= totalObjs; id++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, xrefPos)
	return buf.Bytes()
}

// 7. Render preemption: scrolling/jumping to a distant page while a multi-page
// search is running renders that page before search finishes.
func TestRenderPreemptsRunningSearch(t *testing.T) {
	const totalPages = 36
	big := buildLargeTextPDF(totalPages)

	modTime := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(18 * time.Millisecond)
		w.Header().Set("ETag", fmt.Sprintf(`W/"%d"`, len(big)))
		http.ServeContent(w, r, "big.pdf", modTime, bytes.NewReader(big))
	}))
	defer srv.Close()

	var mu sync.Mutex
	renderedTarget := false
	targetRenderedBeforeSearchDone := false
	var tt *ui.Tester

	prevHook := *pdf.TestOnPageRendered
	*pdf.TestOnPageRendered = func(pageIdx int) {
		if pageIdx == 29 { // 0-based page 30
			mu.Lock()
			if !renderedTarget {
				renderedTarget = true
				targetRenderedBeforeSearchDone = tt != nil && !tt.HasText("无结果")
			}
			mu.Unlock()
		}
	}
	t.Cleanup(func() { *pdf.TestOnPageRendered = prevHook })

	tt = ui.NewTester(func() {
		theme.Use()
		m := state.New()
		base := fixture.NewInstant(m)
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		act := slowHubActions{
			Actions: base,
			hub:     &state.HubClients{URL: srv.URL, HTTP: srv.Client()},
			c:       ui.Current(),
			ctx:     ctx,
		}
		ver := ui.NewSignal(0)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			pdf.View(act, pdf.Options{
				Src:           func() string { return "/big.pdf" },
				Version:       ver.Get,
				Title:         "big.pdf",
				FallbackLabel: "用本机默认程序打开",
				Fallback:      func() {},
			})
		})
	}, 960, 720)
	tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked reads: %v", u)
		}
		tt.Close()
	})

	waitCondition(t, tt, 5*time.Second, "36-page PDF ready", func() bool {
		return tt.HasText("1 / 36")
	})

	// Start searching a term absent from all 36 pages so search scans every page.
	page1, ok := tt.Find("第 1 页")
	if !ok {
		t.Fatal("page 1 box not found")
	}
	tt.ClickAt(ui.Point{X: page1.X + 10, Y: page1.Y + 10})
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("nonexistent-preemption-needle")
	waitCondition(t, tt, 2*time.Second, "search in progress", func() bool {
		return tt.HasText("搜索中…")
	})

	// While search is still scanning pages, jump directly to page 30.
	if err := tt.Click("页码"); err != nil {
		t.Fatalf("click page pill: %v", err)
	}
	tt.Frame()
	tt.Type("30")
	tt.Key(0, ui.KeyEnter)

	waitCondition(t, tt, 5*time.Second, "page 30 rendered", func() bool {
		mu.Lock()
		done := renderedTarget
		mu.Unlock()
		return done
	})

	mu.Lock()
	preempted := targetRenderedBeforeSearchDone
	mu.Unlock()
	if !preempted {
		t.Fatal("page 30 rendered only after 36-page search finished; expected render to preempt search")
	}

	// Let the background search finish cleanly to verify it still completes.
	waitCondition(t, tt, 10*time.Second, "search completion", func() bool {
		return tt.HasText("无结果")
	})
}
