package fixture

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The language servers' inlay hints and symbols of the workspace, as gopls
// gives them for Go. The hints of a range are a type after each name a
// ":=" declares, string for a quoted value and int otherwise, and the name
// of each parameter before the argument of a call of a "func name(params)"
// of the workspace's files. The symbols of the workspace are those of its Go
// files (goSymbols) whose names hold the letters of the query in order, a
// method's in its type; with no document of the workspace open, no server
// runs to search them.

var (
	declared = regexp.MustCompile(`(\w+) := (.)`)
	called   = regexp.MustCompile(`(\w+)\(`)
)

// SlowAnswers holds each answer of inlay hints and of workspace symbols for
// d; a call canceled meanwhile is told as "canceled <call>", and one a node
// too old refuses (OldLanguageNode) as "unimplemented <call>". The calls are
// "inlayHints <first line>-<last line> <path> <version>" and
// "workspaceSymbols <query>".
func SlowAnswers(act state.Actions, node string, d time.Duration) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.slow = d
}

// wait holds a call for the node's slow; n.mu is not held.
func (s languageService) wait(ctx context.Context, call string) error {
	s.n.mu.Lock()
	d := s.n.slow
	s.n.mu.Unlock()
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		s.n.mu.Lock()
		s.n.calls = append(s.n.calls, "canceled "+call)
		s.n.mu.Unlock()
		return ctx.Err()
	}
}

func (s languageService) InlayHints(ctx context.Context, req *nodev1.InlayHintsRequest) (*nodev1.InlayHintsResponse, error) {
	first, last := int(req.GetRange().GetStart().GetLine()), int(req.GetRange().GetEnd().GetLine())
	call := fmt.Sprintf("inlayHints %d-%d", first, last)
	if err := s.wait(ctx, call); err != nil {
		return nil, err
	}
	if err := s.lockNew(); err != nil {
		s.n.mu.Lock()
		s.n.calls = append(s.n.calls, "unimplemented "+call)
		s.n.mu.Unlock()
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, text, err := s.question(call, req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	params := map[string][]string{}
	for _, t := range s.goTexts(k.workspace) {
		for _, l := range strings.Split(t, "\n") {
			if m := funcLine.FindStringSubmatch(l); m != nil {
				params[m[2]] = paramNames(l[strings.Index(l, m[2]+"(")+len(m[2])+1:])
			}
		}
	}
	res := &nodev1.InlayHintsResponse{}
	for i, l := range strings.Split(text, "\n") {
		if i < first || i > last {
			continue
		}
		for _, m := range declared.FindAllStringSubmatchIndex(l, -1) {
			typ := map[bool]string{true: "string", false: "int"}[l[m[4]] == '"']
			res.Hints = append(res.Hints, &nodev1.InlayHint{Position: pos(i, m[3]), Label: ": " + typ, Kind: nodev1.InlayHintKind_INLAY_HINT_KIND_TYPE})
		}
		if funcLine.MatchString(l) {
			continue
		}
		for _, m := range called.FindAllStringSubmatchIndex(l, -1) {
			names := params[l[m[2]:m[3]]]
			for j, at := range argumentsAt(l, m[1]) {
				if j < len(names) {
					res.Hints = append(res.Hints, &nodev1.InlayHint{Position: pos(i, at), Label: names[j] + ":", Kind: nodev1.InlayHintKind_INLAY_HINT_KIND_PARAMETER, PaddingRight: true})
				}
			}
		}
	}
	slices.SortStableFunc(res.Hints, func(a, b *nodev1.InlayHint) int {
		return cmp.Or(cmp.Compare(a.Position.Line, b.Position.Line), cmp.Compare(a.Position.Character, b.Position.Character))
	})
	return res, nil
}

func pos(line, char int) *nodev1.Position {
	return &nodev1.Position{Line: int32(line), Character: int32(char)}
}

// paramNames are the names of the parameters a declaration lists, from
// after its "(": "a, b int, c string)" names a, b and c.
func paramNames(list string) []string {
	list, _, _ = strings.Cut(list, ")")
	var out []string
	for _, p := range strings.Split(list, ",") {
		if f := strings.Fields(p); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}

// argumentsAt are where the arguments of a call start, its "(" before
// from, the spaces before each left out.
func argumentsAt(line string, from int) []int {
	var out []int
	depth, start := 0, from
	for i := from; i < len(line); i++ {
		switch line[i] {
		case '(':
			depth++
		case ',', ')':
			if depth > 0 {
				if line[i] == ')' {
					depth--
				}
				continue
			}
			for start < i && line[start] == ' ' {
				start++
			}
			if start < i {
				out = append(out, start)
			}
			if line[i] == ')' {
				return out
			}
			start = i + 1
		}
	}
	return out
}

func (s languageService) WorkspaceSymbols(ctx context.Context, req *nodev1.WorkspaceSymbolsRequest) (*nodev1.WorkspaceSymbolsResponse, error) {
	call := "workspaceSymbols " + req.GetQuery()
	if err := s.wait(ctx, call); err != nil {
		return nil, err
	}
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	l := s.n.leases[req.GetLease()]
	if l == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "租约已结束")
	}
	s.n.calls = append(s.n.calls, call)
	if !slices.ContainsFunc(slices.Collect(maps.Keys(s.n.docs)), func(k langKey) bool { return k.workspace == l.workspace }) {
		return &nodev1.WorkspaceSymbolsResponse{NoServer: true}, nil
	}
	res := &nodev1.WorkspaceSymbolsResponse{}
	texts := s.goTexts(l.workspace)
	for _, path := range slices.Sorted(maps.Keys(texts)) {
		lines := strings.Split(texts[path], "\n")
		var add func(syms []*nodev1.DocumentSymbol, container string)
		add = func(syms []*nodev1.DocumentSymbol, container string) {
			for _, sym := range syms {
				if matches(sym.GetName(), req.GetQuery()) {
					at := sym.GetSelection()
					res.Symbols = append(res.Symbols, &nodev1.WorkspaceSymbol{Name: sym.GetName(), Kind: sym.GetKind(), Container: container,
						Location: &nodev1.Location{Path: path, Range: at, Line: lines[at.GetStart().GetLine()]}})
				}
				add(sym.GetChildren(), sym.GetName())
			}
		}
		add(goSymbols(texts[path]), "main")
	}
	return res, nil
}

// matches reports whether name has the letters of query in order, ignoring
// case.
func matches(name, query string) bool {
	q := []rune(strings.ToLower(query))
	for _, r := range strings.ToLower(name) {
		if len(q) > 0 && r == q[0] {
			q = q[1:]
		}
	}
	return len(q) == 0
}
