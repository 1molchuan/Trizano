package fixture

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The language servers' renames, references, signatures and formatting, as
// gopls gives them for Go. A rename renames the whole words alike of the
// workspace's Go files: the open documents' edits come back, the other files
// are written, but one with a STALE, which it says changed since; a keyword
// cannot be renamed, nor a name to one with a space. References are those
// words, with the text of their lines; implementations the methods of the
// name; a variable's type definition the line "type <its type> ...". The
// signatures of a call are those of the lines "func name(params)" of the
// workspace's files, the parameter at the position the commas before it
// count. Formatting takes the spaces off the ends of the lines.

// goKeywords cannot be renamed.
var goKeywords = []string{"func", "package", "import", "type", "var", "const", "return", "if", "for", "struct"}

// goTexts are the texts of the Go files of a workspace by path, an open
// document's in place of the disk's; n.mu is held.
func (s languageService) goTexts(workspace string) map[string]string {
	texts := map[string]string{}
	for fk, t := range s.a.disk.texts {
		if fk.node == s.node && (fk.workspace == workspace || fk.workspace == "") && strings.HasSuffix(fk.path, ".go") {
			texts[fk.path] = t
		}
	}
	for dk, d := range s.n.docs {
		if dk.workspace == workspace {
			texts[dk.path] = d.text()
		}
	}
	return texts
}

// wholeWords are the places of the whole words alike of word in text, as
// [line, start, end].
func wholeWords(text, word string) [][3]int {
	var out [][3]int
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`)
	for i, l := range strings.Split(text, "\n") {
		for _, m := range re.FindAllStringIndex(l, -1) {
			out = append(out, [3]int{i, m[0], m[1]})
		}
	}
	return out
}

func lineAt(text string, line int) string { return strings.Split(text, "\n")[line] }

func (s languageService) PrepareRename(_ context.Context, req *nodev1.PrepareRenameRequest) (*nodev1.PrepareRenameResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("prepareRename", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	word, start, end := wordAt(text, req.GetPosition())
	switch {
	case word == "":
		return &nodev1.PrepareRenameResponse{Refusal: "这里没有可以重命名的符号"}, nil
	case slices.Contains(goKeywords, word):
		return &nodev1.PrepareRenameResponse{Refusal: "不能重命名关键字 " + word}, nil
	}
	line := int(req.GetPosition().GetLine())
	return &nodev1.PrepareRenameResponse{Range: span(line, start, line, end), Placeholder: word}, nil
}

func (s languageService) Rename(_ context.Context, req *nodev1.RenameRequest) (*nodev1.RenameResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, text, err := s.question("rename", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	if strings.Contains(req.GetNewName(), " ") {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Sprintf("语言服务器 gopls 不能这样重命名：%q 不是合法的名字", req.GetNewName()))
	}
	word, _, _ := wordAt(text, req.GetPosition())
	res := &nodev1.RenameResponse{}
	texts := s.goTexts(k.workspace)
	for _, path := range slices.Sorted(maps.Keys(texts)) {
		places := wholeWords(texts[path], word)
		if len(places) == 0 {
			continue
		}
		if d := s.n.docs[langKey{k.workspace, path}]; d != nil && d.opens[req.GetDoc().GetLease()] > 0 {
			de := &nodev1.DocumentEdits{Path: path, Version: d.last}
			for _, p := range places {
				de.Edits = append(de.Edits, &nodev1.TextEdit{Range: span(p[0], p[1], p[0], p[2]), Text: req.GetNewName()})
			}
			res.Edits = append(res.Edits, de)
			continue
		}
		if strings.Contains(texts[path], "STALE") {
			res.Skipped = append(res.Skipped, &nodev1.SkippedEdit{Path: path, Reason: "读取之后文件又被改动了"})
			continue
		}
		fk := fileKey{s.node, k.workspace, path}
		s.a.disk.texts[fk] = regexp.MustCompile(`\b`+regexp.QuoteMeta(word)+`\b`).ReplaceAllLiteralString(texts[path], req.GetNewName())
		s.a.disk.changed(fk)
		res.Written = append(res.Written, path)
	}
	return res, nil
}

// locations are the places of the lines of a workspace's Go files that
// find matches, its submatch 1 the place; n.mu is held.
func (s languageService) locations(workspace string, find *regexp.Regexp) []*nodev1.Location {
	var out []*nodev1.Location
	texts := s.goTexts(workspace)
	for _, path := range slices.Sorted(maps.Keys(texts)) {
		for i, l := range strings.Split(texts[path], "\n") {
			for _, m := range find.FindAllStringSubmatchIndex(l, -1) {
				out = append(out, &nodev1.Location{Path: path, Range: span(i, m[2], i, m[3]), Line: l})
			}
		}
	}
	return out
}

func (s languageService) References(_ context.Context, req *nodev1.ReferencesRequest) (*nodev1.ReferencesResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, text, err := s.question("references", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	word, _, _ := wordAt(text, req.GetPosition())
	if word == "" {
		return &nodev1.ReferencesResponse{}, nil
	}
	locs := s.locations(k.workspace, regexp.MustCompile(`\b(`+regexp.QuoteMeta(word)+`)\b`))
	if !req.GetIncludeDeclaration() {
		locs = slices.DeleteFunc(locs, func(l *nodev1.Location) bool {
			return strings.HasSuffix(l.Line[:l.Range.Start.Character], "func ")
		})
	}
	return &nodev1.ReferencesResponse{Locations: locs}, nil
}

func (s languageService) Implementation(_ context.Context, req *nodev1.ImplementationRequest) (*nodev1.ImplementationResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, text, err := s.question("implementation", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	word, _, _ := wordAt(text, req.GetPosition())
	return &nodev1.ImplementationResponse{Locations: s.locations(k.workspace, regexp.MustCompile(`^func \(\w+ \*?\w+\) (`+regexp.QuoteMeta(word)+`)\(`))}, nil
}

func (s languageService) TypeDefinition(_ context.Context, req *nodev1.TypeDefinitionRequest) (*nodev1.TypeDefinitionResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, text, err := s.question("typeDefinition", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	word, _, _ := wordAt(text, req.GetPosition())
	m := regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\s*(?::=\s*&?|\s)(\w+)`).FindStringSubmatch(lineAt(text, int(req.GetPosition().GetLine())))
	if m == nil {
		return &nodev1.TypeDefinitionResponse{}, nil
	}
	return &nodev1.TypeDefinitionResponse{Locations: s.locations(k.workspace, regexp.MustCompile(`^type (`+m[1]+`) `))}, nil
}

func (s languageService) SignatureHelp(_ context.Context, req *nodev1.SignatureHelpRequest) (*nodev1.SignatureHelpResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, text, err := s.question("signatureHelp "+req.GetTriggerCharacter(), req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	off := offsetIn(text, req.GetPosition())
	depth, commas, open := 0, 0, -1
scan:
	for i := off - 1; i >= 0; i-- {
		switch text[i] {
		case ')':
			depth++
		case '(':
			if depth == 0 {
				open = i
				break scan
			}
			depth--
		case ',':
			if depth == 0 {
				commas++
			}
		}
	}
	res := &nodev1.SignatureHelpResponse{}
	if open < 0 {
		return res, nil
	}
	start := open
	for start > 0 && regexp.MustCompile(`\w`).MatchString(text[start-1:start]) {
		start--
	}
	name := text[start:open]
	texts := s.goTexts(k.workspace)
	for _, path := range slices.Sorted(maps.Keys(texts)) {
		for _, l := range strings.Split(texts[path], "\n") {
			rest, ok := strings.CutPrefix(l, "func "+name+"(")
			if !ok || name == "" {
				continue
			}
			label := strings.TrimSuffix(name+"("+rest, " {")
			sig := &nodev1.SignatureInformation{Label: label, Documentation: name + " 的说明。", ActiveParameter: -1}
			at := len(name) + 1
			if args := rest[:strings.IndexByte(rest, ')')]; args != "" {
				for _, a := range strings.Split(args, ", ") {
					sig.Parameters = append(sig.Parameters, &nodev1.SignatureParameter{Start: int32(at), End: int32(at + len(a)), Documentation: "参数 " + strings.Fields(a)[0]})
					at += len(a) + 2
				}
			}
			if commas < len(sig.Parameters) {
				sig.ActiveParameter = int32(commas)
			}
			res.Signatures = append(res.Signatures, sig)
		}
	}
	return res, nil
}

// trimmed are the edits taking the spaces off the ends of the lines of text
// from first to last.
func trimmed(text string, first, last int) []*nodev1.TextEdit {
	var out []*nodev1.TextEdit
	for i, l := range strings.Split(text, "\n") {
		if t := strings.TrimRight(l, " \t"); i >= first && i <= last && t != l {
			out = append(out, &nodev1.TextEdit{Range: span(i, len(t), i, len(l))})
		}
	}
	return out
}

func (s languageService) Formatting(_ context.Context, req *nodev1.FormattingRequest) (*nodev1.FormattingResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("formatting", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	return &nodev1.FormattingResponse{Edits: trimmed(text, 0, strings.Count(text, "\n"))}, nil
}

func (s languageService) RangeFormatting(_ context.Context, req *nodev1.RangeFormattingRequest) (*nodev1.RangeFormattingResponse, error) {
	if err := s.lockNew(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("rangeFormatting", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	return &nodev1.RangeFormattingResponse{Edits: trimmed(text, int(req.GetRange().GetStart().GetLine()), int(req.GetRange().GetEnd().GetLine()))}, nil
}
