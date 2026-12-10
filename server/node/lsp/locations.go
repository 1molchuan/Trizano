package lsp

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Where a symbol is used, its implementations and the definition of its
// type: places, as a definition's are, each with the text of its line.

const (
	// maxLocations bounds the places of an answer: more than anyone reads
	// through, few enough for the node to read their files and a picker to
	// lay them out.
	maxLocations = 500
	// maxLine bounds the text of a place's line: a minified file's one line
	// can be megabytes.
	maxLine = 1000
)

// References asks where the symbol at a position is used.
func (m *Manager) References(ctx context.Context, req *nodev1.ReferencesRequest) (*nodev1.ReferencesResponse, error) {
	extra := map[string]any{"context": map[string]any{"includeDeclaration": req.IncludeDeclaration}}
	locs, more, err := m.locations(ctx, req.Doc, req.Version, req.Position, "textDocument/references", "查找引用", func(c capabilities) bool { return c.references }, extra)
	if err != nil {
		return nil, err
	}
	return &nodev1.ReferencesResponse{Locations: locs, More: more}, nil
}

// Implementation asks where the symbol at a position is implemented.
func (m *Manager) Implementation(ctx context.Context, req *nodev1.ImplementationRequest) (*nodev1.ImplementationResponse, error) {
	locs, more, err := m.locations(ctx, req.Doc, req.Version, req.Position, "textDocument/implementation", "转到实现", func(c capabilities) bool { return c.implementation }, nil)
	if err != nil {
		return nil, err
	}
	return &nodev1.ImplementationResponse{Locations: locs, More: more}, nil
}

// TypeDefinition asks where the type of the symbol at a position is defined.
func (m *Manager) TypeDefinition(ctx context.Context, req *nodev1.TypeDefinitionRequest) (*nodev1.TypeDefinitionResponse, error) {
	locs, more, err := m.locations(ctx, req.Doc, req.Version, req.Position, "textDocument/typeDefinition", "转到类型定义", func(c capabilities) bool { return c.typeDefinition }, nil)
	if err != nil {
		return nil, err
	}
	return &nodev1.TypeDefinitionResponse{Locations: locs, More: more}, nil
}

// locations asks a question whose answer is places, as a definition's: the
// first maxLocations of them in the order of their paths and positions, with
// their lines, and whether there were more.
func (m *Manager) locations(ctx context.Context, ref *nodev1.DocumentRef, version int64, at *nodev1.Position, method, what string, answers func(capabilities) bool, extra map[string]any) ([]*nodev1.Location, bool, error) {
	q, err := m.ask(ctx, ref, version, func(q *question) (string, any, error) {
		if !answers(q.r.caps) {
			return "", nil, unanswerable(q, what)
		}
		q.texts = openTexts(q.d.space)
		pos, err := q.at(at)
		params := map[string]any{"textDocument": textDocument(q.d), "position": pos}
		maps.Copy(params, extra)
		return method, params, err
	})
	if err != nil {
		return nil, false, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, false, err
	}
	targets, err := decodeDefinition(raw)
	if err != nil {
		return nil, false, invalidAnswer(err)
	}
	slices.SortFunc(targets, func(a, b definitionTarget) int {
		return cmp.Or(strings.Compare(a.uri, b.uri), cmp.Compare(a.span.Start.Line, b.span.Start.Line), cmp.Compare(a.span.Start.Character, b.span.Start.Character))
	})
	more := len(targets) > maxLocations
	var out []*nodev1.Location
	for _, t := range targets[:min(len(targets), maxLocations)] {
		loc, text, err := q.place(t)
		if err != nil {
			// As a definition's: only places in files can be gone to.
			slog.Debug("location", "server", q.d.srv.spec.Name, "err", err)
			continue
		}
		loc.Line = lineOf(text, int(t.span.Start.Line))
		out = append(out, loc)
	}
	return out, more, nil
}

// lineOf is a line of a text without its ending, cut to maxLine bytes on a
// whole character.
func lineOf(text string, line int) string {
	for range line {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			return ""
		}
		text = text[i+1:]
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	text = strings.TrimSuffix(text, "\r")
	if len(text) > maxLine {
		cut := maxLine
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	return text
}
