package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

// Servers such as jdtls omit fields from workspace/symbol. Narrow the
// search to matching files before requesting their outlines.
type memberSearch struct {
	m          *Manager
	enc        PosEncoding
	res        *nodev1.WorkspaceSymbolsResponse
	query      string
	specs      []ServerSpec
	byLanguage map[string]*run
	open       map[string]string // path to language, including unsaved buffers
}

func (search *memberSearch) collect(ctx context.Context, root string, texts map[string]fileText) error {
	remaining := 32
	// Open buffers replace disk contents, even when the buffer has no match.
	for _, p := range slices.Sorted(maps.Keys(search.open)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		r := search.byLanguage[search.open[p]]
		if r == nil || !strings.Contains(strings.ToLower(texts[p].text), search.query) {
			continue
		}
		if err := search.outline(ctx, r, p, "", ""); err != nil {
			return err
		}
		remaining--
		if remaining == 0 || len(search.res.Symbols) == maxWorkspaceSymbols {
			search.res.More = true
			return nil
		}
	}
	opts := files.GrepOptions{
		Query: search.query, FirstPerFile: true, MaxMatches: remaining,
		Accept: func(p string) bool {
			_, exists := search.open[p]
			return !exists && search.byLanguage[LanguageFor(search.specs, p)] != nil
		},
	}
	more, err := files.WorkspaceIndex.StreamContent(ctx, root, opts, func(batch []*nodev1.ContentMatchGroup) error {
		for _, f := range batch {
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(search.res.Symbols) == maxWorkspaceSymbols {
				search.res.More = true
				return nil
			}
			file, err := files.Read(root, f.Path, "")
			if err != nil {
				return err
			}
			lang := LanguageFor(search.specs, f.Path)
			if err := search.outline(ctx, search.byLanguage[lang], f.Path, lang, file.Text); err != nil {
				return err
			}
		}
		return nil
	})
	search.res.More = search.res.More || more
	return err
}

// Hold a reference on the manager loop so a concurrent editor open shares
// the document and its buffer survives the search.
func (search *memberSearch) outline(ctx context.Context, r *run, p, lang, text string) error {
	m := search.m
	var d *document
	var await func(any) error
	err := m.do(ctx, func() error {
		s := r.srv
		if s.ready() != r {
			return nil
		}
		current := s.space.docs[p]
		if current != nil {
			if current.srv != s {
				return nil
			}
			d = current
			d.opens++
			text = d.text
		} else {
			if lang == "" {
				return nil
			}
			d = m.attach(s, p, lang, text)
			r.didOpen(d)
		}
		var err error
		await, err = r.rpc.beginCall(ctx, "textDocument/documentSymbol", map[string]any{"textDocument": textDocument(d)})
		return err
	})
	if d == nil {
		return err
	}
	var raw json.RawMessage
	if err == nil {
		err = await(&raw)
	}
	m.post(func() {
		if d.opens--; d.opens == 0 {
			m.drop(d)
		}
	})
	if err != nil {
		return answerErr(err)
	}
	var symbols []wireSymbol
	if err := json.Unmarshal(raw, &symbols); err != nil {
		return invalidAnswer(err)
	}
	v := view{server: r.caps.enc, client: search.enc, text: text}
	return search.addMembers(symbols, v, d, "")
}

// Convert positions only for matching declarations. Converting a whole
// outline repeatedly scans the file for every range in it.
func (search *memberSearch) addMembers(list []wireSymbol, v view, d *document, parent string) error {
	res := search.res
	for _, s := range list {
		if err := search.addMembers(s.Children, v, d, s.Name); err != nil {
			return err
		}
		switch s.Kind {
		case 8, 14, 22: // Field, Constant, EnumMember
		default:
			continue
		}
		if !strings.Contains(strings.ToLower(s.Name), search.query) {
			continue
		}
		if len(res.Symbols) == maxWorkspaceSymbols {
			res.More = true
			return nil
		}
		container, span := parent, s.SelectionRange
		if s.Location != nil {
			if abs, err := uriPath(s.Location.URI); err != nil || abs != d.abs {
				continue
			}
			container, span = s.ContainerName, &s.Location.Range
		} else if span == nil {
			span = s.Range
		}
		if span == nil {
			return invalidAnswer(fmt.Errorf("symbol %q has no range", s.Name))
		}
		name, rng := cleanSymbolName(s.Name), v.rng(*span)
		if slices.ContainsFunc(res.Symbols, func(prev *nodev1.WorkspaceSymbol) bool {
			return prev.Name == name && prev.Location.Path == d.path && comparePos(prev.Location.Range.Start, rng.Start) == 0
		}) {
			continue
		}
		loc := &nodev1.Location{Path: d.path, Range: rng, Line: lineOf(v.text, span.Start.Line)}
		res.Symbols = append(res.Symbols, &nodev1.WorkspaceSymbol{Name: name, Kind: s.Kind, Container: cleanSymbolName(container), Location: loc})
	}
	return nil
}
