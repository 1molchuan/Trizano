package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// InlayHints asks for the inlay hints of a range of a document: what an
// editor shows of names and types the code does not write. A hint comes
// whole, its parts' texts joined, with the tooltip the server gave with it;
// none is resolved.
func (m *Manager) InlayHints(ctx context.Context, req *nodev1.InlayHintsRequest) (*nodev1.InlayHintsResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.inlayHints {
			return "", nil, unanswerable(q, "内联提示")
		}
		start, err := q.at(req.Range.GetStart())
		if err != nil {
			return "", nil, err
		}
		end, err := q.at(req.Range.GetEnd())
		return "textDocument/inlayHint", map[string]any{"textDocument": textDocument(q.d), "range": protocolRange{start, end}}, err
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	hints, err := decodeInlayHints(raw, q.view)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	return &nodev1.InlayHintsResponse{Hints: hints}, nil
}

type wireInlayHint struct {
	Position     Position        `json:"position"`
	Label        json.RawMessage `json:"label"`
	Kind         int32           `json:"kind"`
	Tooltip      json.RawMessage `json:"tooltip"`
	PaddingLeft  bool            `json:"paddingLeft"`
	PaddingRight bool            `json:"paddingRight"`
}

// decodeInlayHints reads an inlayHint answer about v's text, in the order of
// the hints' positions.
func decodeInlayHints(raw json.RawMessage, v view) ([]*nodev1.InlayHint, error) {
	var wire []wireInlayHint
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, err
	}
	out := make([]*nodev1.InlayHint, len(wire))
	for i, w := range wire {
		label, err := hintLabel(w.Label)
		if err != nil {
			return nil, err
		}
		h := &nodev1.InlayHint{Position: v.pos(PositionToOffset(v.text, w.Position, v.server)), Label: label,
			Kind: nodev1.InlayHintKind(w.Kind), PaddingLeft: w.PaddingLeft, PaddingRight: w.PaddingRight}
		if w.Kind != 1 && w.Kind != 2 {
			h.Kind = nodev1.InlayHintKind_INLAY_HINT_KIND_UNSPECIFIED
		}
		if present(w.Tooltip) {
			if h.Tooltip, h.Markdown, err = decodeContent(w.Tooltip, false); err != nil {
				return nil, err
			}
		}
		out[i] = h
	}
	slices.SortStableFunc(out, func(a, b *nodev1.InlayHint) int { return comparePos(a.Position, b.Position) })
	return out, nil
}

// hintLabel is a hint's label: a string, or parts whose texts it joins.
func hintLabel(raw json.RawMessage) (string, error) {
	if len(raw) > 0 && raw[0] == '"' {
		var label string
		err := json.Unmarshal(raw, &label)
		return label, err
	}
	var parts []struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString(p.Value)
	}
	return sb.String(), nil
}

// maxWorkspaceSymbols bounds the symbols of a search: more than anyone looks
// through in a picker, few enough for the node to read their lines.
const maxWorkspaceSymbols = 200

// WorkspaceSymbols asks each of the lease's workspace's servers that is ready
// and searches its symbols for those whose names match a query: up to
// maxWorkspaceSymbols, taken from the servers in turn, each with the text
// of its line. With no such server, none is asked or started.
func (m *Manager) WorkspaceSymbols(ctx context.Context, req *nodev1.WorkspaceSymbolsRequest) (*nodev1.WorkspaceSymbolsResponse, error) {
	type asked struct {
		r     *run
		await func(any) error
	}
	var all []asked
	members := memberSearch{
		m:          m,
		query:      strings.ToLower(strings.TrimSpace(req.Query)),
		byLanguage: make(map[string]*run),
		open:       make(map[string]string),
	}
	var sp *space
	var enc PosEncoding
	var texts map[string]fileText
	err := m.do(ctx, func() error {
		l, err := m.lease(req.Lease)
		if err != nil {
			return err
		}
		sp, enc, texts = l.space, l.enc, openTexts(l.space)
		for _, s := range sp.order {
			r := s.ready()
			if r == nil {
				continue
			}
			if members.query != "" && r.caps.symbols {
				members.specs = append(members.specs, s.spec)
				for _, lang := range s.spec.Languages {
					members.byLanguage[lang] = r
				}
			}
			if !r.caps.workspaceSymbols {
				continue
			}
			s.lastUsed = m.clock.Now()
			await, err := r.rpc.beginCall(ctx, "workspace/symbol", map[string]any{"query": req.Query})
			if err != nil {
				return err
			}
			all = append(all, asked{r, await})
		}
		for p, d := range sp.docs {
			members.open[p] = d.lang
		}
		return nil
	})
	if err != nil {
		return nil, answerErr(err)
	}
	if len(all) == 0 && len(members.specs) == 0 {
		return &nodev1.WorkspaceSymbolsResponse{NoServer: true}, nil
	}
	lists := make([][]wireSymbol, len(all))
	total := 0
	for i, a := range all {
		var raw json.RawMessage
		if err := answerErr(a.await(&raw)); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &lists[i]); err != nil {
			return nil, invalidAnswer(err)
		}
		for _, w := range lists[i] {
			if w.Location == nil {
				return nil, invalidAnswer(fmt.Errorf("symbol %q has no location", w.Name))
			}
		}
		// A server which already lists fields needs no per-file queries.
		if slices.ContainsFunc(lists[i], func(w wireSymbol) bool { return w.Kind == 8 }) {
			maps.DeleteFunc(members.byLanguage, func(_ string, r *run) bool { return r == a.r })
		}
		total += len(lists[i])
	}
	// The servers' symbols in turn: the first of each, then the second...
	type turn struct {
		r *run
		w wireSymbol
	}
	var turns []turn
	for at := 0; len(turns) < total; at++ {
		for i, list := range lists {
			if at < len(list) {
				turns = append(turns, turn{all[i].r, list[at]})
			}
		}
	}
	res := &nodev1.WorkspaceSymbolsResponse{More: total > maxWorkspaceSymbols}
	for _, t := range turns {
		if len(res.Symbols) == maxWorkspaceSymbols {
			break
		}
		at := t.w.Location
		loc, text, err := placeIn(sp, texts, view{server: t.r.caps.enc, client: enc}, definitionTarget{at.URI, at.Range})
		if err != nil {
			// As a definition's: only places in files can be gone to.
			slog.Debug("workspace symbol", "server", t.r.srv.spec.Name, "err", err)
			continue
		}
		loc.Line = lineOf(text, at.Range.Start.Line)
		res.Symbols = append(res.Symbols, &nodev1.WorkspaceSymbol{Name: cleanSymbolName(t.w.Name), Kind: symbolKind(t.w.Kind), Container: cleanSymbolName(t.w.ContainerName), Location: loc})
	}
	if len(members.byLanguage) > 0 && len(res.Symbols) < maxWorkspaceSymbols {
		limit, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		members.enc, members.res = enc, res
		err := members.collect(limit, sp.root, texts)
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			res.More = true
		} else if err != nil {
			return nil, err
		}
	}
	return res, nil
}
