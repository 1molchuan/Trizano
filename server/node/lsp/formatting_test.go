package lsp

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestFormatting formats a document, and a range of its lines, as its
// server does: the edits come back in the order of its text.
func TestFormatting(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	v := w.open("a.fk", "func f()  \n\tx := 1\t\n\ty\n").Version
	whole, err := h.m.Formatting(context.Background(), &nodev1.FormattingRequest{Doc: w.ref("a.fk"), Version: v, TabSize: 2, InsertSpaces: true})
	want := &nodev1.FormattingResponse{Edits: []*nodev1.TextEdit{edit(0, 0, 0, 10, "func f()"), edit(1, 0, 1, 8, "  x := 1"), edit(2, 0, 2, 2, "  y")}}
	if err != nil || !proto.Equal(whole, want) {
		t.Errorf("formatted %v, %v", whole, err)
	}
	part, err := h.m.RangeFormatting(context.Background(), &nodev1.RangeFormattingRequest{Doc: w.ref("a.fk"), Version: v, Range: span(1, 0, 1, 3), TabSize: 4})
	if want := (&nodev1.RangeFormattingResponse{Edits: []*nodev1.TextEdit{edit(1, 0, 1, 8, "\tx := 1")}}); err != nil || !proto.Equal(part, want) {
		t.Errorf("formatted the range %v, %v", part, err)
	}
}
