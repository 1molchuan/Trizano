// Ported from github.com/Licoy/huncrow internal/lsp/features_test.go (v0.6.0, commit
// 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func rng(sl, sc, el, ec int32) *nodev1.Range {
	return &nodev1.Range{Start: &nodev1.Position{Line: sl, Character: sc}, End: &nodev1.Position{Line: el, Character: ec}}
}

func TestLSPCompletionDecodesTextEditsAndDocumentation(t *testing.T) {
	// The server counts UTF-16, the client UTF-8: "中" is 1 unit and 3
	// bytes, "😀" 2 units and 4 bytes.
	v := view{text: "a中😀x", server: PositionUTF16, client: PositionUTF8}
	want := []*nodev1.CompletionItem{
		{Label: "plain", Detail: "details", Documentation: "plain docs", Kind: 3, InsertText: "plain", SortText: "1", FilterText: "p"},
		{Label: "edit", Documentation: "**docs**", Markdown: true, InsertText: "replacement", Insert: rng(0, 1, 0, 4), Replace: rng(0, 1, 0, 4),
			AdditionalEdits: []*nodev1.TextEdit{{Range: rng(0, 0, 0, 0), Text: "import x\n"}}},
		{Label: "snippet", InsertText: "fn(${1:x})$0", Snippet: true, Insert: rng(0, 4, 0, 8), Replace: rng(0, 4, 0, 9)},
		{Label: "explicit empty", InsertText: ""},
	}
	const array = `[
		{"label":"plain","detail":"details","documentation":"plain docs","kind":3,"sortText":"1","filterText":"p"},
		{"label":"edit","documentation":{"kind":"markdown","value":"**docs**"},"insertText":"ignored",
			"textEdit":{"newText":"replacement","range":{"start":{"line":0,"character":1},"end":{"line":0,"character":2}}},
			"additionalTextEdits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"import x\n"}]},
		{"label":"snippet","insertTextFormat":2,
			"textEdit":{"newText":"fn(${1:x})$0","insert":{"start":{"line":0,"character":2},"end":{"line":0,"character":4}},
			"replace":{"start":{"line":0,"character":2},"end":{"line":0,"character":5}}}},
		{"label":"explicit empty","insertText":"","documentation":null}
	]`
	for _, response := range []string{array, `{"isIncomplete":true,"items":` + array + `}`} {
		items, raw, _, err := decodeCompletion(json.RawMessage(response), v)
		if err != nil || len(raw) != len(want) {
			t.Fatalf("completion got %v items with %v", len(raw), err)
		}
		for i := range want {
			if !proto.Equal(items[i], want[i]) {
				t.Errorf("item %d got %v, want %v", i, items[i], want[i])
			}
		}
	}
	if items, _, _, err := decodeCompletion(json.RawMessage(`null`), v); items != nil && len(items) != 0 || err != nil {
		t.Fatalf("null completion got %v with %v", items, err)
	}
	for _, response := range []string{`{}`, `[{}]`, `[{"label":"x","textEdit":{"newText":"y"}}]`} {
		if _, _, _, err := decodeCompletion(json.RawMessage(response), v); err == nil {
			t.Errorf("accepted malformed completion %s", response)
		}
	}
}

func TestLSPHoverDecodesMarkupAndMarkedStrings(t *testing.T) {
	v := view{text: "a中😀", server: PositionUTF16, client: PositionUTF8}
	cases := []struct {
		response string
		want     *nodev1.HoverResponse
	}{
		{`{"contents":{"kind":"markdown","value":"**md**"},"range":{"start":{"line":0,"character":2},"end":{"line":0,"character":4}}}`, &nodev1.HoverResponse{Contents: "**md**", Markdown: true, Range: rng(0, 4, 0, 8)}},
		{`{"contents":{"kind":"plaintext","value":"plain"}}`, &nodev1.HoverResponse{Contents: "plain"}},
		{`{"contents":"*legacy*"}`, &nodev1.HoverResponse{Contents: "*legacy*", Markdown: true}},
		{`{"contents":{"language":"go","value":"func x()"}}`, &nodev1.HoverResponse{Contents: "```go\nfunc x()\n```", Markdown: true}},
		{`{"contents":[{"language":"go","value":"func x()"},"doc"]}`, &nodev1.HoverResponse{Contents: "```go\nfunc x()\n```\n\ndoc", Markdown: true}},
		{`null`, &nodev1.HoverResponse{}},
	}
	for _, c := range cases {
		hover, err := decodeHover(json.RawMessage(c.response), v)
		if err != nil || !proto.Equal(hover, c.want) {
			t.Errorf("hover %s got %v with %v, want %v", c.response, hover, err, c.want)
		}
	}
	if _, err := decodeHover(json.RawMessage(`{"contents":{}}`), v); err == nil {
		t.Fatal("accepted malformed hover")
	}
}

func TestLSPDefinitionDecodesLocationAndLocationLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a #中.go")
	uri := fileURI(path)
	const selection = `{"start":{"line":0,"character":2},"end":{"line":0,"character":4}}`
	location := fmt.Sprintf(`{"uri":%q,"range":%s}`, uri, selection)
	link := fmt.Sprintf(`[{"targetUri":%q,"targetSelectionRange":%s,"targetRange":{"start":{"line":0,"character":0},"end":{"line":0,"character":5}}}]`, uri, selection)
	want := definitionTarget{uri: uri, span: protocolRange{Start: Position{0, 2}, End: Position{0, 4}}}
	for _, response := range []string{location, `[` + location + `]`, link} {
		targets, err := decodeDefinition(json.RawMessage(response))
		if err != nil || len(targets) != 1 || targets[0] != want {
			t.Errorf("definition got %v with %v, want %v", targets, err, want)
		}
	}
	if targets, err := decodeDefinition(json.RawMessage(`null`)); targets == nil && err != nil || len(targets) != 0 {
		t.Fatalf("null definition got %v with %v", targets, err)
	}
	if _, err := decodeDefinition(json.RawMessage(fmt.Sprintf(`{"uri":%q}`, uri))); err == nil {
		t.Fatal("accepted a location without a range")
	}
	if _, err := uriPath("https://example.com/file"); err == nil {
		t.Fatal("accepted a non-file definition target")
	}
}
