package fixture

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The language servers' outlines and code actions, as gopls gives them for
// Go. A document's symbols are its types (their fields and methods inside,
// a type spanning its methods), functions, constants and variables. Its code actions on
// a line with an ERROR are the quick fixes "Replace ERROR with OK"
// (preferred) and "Fix ERROR in every file", which also writes the other Go
// files of the workspace with an ERROR, but one with a STALE, which it says
// changed since; on any line "Extract function" and "Inline call"
// (refactorings, which change nothing), "Add a doc comment" (a source action
// putting a comment first); and on the whole file "Organize imports" while
// the lines of its import block are out of order, and "Fix all" while it
// has an ERROR.

// OldLanguageNode makes a node answer the calls of the outline, the code
// actions and those after them (refactor.go) Unimplemented, as a node of the
// language service before them, though its servers say they have them.
func OldLanguageNode(act state.Actions, node string) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.old = true
}

// lockNew locks the node's service for a call of the outline or the code
// actions, failing as a node without them does.
func (s languageService) lockNew() error {
	if err := s.lock(); err != nil {
		return err
	}
	if s.n.old {
		s.n.mu.Unlock()
		return errUnimplemented
	}
	return nil
}

var (
	typeLine   = regexp.MustCompile(`^type (\w+) struct \{$`)
	fieldLine  = regexp.MustCompile(`^\t(\w+) `)
	funcLine   = regexp.MustCompile(`^func (?:\(\w+ \*?(\w+)\) )?(\w+)\(`)
	declLine   = regexp.MustCompile(`^(const|var) (\w+)`)
	importLine = regexp.MustCompile(`^\t"[^"]+"$`)
)

// goSymbols are the symbols of a Go text as gopls nests them.
func goSymbols(text string) []*nodev1.DocumentSymbol {
	lines := strings.Split(text, "\n")
	var top []*nodev1.DocumentSymbol
	types := map[string]*nodev1.DocumentSymbol{}
	// end is the line from i that closes a block opened on it.
	end := func(i int) int {
		if strings.HasSuffix(lines[i], "}") {
			return i
		}
		for j := i + 1; j < len(lines); j++ {
			if lines[j] == "}" || lines[j] == ")" {
				return j
			}
		}
		return i
	}
	symbol := func(name string, kind int32, line, col, last int) *nodev1.DocumentSymbol {
		return &nodev1.DocumentSymbol{Name: name, Kind: kind, Range: span(line, 0, last, len(lines[last])), Selection: span(line, col, line, col+len(name))}
	}
	for i, l := range lines {
		switch m := funcLine.FindStringSubmatch(l); {
		case typeLine.MatchString(l):
			name := typeLine.FindStringSubmatch(l)[1]
			t := symbol(name, 23, i, 5, end(i))
			for j := i + 1; j < int(t.Range.End.Line); j++ {
				if f := fieldLine.FindStringSubmatch(lines[j]); f != nil {
					t.Children = append(t.Children, symbol(f[1], 8, j, 1, j))
				}
			}
			types[name] = t
			top = append(top, t)
		case m != nil && types[m[1]] != nil:
			// A method goes in its type, which spans it.
			t := types[m[1]]
			t.Children = append(t.Children, symbol(m[2], 6, i, strings.Index(l, m[2]+"("), end(i)))
			t.Range.End = t.Children[len(t.Children)-1].Range.End
		case m != nil:
			top = append(top, symbol(m[2], 12, i, 5, end(i)))
		case declLine.MatchString(l):
			d := declLine.FindStringSubmatch(l)
			top = append(top, symbol(d[2], map[string]int32{"const": 14, "var": 13}[d[1]], i, len(d[1])+1, i))
		}
	}
	return top
}

func (s languageService) DocumentSymbols(_ context.Context, req *nodev1.DocumentSymbolsRequest) (*nodev1.DocumentSymbolsResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("symbols", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	return &nodev1.DocumentSymbolsResponse{Symbols: goSymbols(text)}, nil
}

// fixtureAction is a code action the node offers, and what applying it does
// to the text of its document; written are the other files it writes.
type fixtureAction struct {
	action *nodev1.CodeAction
	edits  func(text string) []*nodev1.TextEdit
	others bool
}

// replaceAll are the edits putting with in place of each word of text.
func replaceAll(text, word, with string) []*nodev1.TextEdit {
	var out []*nodev1.TextEdit
	for line, l := range strings.Split(text, "\n") {
		for _, m := range regexp.MustCompile(regexp.QuoteMeta(word)).FindAllStringIndex(l, -1) {
			out = append(out, &nodev1.TextEdit{Range: span(line, m[0], line, m[1]), Text: with})
		}
	}
	return out
}

// organized is the edit sorting the import block of text, nil when it is in
// order.
func organized(text string) []*nodev1.TextEdit {
	lines := strings.Split(text, "\n")
	first := slices.Index(lines, "import (") + 1
	if first == 0 {
		return nil
	}
	last := first
	for last < len(lines) && importLine.MatchString(lines[last]) {
		last++
	}
	sorted := slices.Sorted(slices.Values(lines[first:last]))
	if slices.Equal(sorted, lines[first:last]) {
		return nil
	}
	return []*nodev1.TextEdit{{Range: span(first, 0, last-1, len(lines[last-1])), Text: strings.Join(sorted, "\n")}}
}

// actionsOf are the actions on the lines of a range of text, of the kinds
// asked for.
func actionsOf(text string, r *nodev1.Range, only []string) []fixtureAction {
	lines := strings.Split(text, "\n")
	errors := false
	for l := r.GetStart().GetLine(); l <= r.GetEnd().GetLine() && int(l) < len(lines); l++ {
		errors = errors || strings.Contains(lines[l], "ERROR")
	}
	none := func(string) []*nodev1.TextEdit { return nil }
	var all []fixtureAction
	if errors {
		all = append(all,
			fixtureAction{&nodev1.CodeAction{Title: "Replace ERROR with OK", Kind: "quickfix", Preferred: true}, func(t string) []*nodev1.TextEdit { return replaceAll(t, "ERROR", "OK")[:1] }, false},
			fixtureAction{&nodev1.CodeAction{Title: "Fix ERROR in every file", Kind: "quickfix"}, func(t string) []*nodev1.TextEdit { return replaceAll(t, "ERROR", "OK") }, true})
	}
	all = append(all,
		fixtureAction{&nodev1.CodeAction{Title: "Extract function", Kind: "refactor.extract"}, none, false},
		fixtureAction{&nodev1.CodeAction{Title: "Inline call", Kind: "refactor.inline"}, none, false},
		fixtureAction{&nodev1.CodeAction{Title: "Add a doc comment", Kind: "source.doc"}, func(string) []*nodev1.TextEdit {
			return []*nodev1.TextEdit{{Range: span(0, 0, 0, 0), Text: "// Package doc.\n"}}
		}, false})
	if edits := organized(text); edits != nil {
		all = append(all, fixtureAction{&nodev1.CodeAction{Title: "Organize imports", Kind: "source.organizeImports"}, func(t string) []*nodev1.TextEdit { return organized(t) }, false})
	}
	if strings.Contains(text, "ERROR") {
		all = append(all, fixtureAction{&nodev1.CodeAction{Title: "Fix all", Kind: "source.fixAll"}, func(t string) []*nodev1.TextEdit { return replaceAll(t, "ERROR", "OK") }, false})
	}
	return slices.DeleteFunc(all, func(a fixtureAction) bool {
		return len(only) > 0 && !slices.ContainsFunc(only, func(o string) bool { return a.action.Kind == o || strings.HasPrefix(a.action.Kind, o+".") })
	})
}

func (s languageService) CodeActions(_ context.Context, req *nodev1.CodeActionsRequest) (*nodev1.CodeActionsResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("actions", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	s.n.list++
	actions := actionsOf(text, req.GetRange(), req.GetOnly())
	// The last four lists apply, as the node keeps them.
	for id := range s.n.actions {
		if id+4 <= s.n.list {
			delete(s.n.actions, id)
		}
	}
	s.n.actions[s.n.list] = actions
	res := &nodev1.CodeActionsResponse{List: s.n.list}
	for _, a := range actions {
		res.Actions = append(res.Actions, a.action)
	}
	return res, nil
}

func (s languageService) ApplyCodeAction(_ context.Context, req *nodev1.ApplyCodeActionRequest) (*nodev1.ApplyCodeActionResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, d, err := s.doc(req.GetDoc())
	if err != nil {
		return nil, err
	}
	list, ok := s.n.actions[req.GetList()]
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "这组代码操作已经过期")
	}
	a := list[req.GetIndex()]
	s.n.calls = append(s.n.calls, fmt.Sprintf("apply %s %s", k.path, a.action.GetTitle()))
	res := &nodev1.ApplyCodeActionResponse{}
	if edits := a.edits(d.text()); len(edits) > 0 {
		res.Edits = []*nodev1.DocumentEdits{{Path: k.path, Version: d.last, Edits: edits}}
	}
	if !a.others {
		return res, nil
	}
	disk := s.a.disk
	for _, fk := range slices.SortedFunc(func(yield func(fileKey) bool) {
		for fk := range disk.texts {
			if !yield(fk) {
				return
			}
		}
	}, func(a, b fileKey) int { return strings.Compare(a.path, b.path) }) {
		text := disk.texts[fk]
		if fk.node != s.node || fk.workspace != k.workspace || fk.path == k.path || !strings.HasSuffix(fk.path, ".go") || !strings.Contains(text, "ERROR") {
			continue
		}
		if strings.Contains(text, "STALE") {
			res.Skipped = append(res.Skipped, &nodev1.SkippedEdit{Path: fk.path, Reason: "读取之后文件又被改动了"})
			continue
		}
		disk.texts[fk] = strings.ReplaceAll(text, "ERROR", "OK")
		disk.changed(fk)
		res.Written = append(res.Written, fk.path)
	}
	return res, nil
}
