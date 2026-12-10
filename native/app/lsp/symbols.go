package lsp

import (
	"context"
	"slices"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/outline"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// symbolsDelay is how long the text rests after a change before its
// symbols are asked for again: not at every key, soon enough for an
// outline that keeps up.
const symbolsDelay = 500 * time.Millisecond

// symbolCache is a document's symbols, of the buffer's version at, or the
// calls waiting for them while they are asked for.
type symbolCache struct {
	at      uint64
	nodes   []*outline.Node
	waiting []func([]*outline.Node)
}

// Symbols follows the symbols of the file at path while the view being made
// lasts, as an outline: nil while there are none, as the file is not open in
// the session, its server gives none or the node is too old to. After its
// text changed they are asked for again once it rests, the last ones
// staying until the next come; a file shown anew starts with none.
func (sp *Space) Symbols(path func() string) *ui.Signal[[]*outline.Node] {
	out := ui.NewSignalFunc[[]*outline.Node](nil, nil)
	later, gen := func() {}, 0
	type key struct {
		d   *Doc
		rev int
	}
	ui.Watch(func() key {
		d := sp.docOf(path())
		if d == nil || sp.Lacks("DocumentSymbols") || !sp.Status(d.Server.Get()).GetDocumentSymbols() {
			return key{}
		}
		return key{d, d.Rev.Get()}
	}, func(k, was key) {
		later()
		gen++
		g := gen
		fetch := func() {
			k.d.symbols(func(nodes []*outline.Node) {
				if g == gen {
					out.Set(nodes)
				}
			})
		}
		switch {
		case k.d == nil:
			out.Set(nil)
		case k.d != was.d:
			out.Set(nil)
			fetch()
		default:
			later = sp.cl.c.After(symbolsDelay, fetch)
		}
	})
	ui.OnCleanup(func() {
		later()
		gen++
	})
	return out
}

// docOf is the open document of a path, nil for none; a binding calling it
// follows the documents opened and closed.
func (sp *Space) docOf(path string) *Doc {
	sp.docRev.Get()
	if i := slices.IndexFunc(sp.docs, func(d *Doc) bool { return d.path == path }); i >= 0 {
		return sp.docs[i]
	}
	return nil
}

// symbols gives then the symbols of the buffer's text as it is now, once the
// node answers: those of a text asked for already, or with the call under
// way. A failure leaves then uncalled.
func (d *Doc) symbols(then func([]*outline.Node)) {
	if c := d.syms; c != nil && (c.waiting != nil || c.at == d.buf.Version()) {
		if c.waiting != nil {
			c.waiting = append(c.waiting, then)
		} else {
			then(c.nodes)
		}
		return
	}
	c := &symbolCache{waiting: []func([]*outline.Node){then}}
	d.syms = c
	var res *nodev1.DocumentSymbolsResponse
	var at editor.Snapshot
	d.Ask(d.sp.users[0].scope, func(ctx context.Context, doc *nodev1.DocumentRef, version int64, snap editor.Snapshot) (err error) {
		at = snap
		res, err = d.sp.Client().DocumentSymbols(ctx, &nodev1.DocumentSymbolsRequest{Doc: doc, Version: version})
		return err
	}, func(err error) {
		waiting := c.waiting
		c.waiting = nil
		if err != nil {
			if d.syms == c {
				d.syms = nil
			}
			d.sp.Quietly("DocumentSymbols", err)
			return
		}
		c.at, c.nodes = at.Version(), nodesOf(res.GetSymbols(), at, "")
		for _, fn := range waiting {
			fn(c.nodes)
		}
	})
}

// nodesOf are a server's symbols as the nodes of an outline of the text
// they are of; each one's anchor is its path of names, numbered past the
// first of a name among its siblings.
func nodesOf(symbols []*nodev1.DocumentSymbol, snap editor.Snapshot, parent string) []*outline.Node {
	out := make([]*outline.Node, len(symbols))
	seen := map[string]int{}
	for i, sym := range symbols {
		anchor := parent + "/" + sym.GetName()
		if seen[anchor]++; seen[anchor] > 1 {
			anchor += "#" + strconv.Itoa(seen[anchor])
		}
		r := sym.GetRange()
		out[i] = &outline.Node{Name: sym.GetName(), Kind: outline.Symbol, Symbol: sym.GetKind(), Detail: sym.GetDetail(),
			Start: offsetIn(snap, r.GetStart()), End: offsetIn(snap, r.GetEnd()), Line: int(sym.GetSelection().GetStart().GetLine()) + 1, EndLine: int(r.GetEnd().GetLine()) + 1,
			Anchor: anchor, Children: nodesOf(sym.GetChildren(), snap, anchor)}
	}
	return out
}

func offsetIn(snap editor.Snapshot, p *nodev1.Position) int {
	return snap.Offset(editor.Pos{Line: int(p.GetLine()), Col: int(p.GetCharacter())})
}

// Quietly takes the failure of a call the window made by itself, not one
// the user asked for: a node too old for the call answers Unimplemented,
// after which it is not asked again (Lacks); a lease or a text gone by, a
// server not running or one that gave up are no failure.
func (sp *Space) Quietly(call string, err error) {
	switch connect.CodeOf(err) {
	case connect.CodeUnimplemented:
		sp.lacking.Set(append(slices.Clone(sp.lacking.Peek()), call))
	case connect.CodeCanceled, connect.CodeAborted, connect.CodeUnavailable, connect.CodeFailedPrecondition, connect.CodeDeadlineExceeded:
	default:
		sp.cl.m.Report(err)
	}
}

// Lacks says the node answered a call of the service, by its name in it,
// Unimplemented, as a node too old to have it; a binding calling it
// follows that.
func (sp *Space) Lacks(call string) bool { return slices.Contains(sp.lacking.Get(), call) }

// WorkspaceSymbols asks, in a view's scope, for the symbols of the
// workspace whose names match query, which done gets: none, no server
// running, while no lease is held; Unimplemented from a node without the
// language service or too old for the call. cancel drops the answer.
func (sp *Space) WorkspaceSymbols(scope state.Scope, query string, done func(*nodev1.WorkspaceSymbolsResponse, error)) (cancel func()) {
	lease := sp.Lease.Peek()
	switch {
	case sp.absent:
		done(nil, connect.NewError(connect.CodeUnimplemented, "这台机器的节点没有语言服务"))
		return func() {}
	case lease == "":
		done(&nodev1.WorkspaceSymbolsResponse{NoServer: true}, nil)
		return func() {}
	}
	var res *nodev1.WorkspaceSymbolsResponse
	return scope.Do(func(ctx context.Context) (err error) {
		res, err = sp.Client().WorkspaceSymbols(ctx, &nodev1.WorkspaceSymbolsRequest{Lease: lease, Query: query})
		return err
	}, func(err error) { done(res, err) })
}
