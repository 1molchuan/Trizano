package editor_test

// The language server's inlay hints (inlayhints.go), over the fixture's
// gopls, which gives a type after each name ":=" declares and the names of
// the parameters of the calls of the workspace's functions. Each line is
// tested by the test named after it.
//
//  1. With the setting off nothing is asked; turned on, the hints show.
//     TestInlayHintsAskedWhenOn
//  2. Only the lines in view and a screen about them are asked for, again
//     after a scroll past them and after an edit. TestInlayHintsOfTheLinesInView
//  3. While the hints of an edit are asked for, those shown stay, moved with
//     the text, as the end of the caret's line changes. TestInlayHintsStayWhileAsked
//  4. The hints and the problem at the end of a line show together.
//     TestInlayHintsBesideTheLineEnd
//  5. A large file asks for none. TestNoInlayHintsOfALargeFile
//  6. A node too old for them is asked once, quietly. TestInlayHintsOfAnOldNode

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// hintsFile calls add on line 6 (from 1): its hints are ": int" after x and
// "a: ", "b: " before the arguments.
const hintsFile = "package main\n\nfunc add(a, b int) int { return a + b }\n\nfunc main() {\n\tx := add(1, 2)\n\tprintln(x)\n}\n"

// hinted opens text as main.go, the setting of the hints on unless off.
func hinted(t *testing.T, text string, off bool, before func(act state.Actions)) *lsBench {
	b := openLanguage(t, mainPath, func(act state.Actions) {
		fixture.SetFile(act, node, workspace, mainPath, text)
		if before != nil {
			before(act)
		}
	})
	b.set.EditorInlayHints.Set(!off)
	t.Cleanup(func() { b.set.EditorInlayHints.Set(false) })
	return b
}

// hints are the inlay hints shown, by offset, and the end of the caret's line.
func (b *lsBench) hints() (map[int]string, string) { return editor.ShownInlays(b.h) }

// hintCalls are the calls of the hints the node had.
func (b *lsBench) hintCalls() []string {
	calls, _ := fixture.LanguageCalls(b.act, node)
	return slices.DeleteFunc(calls, func(c string) bool { return !strings.Contains(c, "inlayHints") })
}

// rest runs the window's time past the wait before asking.
func (b *lsBench) rest() { b.tt.Advance(2 * 300 * time.Millisecond) }

// wait runs frames until cond holds, for ten seconds at most, as a slow
// node answers.
func (b *lsBench) wait(what string, cond func() bool) {
	b.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		b.tt.Frame()
		if cond() {
			return
		}
	}
	b.t.Fatalf("%s never; calls %q", what, b.hintCalls())
}

// at6 are the offsets of the hints of hintsFile.
var at6 = func() map[int]string {
	line := strings.Index(hintsFile, "\tx := ")
	return map[int]string{line + 2: ": int", line + 10: "a: ", line + 13: "b: "}
}()

func TestInlayHintsAskedWhenOn(t *testing.T) {
	b := hinted(t, hintsFile, true, nil)
	b.rest()
	if asked := b.hintCalls(); len(asked) != 0 {
		t.Fatalf("asked with the setting off: %q", asked)
	}
	b.set.EditorInlayHints.Set(true)
	b.until("the hints", func() bool { h, _ := b.hints(); return fmt.Sprint(h) == fmt.Sprint(at6) })
	b.set.EditorInlayHints.Set(false)
	b.tt.Frame()
	if h, _ := b.hints(); len(h) != 0 {
		t.Fatalf("hints left once off: %v", h)
	}
}

func TestInlayHintsOfTheLinesInView(t *testing.T) {
	text := "package main\n\nfunc add(a, b int) int { return a + b }\n\nfunc main() {\n" + strings.Repeat("\tx := add(1, 2)\n", 400) + "}\n"
	b := hinted(t, text, false, nil)
	b.until("the hints", func() bool { h, _ := b.hints(); return len(h) > 0 })
	var first, last int
	fmt.Sscanf(b.hintCalls()[0], "inlayHints %d-%d", &first, &last)
	shown, shownLast := editor.ShownState(b.h).VisibleLines()
	n := shownLast - shown + 1
	if first != 0 || last != shownLast+n || shownLast < 20 || last > 200 {
		t.Fatalf("asked %q with lines %d to %d in view", b.hintCalls(), shown, shownLast)
	}
	if h, _ := b.hints(); len(h) != 3*(last-4) {
		t.Fatalf("%d hints of the lines to %d", len(h), last)
	}

	// Within what was asked: nothing more; past it: the lines about the view.
	b.tt.Scroll(ui.Point{X: 400, Y: 400}, 0, float32(n/2)*20)
	b.rest()
	if len(b.hintCalls()) != 1 {
		t.Fatalf("asked again within the lines asked for: %q", b.hintCalls())
	}
	b.tt.Scroll(ui.Point{X: 400, Y: 400}, 0, float32(4*n)*20)
	b.until("asked after the scroll", func() bool { return len(b.hintCalls()) == 2 })
	shown, shownLast = editor.ShownState(b.h).VisibleLines()
	fmt.Sscanf(b.hintCalls()[1], "inlayHints %d-%d", &first, &last)
	if first != shown-n || last != shownLast+n {
		t.Fatalf("asked %q with lines %d to %d in view", b.hintCalls(), shown, shownLast)
	}

	// An edit asks again, of the text it made.
	b.at(shown+2, 1)
	b.tt.Type("y")
	b.until("asked after the edit", func() bool { return len(b.hintCalls()) == 3 })
	if !strings.HasSuffix(b.hintCalls()[2], " 2") {
		t.Fatalf("asked %q, not of the second version", b.hintCalls())
	}
}

func TestInlayHintsStayWhileAsked(t *testing.T) {
	b := hinted(t, hintsFile, false, nil)
	b.until("the hints", func() bool { h, _ := b.hints(); return fmt.Sprint(h) == fmt.Sprint(at6) })

	fixture.SlowAnswers(b.act, node, 1500*time.Millisecond)
	b.at(6, 1)
	b.tt.Type("yy")
	b.rest()
	// The line's end says it changed, before the server says of the hints:
	// those shown stay with it, moved with the text.
	moved := map[int]string{}
	for off, hint := range at6 {
		moved[off+2] = hint
	}
	if h, end := b.hints(); fmt.Sprint(h) != fmt.Sprint(moved) || end == "" || len(b.hintCalls()) != 1 {
		t.Fatalf("hints %v, want %v, beside %q; calls %q", h, moved, end, b.hintCalls())
	}
	b.wait("the hints of the edit", func() bool {
		return slices.ContainsFunc(b.hintCalls(), func(c string) bool { return strings.HasSuffix(c, mainPath+" 2") })
	})
	b.wait("their answer", func() bool { h, _ := b.hints(); return fmt.Sprint(h) == fmt.Sprint(moved) })
}

func TestInlayHintsBesideTheLineEnd(t *testing.T) {
	b := hinted(t, strings.Replace(hintsFile, "add(1, 2)", "add(1, ERROR)", 1), false, nil)
	b.at(6, 1)
	b.until("the hints and the problem", func() bool {
		h, end := b.hints()
		return len(h) == 3 && strings.Contains(end, "未定义：ERROR")
	})
}

func TestNoInlayHintsOfALargeFile(t *testing.T) {
	b := hinted(t, hintsFile, false, func(act state.Actions) {
		fixture.SetFile(act, node, workspace, "src/large.go", "package main\n"+strings.Repeat("\tx := add(1, 2)\n", 20000))
	})
	b.until("the hints of main.go", func() bool { return len(b.hintCalls()) == 1 })
	b.path.Set("src/large.go")
	b.until("the large file shows", func() bool { _, ok := b.p.Text(wsKey, "src/large.go"); return ok })
	b.rest()
	b.rest()
	if asked := b.hintCalls(); len(asked) != 1 {
		t.Fatalf("asked of a large file: %q", asked)
	}
}

func TestInlayHintsOfAnOldNode(t *testing.T) {
	b := hinted(t, hintsFile, false, func(act state.Actions) { fixture.OldLanguageNode(act, node) })
	b.until("asked", func() bool { return len(b.hintCalls()) == 1 })
	b.at(6, 1)
	b.tt.Type("y")
	b.tt.Scroll(ui.Point{X: 400, Y: 400}, 0, 200)
	b.rest()
	b.rest()
	if asked := b.hintCalls(); len(asked) != 1 || !strings.HasPrefix(asked[0], "unimplemented") {
		t.Fatalf("asked %q", asked)
	}
	if h, _ := b.hints(); len(h) != 0 || b.m.Failure.Peek() != nil || b.tt.HasText("节点版本过旧") {
		t.Fatalf("hints %v, failure %v, texts %q", h, b.m.Failure.Peek(), b.tt.Texts())
	}
}
