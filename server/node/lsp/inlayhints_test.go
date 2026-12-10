package lsp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestInlayHints gives the hints of a range: a type's in parts joined and a
// parameter's with its padding and tooltip, at the lease's bytes where the
// server counts UTF-16, the range asked for in the server's units; a server
// that gives none says so.
func TestInlayHints(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	text := "名 := f(1)\nx := add(2)\n"
	v := w.open("a.fk", text).Version
	if st := w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY); !st.InlayHints {
		t.Errorf("state %v", st)
	}
	res, err := h.m.InlayHints(context.Background(), &nodev1.InlayHintsRequest{Doc: w.ref("a.fk"), Version: v,
		Range: &nodev1.Range{Start: at(0, 0), End: at(0, int32(len("名 := f(1)")))}})
	if err != nil {
		t.Fatal(err)
	}
	want := &nodev1.InlayHintsResponse{Hints: []*nodev1.InlayHint{
		{Position: at(0, 3), Label: ": int", Kind: nodev1.InlayHintKind_INLAY_HINT_KIND_TYPE},
		{Position: at(0, 9), Label: "n:", Kind: nodev1.InlayHintKind_INLAY_HINT_KIND_PARAMETER, PaddingRight: true, Tooltip: "the **n**", Markdown: true},
	}}
	if !proto.Equal(res, want) {
		t.Errorf("hints %v", res)
	}
	var asked struct {
		Range protocolRange `json:"range"`
	}
	json.Unmarshal(h.waitLogged("textDocument/inlayHint", 1)[0].Params, &asked)
	if asked.Range != (protocolRange{Position{0, 0}, Position{0, 9}}) {
		t.Errorf("the server was asked for %v", asked.Range)
	}

	old := newHarness(t, "FAKELSP_OLD=1")
	w = old.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	v = w.open("a.fk", text).Version
	if st := w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY); st.InlayHints || st.WorkspaceSymbols {
		t.Errorf("state of a server without them %v", st)
	}
	_, err = old.m.InlayHints(context.Background(), &nodev1.InlayHintsRequest{Doc: w.ref("a.fk"), Version: v, Range: &nodev1.Range{Start: at(0, 0), End: at(1, 0)}})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "内联提示") {
		t.Errorf("hints of a server without them: %v", err)
	}
}

// TestHintsOfTheTableGiveWayToTheSettings: the table has gopls,
// typescript-language-server and lua-language-server give hints, unless
// the node's settings give them settings or initialization options.
func TestHintsOfTheTableGiveWayToTheSettings(t *testing.T) {
	of := func(specs []ServerSpec, name string) ServerSpec {
		for _, s := range specs {
			if s.Name == name {
				return s
			}
		}
		t.Fatalf("no %s", name)
		return ServerSpec{}
	}
	table := Specs(nil, "linux")
	if s := of(table, "gopls"); !strings.Contains(string(s.InitOptions), `"parameterNames":true`) {
		t.Errorf("gopls %s", s.InitOptions)
	}
	if s := of(table, "typescript-language-server"); !strings.Contains(string(s.Settings), `"typescript":{"inlayHints"`) || !strings.Contains(string(s.Settings), `"javascript":{"inlayHints"`) {
		t.Errorf("typescript-language-server %s", s.Settings)
	}
	if s := of(table, "lua-language-server"); string(s.Settings) != `{"Lua":{"hint":{"enable":true}}}` {
		t.Errorf("lua-language-server %s", s.Settings)
	}
	mine := Specs(map[string]*nodev1.LanguageServerSettings{
		"gopls":                      {InitializationOptions: `{"hints":{"parameterNames":false}}`},
		"typescript-language-server": {Settings: `{"typescript":{}}`},
		"lua-language-server":        {Settings: `{"Lua":{}}`},
	}, "linux")
	if s := of(mine, "gopls"); string(s.InitOptions) != `{"hints":{"parameterNames":false}}` {
		t.Errorf("gopls %s", s.InitOptions)
	}
	if s := of(mine, "typescript-language-server"); string(s.Settings) != `{"typescript":{}}` {
		t.Errorf("typescript-language-server %s", s.Settings)
	}
	if s := of(mine, "lua-language-server"); string(s.Settings) != `{"Lua":{}}` {
		t.Errorf("lua-language-server %s", s.Settings)
	}
}

// TestWorkspaceSymbols merges the symbols of the workspace's two servers,
// each converted to the lease's bytes with its line, the first of each
// before the second of either, and stops at 200 with more to tell.
func TestWorkspaceSymbols(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	w.open("a.fk", "func alpha()\nfunc alpine()\n")
	w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	other := "/* 名 */ func alphabet()\n"
	w.open("b.fk2", other)
	if st := w.state("fake2", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY); !st.WorkspaceSymbols {
		t.Errorf("state %v", st)
	}
	res, err := h.m.WorkspaceSymbols(context.Background(), &nodev1.WorkspaceSymbolsRequest{Lease: w.lease, Query: "alp"})
	if err != nil {
		t.Fatal(err)
	}
	b := int32(strings.Index(other, "alphabet"))
	want := &nodev1.WorkspaceSymbolsResponse{Symbols: []*nodev1.WorkspaceSymbol{
		{Name: "alpha", Kind: 12, Container: "fake", Location: &nodev1.Location{Path: "a.fk", Range: &nodev1.Range{Start: at(0, 5), End: at(0, 10)}, Line: "func alpha()"}},
		{Name: "alphabet", Kind: 12, Container: "fake", Location: &nodev1.Location{Path: "b.fk2", Range: &nodev1.Range{Start: at(0, b), End: at(0, b+8)}, Line: "/* 名 */ func alphabet()"}},
		{Name: "alpine", Kind: 12, Container: "fake", Location: &nodev1.Location{Path: "a.fk", Range: &nodev1.Range{Start: at(1, 5), End: at(1, 11)}, Line: "func alpine()"}},
	}}
	if !proto.Equal(res, want) {
		t.Errorf("symbols %v", res)
	}

	res, err = h.m.WorkspaceSymbols(context.Background(), &nodev1.WorkspaceSymbolsRequest{Lease: w.lease, Query: "many"})
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]int{}
	for _, s := range res.Symbols {
		paths[s.Location.Path]++
	}
	if len(res.Symbols) != 200 || !res.More || paths["a.fk"] != 100 || paths["b.fk2"] != 100 || res.Symbols[0].Location.Path != "a.fk" || res.Symbols[1].Location.Path != "b.fk2" {
		t.Errorf("%d symbols, more %v, by file %v", len(res.Symbols), res.More, paths)
	}
}

// TestWorkspaceSymbolsWithoutAServer says no server runs, and starts none.
func TestWorkspaceSymbolsWithoutAServer(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	res, err := h.m.WorkspaceSymbols(context.Background(), &nodev1.WorkspaceSymbolsRequest{Lease: w.lease, Query: "alpha"})
	if err != nil || !res.NoServer || len(res.Symbols) != 0 {
		t.Fatalf("symbols %v, %v", res, err)
	}
	h.settle()
	if h.count("start") != 0 {
		t.Error("a server started for the search")
	}
}
