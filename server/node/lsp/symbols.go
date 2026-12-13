// Parts ported from github.com/Licoy/huncrow internal/lsp/symbols.go
// (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano
// 2026-12-09.

package lsp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"unicode"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// maxSymbolName is how many characters of a symbol's name are kept, as
// huncrow keeps: a name is a line of an outline, not a paragraph.
const maxSymbolName = 200

// symbolKinds are LSP's SymbolKinds, 1 File to 26 TypeParameter, all of
// which the node passes on.
var symbolKinds = func() []int {
	out := make([]int, 26)
	for i := range out {
		out[i] = i + 1
	}
	return out
}()

// DocumentSymbols asks for the symbols of a document.
func (m *Manager) DocumentSymbols(ctx context.Context, req *nodev1.DocumentSymbolsRequest) (*nodev1.DocumentSymbolsResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.symbols {
			return "", nil, unanswerable(q, "文档符号")
		}
		return "textDocument/documentSymbol", map[string]any{"textDocument": textDocument(q.d)}, nil
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	symbols, err := decodeSymbols(raw, q.view, q.d.abs)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	return &nodev1.DocumentSymbolsResponse{Symbols: symbols}, nil
}

// wireSymbol is a DocumentSymbol, or the SymbolInformation of a server that
// lists its symbols flat, which has a location and a container's name.
type wireSymbol struct {
	Name           string         `json:"name"`
	Detail         string         `json:"detail"`
	Kind           int32          `json:"kind"`
	Range          *protocolRange `json:"range"`
	SelectionRange *protocolRange `json:"selectionRange"`
	Children       []wireSymbol   `json:"children"`
	Location       *struct {
		URI   string        `json:"uri"`
		Range protocolRange `json:"range"`
	} `json:"location"`
	ContainerName string `json:"containerName"`
}

// decodeSymbols reads a documentSymbol answer about the document at abs, of
// v's text.
func decodeSymbols(raw json.RawMessage, v view, abs string) ([]*nodev1.DocumentSymbol, error) {
	var wire []wireSymbol
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, err
	}
	if len(wire) > 0 && wire[0].Location != nil {
		return nestFlat(wire, v, abs)
	}
	return symbolTree(wire, v)
}

// symbolTree is a server's tree of DocumentSymbols in the client's terms, in
// the order of their names. A symbol without a name is left out, its
// children taking its place.
func symbolTree(wire []wireSymbol, v view) ([]*nodev1.DocumentSymbol, error) {
	var out []*nodev1.DocumentSymbol
	for _, w := range wire {
		children, err := symbolTree(w.Children, v)
		if err != nil {
			return nil, err
		}
		name := cleanSymbolName(w.Name)
		if name == "" {
			out = append(out, children...)
			continue
		}
		span, selection := w.Range, w.SelectionRange
		switch {
		case span == nil && selection == nil:
			return nil, fmt.Errorf("symbol %q has no range", name)
		case selection == nil:
			selection = &protocolRange{Start: span.Start, End: span.Start}
		case span == nil:
			span = selection
		}
		o, sel := span.offsets(v.text, v.server), selection.offsets(v.text, v.server)
		o = Range{min(o.Start, sel.Start), max(o.End, sel.End)}
		out = append(out, &nodev1.DocumentSymbol{Name: name, Kind: symbolKind(w.Kind), Detail: w.Detail, Range: v.span(o), Selection: v.span(sel), Children: children})
	}
	slices.SortStableFunc(out, func(a, b *nodev1.DocumentSymbol) int { return comparePos(a.Selection.Start, b.Selection.Start) })
	return out, nil
}

// nestFlat makes a tree of the SymbolInformations of the document at abs,
// as their containers' names tell: a symbol's parent is the innermost of
// that name whose range holds it, else the last of that name before it;
// one with none, or none found, is a top one.
func nestFlat(wire []wireSymbol, v view, abs string) ([]*nodev1.DocumentSymbol, error) {
	type flat struct {
		sym       *nodev1.DocumentSymbol
		o         Range
		container string
	}
	var all []flat
	for _, w := range wire {
		if w.Location == nil {
			return nil, fmt.Errorf("symbol %q has no location", w.Name)
		}
		// A server may list symbols of other files with them.
		if path, err := uriPath(w.Location.URI); err != nil || path != abs {
			continue
		}
		name := cleanSymbolName(w.Name)
		if name == "" {
			continue
		}
		o := w.Location.Range.offsets(v.text, v.server)
		all = append(all, flat{&nodev1.DocumentSymbol{Name: name, Kind: symbolKind(w.Kind), Range: v.span(o), Selection: v.span(o)}, o, w.ContainerName})
	}
	slices.SortStableFunc(all, func(a, b flat) int { return cmp.Or(cmp.Compare(a.o.Start, b.o.Start), cmp.Compare(b.o.End, a.o.End)) })
	var roots []*nodev1.DocumentSymbol
	for i, f := range all {
		parent := -1
		for j := i - 1; j >= 0 && f.container != ""; j-- {
			if all[j].sym.Name != f.container {
				continue
			}
			if parent < 0 {
				parent = j
			}
			if all[j].o.Start <= f.o.Start && f.o.End <= all[j].o.End {
				parent = j
				break
			}
		}
		if parent < 0 {
			roots = append(roots, f.sym)
		} else {
			all[parent].sym.Children = append(all[parent].sym.Children, f.sym)
		}
	}
	return roots, nil
}

func symbolKind(k int32) int32 {
	if k < 1 || k > 26 {
		return 0
	}
	return k
}

// span is a range of v's text in the client's terms.
func (v view) span(o Range) *nodev1.Range {
	return &nodev1.Range{Start: v.pos(o.Start), End: v.pos(o.End)}
}

func comparePos(a, b *nodev1.Position) int {
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Character, b.Character))
}

// cleanSymbolName makes a name one line: line breaks become a space and
// the spaces about them go, and it is cut to maxSymbolName characters.
func cleanSymbolName(name string) string {
	var runes [maxSymbolName]rune
	size, lastText := 0, 0
	lineStart := true
	for _, r := range name {
		switch r {
		case '\n', '\r', '\v', '\f', '\u0085', '\u2028', '\u2029':
			size, lineStart = lastText, true
			continue
		}
		if unicode.IsSpace(r) {
			if !lineStart && size < len(runes) {
				runes[size] = r
				size++
			}
			continue
		}
		if lineStart && size != 0 {
			runes[size] = ' '
			size++
		}
		if size == len(runes) {
			break
		}
		runes[size] = r
		size++
		lastText, lineStart = size, false
		if size == len(runes) {
			break
		}
	}
	return string(runes[:lastText])
}
