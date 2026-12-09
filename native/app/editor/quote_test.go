package editor_test

// Lines picked by their numbers in a review or a diff are quoted, as the web
// quotes a selection of whole lines: with the line break that ends the last,
// and the end line the last picked.

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestQuoteLinesPickedInAReview(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	if b.tt.HasExactText("添加到对话") {
		t.Fatal("a button to quote with no lines picked")
	}
	// The numbers of the first two lines, which the review does not change.
	b.tt.Drag(ui.Point{X: 20, Y: 9}, ui.Point{X: 20, Y: 27})
	b.tt.Frame()
	if !b.tt.HasExactText("添加到对话") {
		t.Fatalf("no button over the lines picked: %q", b.tt.Texts())
	}
	want := `quote 1-2 "package server\n\n"`
	b.key(ui.Cmd, ui.KeyL)
	if !b.logged(want) {
		t.Fatalf("quoted %q", b.log)
	}
	b.log = nil
	b.click("添加到对话")
	if !b.logged(want) {
		t.Fatalf("the button quoted %q", b.log)
	}
}
