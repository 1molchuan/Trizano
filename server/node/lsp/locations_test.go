package lsp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestReferencesImplementationsTypeDefinitions asks where a name is used,
// with and without its declaration, where it is implemented and where the
// type of a variable is defined: places in the order of their paths, each
// with its line, read from an open document or the disk; and no more than
// maxLocations of them.
func TestReferencesImplementationsTypeDefinitions(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	if err := os.WriteFile(filepath.Join(h.root, "b.fk"), []byte("x helper()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.open("c.fk", "type Shape\n")
	v := w.open("a.fk", "func helper()\nhelper()\nimpl helper\nvar h Shape\nALSO b.fk\n").Version
	ctx, doc := context.Background(), w.ref("a.fk")
	loc := func(path string, r *nodev1.Range, line string) *nodev1.Location {
		return &nodev1.Location{Path: path, Range: r, Line: line}
	}
	check := func(what string, got []*nodev1.Location, more bool, err error, want ...*nodev1.Location) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if more || len(got) != len(want) {
			t.Fatalf("%s: %v, more %v", what, got, more)
		}
		for i := range want {
			if !proto.Equal(got[i], want[i]) {
				t.Errorf("%s %d: %v, want %v", what, i, got[i], want[i])
			}
		}
	}

	refs, err := h.m.References(ctx, &nodev1.ReferencesRequest{Doc: doc, Version: v, Position: at(1, 3)})
	check("references", refs.GetLocations(), refs.GetMore(), err,
		loc("a.fk", span(1, 0, 1, 6), "helper()"), loc("a.fk", span(2, 5, 2, 11), "impl helper"), loc("b.fk", span(0, 2, 0, 8), "x helper()"))
	refs, err = h.m.References(ctx, &nodev1.ReferencesRequest{Doc: doc, Version: v, Position: at(1, 3), IncludeDeclaration: true})
	check("references with the declaration", refs.GetLocations(), refs.GetMore(), err,
		loc("a.fk", span(0, 5, 0, 11), "func helper()"), loc("a.fk", span(1, 0, 1, 6), "helper()"), loc("a.fk", span(2, 5, 2, 11), "impl helper"), loc("b.fk", span(0, 2, 0, 8), "x helper()"))
	impls, err := h.m.Implementation(ctx, &nodev1.ImplementationRequest{Doc: doc, Version: v, Position: at(1, 3)})
	check("implementations", impls.GetLocations(), impls.GetMore(), err, loc("a.fk", span(2, 0, 2, 11), "impl helper"))
	types, err := h.m.TypeDefinition(ctx, &nodev1.TypeDefinitionRequest{Doc: doc, Version: v, Position: at(3, 4)})
	check("type definition", types.GetLocations(), types.GetMore(), err, loc("c.fk", span(0, 5, 0, 10), "type Shape"))

	many := w.open("d.fk", strings.Repeat("w ", maxLocations+1)).Version
	refs, err = h.m.References(ctx, &nodev1.ReferencesRequest{Doc: w.ref("d.fk"), Version: many, Position: at(0, 0)})
	if err != nil || len(refs.Locations) != maxLocations || !refs.More || refs.Locations[maxLocations-1].Range.Start.Character != 2*(maxLocations-1) {
		t.Errorf("capped: %d, more %v, %v", len(refs.GetLocations()), refs.GetMore(), err)
	}
}
