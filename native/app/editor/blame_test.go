package editor_test

// The plain editor's git (gitmarks.go, blame.go, inlays.go), over the sample
// workspace's src/main.go, whose index and HEAD differ from its disk
// (fixture/blame.go): its first line is the first commit's, which is 400 days
// old.
//
//  1. Changes against the index are marked beside the line numbers: the
//     commands to the next and the previous change find them, as the file
//     is edited. TestChangeMarks
//  2. The caret's line shows its blame at its end once the caret has rested,
//     and none while text is selected. TestBlameAtTheLineEnd
//  3. Lines edited in the buffer show "未提交的更改", and the lines below
//     them keep their own commit. TestEditedLinesAreNotCommitted
//  4. Typing and moving the caret ask the node for nothing. TestTypingAsksNothing
//  5. Each of the two settings turns what it shows off. TestBlameAndMarksSettings

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	mainPath   = "src/main.go"
	firstBlame = "me，1 年前 • chore: start the sample program"
	idle       = 400 * time.Millisecond
)

// lineEnd is what shows at the end of the caret's line.
func (b *bench) lineEnd() string { return b.p.LineEnd(wsKey, mainPath) }

// trigger runs an action of the editor after two frames, which let the
// editor compare its text with the index's.
func (b *bench) trigger(action string) {
	b.tt.Frame()
	b.tt.Frame()
	b.h.Trigger(action)
}

// caretLine is the line, from 1, the caret is on, as a letter typed there
// says: the status shows a caret moved by a command only as input follows.
func (b *bench) caretLine() int {
	b.tt.Type("\x00")
	text, _ := b.p.Text(wsKey, mainPath)
	b.key(ui.Cmd, ui.KeyZ)
	return strings.Count(text[:strings.IndexByte(text, 0)], "\n") + 1
}

// rest lets the caret rest long enough for the blame to show.
func (b *bench) rest() {
	b.tt.Advance(idle)
}

// opened is a bench over src/main.go, its blame read and the caret at rest.
func opened(t *testing.T) *bench {
	b := open(t, mainPath, false, false)
	b.focus()
	b.rest()
	return b
}

func TestChangeMarks(t *testing.T) {
	b := opened(t)
	// The disk differs from the index at line 2, a comment short, and at
	// line 5, where "os" is imported.
	b.tt.Advance(idle)
	b.trigger("editor.action.dirtydiff.next")
	if got := b.caretLine(); got != 2 {
		t.Fatalf("the next change is at line %d, want 2", got)
	}
	b.trigger("editor.action.dirtydiff.next")
	if got := b.caretLine(); got != 5 {
		t.Fatalf("the next change is at line %d, want 5", got)
	}
	b.trigger("editor.action.dirtydiff.previous")
	if got := b.caretLine(); got != 2 {
		t.Fatalf("the change before the second is at line %d, want 2", got)
	}

	// A file the same as its index has none, until a line is edited.
	res, err := b.act.Node(node).Git.ReadGitFile(t.Context(), &nodev1.ReadGitFileRequest{Workspace: workspace, Path: mainPath})
	if err != nil {
		t.Fatal(err)
	}
	fixture.SetFile(b.fx, node, workspace, mainPath, res.GetText())
	b.rev.Set(1)
	b.tt.Frame()
	b.key(0, ui.KeyHome)
	b.key(ui.Cmd, ui.KeyHome)
	b.trigger("editor.action.dirtydiff.next")
	if got := b.caretLine(); got != 1 {
		t.Fatalf("a file as the index has it has a change at line %d", got)
	}
	b.key(0, ui.KeyDown)
	b.key(0, ui.KeyDown)
	b.tt.Type("x")
	b.tt.Frame()
	b.key(ui.Cmd, ui.KeyHome)
	b.trigger("editor.action.dirtydiff.next")
	if got := b.caretLine(); got != 3 {
		t.Fatalf("the line edited is not the next change: line %d", got)
	}
}

func TestBlameAtTheLineEnd(t *testing.T) {
	b := open(t, mainPath, false, false)
	b.focus()
	if got := b.lineEnd(); got != "" {
		t.Fatalf("blame %q shows before the caret rested", got)
	}
	b.rest()
	if got := b.lineEnd(); got != firstBlame {
		t.Fatalf("blame %q, want %q", got, firstBlame)
	}
	// Line 5 is imported and not committed; line 10 is the second commit's.
	b.key(0, ui.KeyDown)
	if got := b.lineEnd(); got != "" {
		t.Fatalf("blame %q shows as the caret moves", got)
	}
	for range 3 {
		b.key(0, ui.KeyDown)
	}
	b.rest()
	if got := b.lineEnd(); got != "未提交的更改" {
		t.Fatalf("line 5 shows %q", got)
	}
	for range 5 {
		b.key(0, ui.KeyDown)
	}
	b.rest()
	if got := b.lineEnd(); got != "林二，1 个月前 • fix: say hello in Chinese" {
		t.Fatalf("line 10 shows %q", got)
	}
	b.key(ui.Shift, ui.KeyRight)
	b.rest()
	if got := b.lineEnd(); got != "" {
		t.Fatalf("blame %q shows over a selection", got)
	}
}

func TestEditedLinesAreNotCommitted(t *testing.T) {
	b := opened(t)
	// The first line is the second now, with the caret on it, still the first
	// commit's; the line added above it is not committed.
	b.key(0, ui.KeyEnter)
	b.rest()
	if got := b.lineEnd(); got != firstBlame {
		t.Fatalf("the first line, moved down, shows %q", got)
	}
	b.key(0, ui.KeyUp)
	b.rest()
	if got := b.lineEnd(); got != "未提交的更改" {
		t.Fatalf("the line added shows %q", got)
	}
	b.key(0, ui.KeyDown)
	// Edited, it is no more.
	b.tt.Type("x")
	b.rest()
	if got := b.lineEnd(); got != "未提交的更改" {
		t.Fatalf("the line edited shows %q", got)
	}
}

func TestTypingAsksNothing(t *testing.T) {
	b := opened(t)
	reads, blames := fixture.GitRequests(b.fx)
	if blames != 1 {
		t.Fatalf("%d blames as the file was shown", blames)
	}
	for range 5 {
		b.tt.Type("a")
		b.key(0, ui.KeyDown)
		b.rest()
	}
	if r, bl := fixture.GitRequests(b.fx); r != reads || bl != blames {
		t.Fatalf("typing made %d reads and %d blames", r-reads, bl-blames)
	}
}

func TestBlameAndMarksSettings(t *testing.T) {
	b := opened(t)
	b.set.EditorBlame.Set(false)
	b.tt.Frame()
	if got := b.lineEnd(); got != "" {
		t.Fatalf("blame %q shows with its setting off", got)
	}
	b.set.EditorBlame.Set(true)
	b.rest()
	if got := b.lineEnd(); got != firstBlame {
		t.Fatalf("blame %q after turning it on", got)
	}

	b.set.EditorChangeMarks.Set(false)
	b.tt.Frame()
	b.trigger("editor.action.dirtydiff.next")
	if got := b.caretLine(); got != 1 {
		t.Fatalf("a change is found at line %d with its marks off", got)
	}
	b.set.EditorChangeMarks.Set(true)
	// The settings reach the editor on a frame, and its comparison on the next.
	b.tt.Frame()
	b.tt.Frame()
	b.tt.Frame()
	b.trigger("editor.action.dirtydiff.next")
	if got := b.caretLine(); got != 2 {
		t.Fatalf("the next change is at line %d, want 2", got)
	}
}
