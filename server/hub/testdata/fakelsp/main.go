// Command fakelsp is a language server for tests of the node's language
// service. It keeps the documents it is sent, applying incremental changes,
// and answers from their text:
//
//   - diagnostics: an error on every "ERROR", published with the version;
//   - hover: the word at the position, in Markdown;
//   - definition: where "func <word>" is, in any open document;
//   - completion: "alpha" replacing the word before the position and "beta",
//     resolved with documentation and an import;
//   - document symbols: a class for each "class <name> {" up to the next
//     line "}", a function for each "func <name>", a method within a
//     class; flat, with the names of their containers, when
//     $FAKELSP_SYMBOLS=flat;
//   - code actions, for each "found ERROR" diagnostic the client passes:
//     "Replace ERROR with OK", preferred, with its edit; "Fix ERROR
//     everywhere", resolved with the edits of ERROR in the document and in
//     each file a line "ALSO <path>" names, on disk beside it; then always
//     "Run a command" (fake.noop), "Add a header" (fake.header, which asks
//     the client to apply an edit putting "// header" first), "Create a
//     file" (an edit making new.fk), and "Organize imports" when there are
//     lines "import <name>" out of order;
//   - rename: the whole words alike of the word at the position, in the
//     open documents and in the files the document's lines "ALSO <path>"
//     name, on disk; asked ahead, the word, refused for a keyword (func,
//     class, import). A new name with a space is refused; "RENAMEFILE"
//     also renames the file to renamed.fk. $FAKELSP_PREPARE=0 makes it
//     not say ahead;
//   - references: those words, in the same files, without those after
//     "func " unless the declaration is asked for; implementation: each
//     "impl <word>"; type definition: for a line "var <word> <type>", the
//     line "type <type>", as a link;
//   - signature help after "(" and ",", again after ")": the signatures
//     "name(params) result" of each line "func name(params) result" of
//     the open documents, the first with its parameters' labels as text,
//     the others as offsets, at the parameter the commas before the
//     position count;
//   - formatting, of the whole document or of a range of lines: lines
//     without trailing spaces, their leading tabs spaces when asked.
//   - inlay hints, of those in the range asked: before each " :=" the type
//     ": int" in two parts; after each "(" that follows a letter and is not
//     followed by ")" the parameter "n:", padded on its right, with the
//     Markdown tooltip "the **n**";
//   - workspace symbols: a function for each "func <name>" of the open
//     documents whose name holds the query, in the container "fake"; for
//     the query "many", 150 functions many1 to many150, at the start of the
//     first open document.
//
// A document that holds "CRASH" makes it exit; one that holds "EATMEM <n>"
// makes it take n MiB, after which it shows a warning "ate <n> MiB".
//
// $FAKELSP_LOG names a file it appends every message it gets to, one JSON
// object per line, after a "start" one with its pid. $FAKELSP_CRASH=start
// makes it exit at once; $FAKELSP_HANG=1 makes it ignore shutdown and exit.
// $FAKELSP_ENCODING is the position encoding it announces; it counts in
// UTF-16 otherwise.
// $FAKELSP_OLD=1 makes it announce neither inlay hints nor workspace
// symbols, as a server before them.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type span struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

var (
	// pending is the request waiting for the client's answer to ours.
	pending  *message
	out      = bufio.NewWriter(os.Stdout)
	logFile  *os.File
	encoding = os.Getenv("FAKELSP_ENCODING")
	docs     = map[string]string{}
	versions = map[string]int64{}
	eaten    [][]byte
)

func main() {
	if path := os.Getenv("FAKELSP_LOG"); path != "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			fail(err)
		}
		logFile = f
	}
	record("start", json.RawMessage(strconv.Itoa(os.Getpid())))
	fmt.Fprintln(os.Stderr, "fakelsp started")
	if os.Getenv("FAKELSP_CRASH") == "start" {
		fail(fmt.Errorf("crashing at start as asked"))
	}
	in := bufio.NewReader(os.Stdin)
	for {
		body, err := readFrame(in)
		if err == io.EOF {
			return
		}
		if err != nil {
			fail(err)
		}
		var msg message
		if err := json.Unmarshal(body, &msg); err != nil {
			fail(err)
		}
		if msg.Method == "" {
			// The answer to our workspace/applyEdit: the command that asked
			// for it is done.
			var res struct {
				Result json.RawMessage `json:"result"`
			}
			json.Unmarshal(body, &res)
			record("applyEdit/answer", res.Result)
			reply(*pending, nil)
			pending = nil
			continue
		}
		record(msg.Method, msg.Params)
		handle(msg)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fakelsp:", err)
	os.Exit(2)
}

func record(method string, params json.RawMessage) {
	if logFile != nil {
		line, _ := json.Marshal(map[string]any{"method": method, "params": params})
		logFile.Write(append(line, '\n'))
	}
}

func readFrame(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(name, "Content-Length") {
			if length, err = strconv.Atoi(strings.TrimSpace(value)); err != nil {
				return nil, err
			}
		}
	}
	body := make([]byte, length)
	_, err := io.ReadFull(r, body)
	return body, err
}

func send(msg message) {
	msg.JSONRPC = "2.0"
	body, _ := json.Marshal(msg)
	fmt.Fprintf(out, "Content-Length: %d\r\n\r\n%s", len(body), body)
	out.Flush()
}

func reply(msg message, result any) {
	if result == nil {
		result = json.RawMessage("null")
	}
	send(message{ID: msg.ID, Result: result})
}

func notify(method string, params any) {
	raw, _ := json.Marshal(params)
	send(message{Method: method, Params: raw})
}

type docParams struct {
	TextDocument struct {
		URI     string `json:"uri"`
		Text    string `json:"text"`
		Version int64  `json:"version"`
	} `json:"textDocument"`
	Position       position `json:"position"`
	ContentChanges []struct {
		Range *span  `json:"range"`
		Text  string `json:"text"`
	} `json:"contentChanges"`
}

func handle(msg message) {
	var p docParams
	json.Unmarshal(msg.Params, &p)
	uri := p.TextDocument.URI
	hang := os.Getenv("FAKELSP_HANG") == "1"
	switch msg.Method {
	case "initialize":
		caps := map[string]any{
			"textDocumentSync":                map[string]any{"openClose": true, "change": 2, "save": map[string]any{"includeText": true}},
			"completionProvider":              map[string]any{"triggerCharacters": []string{"."}, "resolveProvider": true},
			"hoverProvider":                   true,
			"definitionProvider":              true,
			"documentSymbolProvider":          true,
			"codeActionProvider":              map[string]any{"codeActionKinds": []string{"quickfix", "refactor.rewrite", "source.organizeImports"}, "resolveProvider": true},
			"executeCommandProvider":          map[string]any{"commands": []string{"fake.noop", "fake.header"}},
			"renameProvider":                  map[string]any{"prepareProvider": true},
			"referencesProvider":              true,
			"implementationProvider":          true,
			"typeDefinitionProvider":          true,
			"signatureHelpProvider":           map[string]any{"triggerCharacters": []string{"(", ","}, "retriggerCharacters": []string{")"}},
			"documentFormattingProvider":      true,
			"documentRangeFormattingProvider": true,
			"inlayHintProvider":               true,
			"workspaceSymbolProvider":         true,
		}
		if os.Getenv("FAKELSP_OLD") == "1" {
			delete(caps, "inlayHintProvider")
			delete(caps, "workspaceSymbolProvider")
		}
		if os.Getenv("FAKELSP_PREPARE") == "0" {
			caps["renameProvider"] = true
		}
		if encoding != "" {
			caps["positionEncoding"] = encoding
		}
		reply(msg, map[string]any{"capabilities": caps, "serverInfo": map[string]string{"name": "fakelsp", "version": "1.0.0"}})
	case "shutdown":
		if !hang {
			reply(msg, nil)
		}
	case "exit":
		if !hang {
			os.Exit(0)
		}
	case "textDocument/didOpen":
		docs[uri], versions[uri] = p.TextDocument.Text, p.TextDocument.Version
		changed(uri, p.TextDocument.Version)
	case "textDocument/didChange":
		text := docs[uri]
		for _, c := range p.ContentChanges {
			if c.Range == nil {
				text = c.Text
				continue
			}
			text = text[:offset(text, c.Range.Start)] + c.Text + text[offset(text, c.Range.End):]
		}
		docs[uri], versions[uri] = text, p.TextDocument.Version
		changed(uri, p.TextDocument.Version)
	case "textDocument/didClose":
		delete(docs, uri)
	case "textDocument/hover":
		text := docs[uri]
		start, end := word(text, offset(text, p.Position))
		reply(msg, map[string]any{
			"contents": map[string]string{"kind": "markdown", "value": "**" + text[start:end] + "**"},
			"range":    span{at(text, start), at(text, end)},
		})
	case "textDocument/definition":
		text := docs[uri]
		start, end := word(text, offset(text, p.Position))
		needle := "func " + text[start:end]
		var found []map[string]any
		for u, t := range docs {
			if i := strings.Index(t, needle); i >= 0 {
				found = append(found, map[string]any{"uri": u, "range": span{at(t, i+5), at(t, i+len(needle))}})
			}
		}
		reply(msg, found)
	case "textDocument/completion":
		text := docs[uri]
		end := offset(text, p.Position)
		start, _ := word(text, end)
		reply(msg, map[string]any{"isIncomplete": false, "items": []map[string]any{
			{"label": "alpha", "kind": 3, "textEdit": map[string]any{"newText": "alpha", "range": span{at(text, start), at(text, end)}}},
			{"label": "beta", "kind": 6, "insertText": "beta"},
		}})
	case "completionItem/resolve":
		var item map[string]any
		json.Unmarshal(msg.Params, &item)
		item["documentation"] = map[string]string{"kind": "markdown", "value": fmt.Sprintf("docs for %v", item["label"])}
		item["additionalTextEdits"] = []map[string]any{{"range": span{}, "newText": "import x\n"}}
		reply(msg, item)
	case "textDocument/documentSymbol":
		reply(msg, symbols(uri, docs[uri]))
	case "textDocument/codeAction":
		var params struct {
			Context struct {
				Diagnostics []struct {
					Range   span   `json:"range"`
					Message string `json:"message"`
				} `json:"diagnostics"`
			} `json:"context"`
		}
		json.Unmarshal(msg.Params, &params)
		var actions []map[string]any
		for _, d := range params.Context.Diagnostics {
			if d.Message == "found ERROR" {
				actions = append(actions,
					map[string]any{"title": "Replace ERROR with OK", "kind": "quickfix", "isPreferred": true,
						"edit": map[string]any{"changes": map[string]any{uri: []map[string]any{{"range": d.Range, "newText": "OK"}}}}},
					map[string]any{"title": "Fix ERROR everywhere", "kind": "quickfix", "data": map[string]string{"uri": uri}})
			}
		}
		actions = append(actions,
			map[string]any{"title": "Run a command", "kind": "refactor.rewrite", "command": map[string]any{"title": "Run", "command": "fake.noop", "arguments": []string{uri}}},
			map[string]any{"title": "Add a header", "kind": "refactor.rewrite", "command": map[string]any{"title": "Add", "command": "fake.header", "arguments": []string{uri}}},
			map[string]any{"title": "Create a file", "kind": "refactor.rewrite", "edit": map[string]any{"documentChanges": []map[string]any{
				{"kind": "create", "uri": uri[:strings.LastIndexByte(uri, '/')+1] + "new.fk"}}}})
		if edit := organize(docs[uri]); edit != nil {
			actions = append(actions, map[string]any{"title": "Organize imports", "kind": "source.organizeImports",
				"edit": map[string]any{"changes": map[string]any{uri: []map[string]any{edit}}}})
		}
		reply(msg, actions)
	case "codeAction/resolve":
		var action struct {
			Data struct {
				URI string `json:"uri"`
			} `json:"data"`
		}
		json.Unmarshal(msg.Params, &action)
		var item map[string]any
		json.Unmarshal(msg.Params, &item)
		item["edit"] = map[string]any{"documentChanges": everywhere(action.Data.URI)}
		reply(msg, item)
	case "textDocument/prepareRename":
		text := docs[uri]
		start, end := word(text, offset(text, p.Position))
		switch w := text[start:end]; w {
		case "":
			reply(msg, nil)
		case "func", "class", "import":
			send(message{ID: msg.ID, Error: map[string]any{"code": -32803, "message": "the keyword " + w + " cannot be renamed"}})
		default:
			reply(msg, map[string]any{"range": span{at(text, start), at(text, end)}, "placeholder": w})
		}
	case "textDocument/rename":
		var params struct {
			NewName string `json:"newName"`
		}
		json.Unmarshal(msg.Params, &params)
		if params.NewName == "" || strings.Contains(params.NewName, " ") {
			send(message{ID: msg.ID, Error: map[string]any{"code": -32803, "message": fmt.Sprintf("%q is not a valid name", params.NewName)}})
			break
		}
		text := docs[uri]
		start, end := word(text, offset(text, p.Position))
		var changes []map[string]any
		for _, f := range related(uri) {
			var edits []map[string]any
			for _, i := range wholeWords(f.text, text[start:end]) {
				edits = append(edits, map[string]any{"range": span{at(f.text, i), at(f.text, i+end-start)}, "newText": params.NewName})
			}
			if edits != nil {
				changes = append(changes, map[string]any{"textDocument": map[string]any{"uri": f.uri, "version": f.version}, "edits": edits})
			}
		}
		if params.NewName == "RENAMEFILE" {
			changes = append(changes, map[string]any{"kind": "rename", "oldUri": uri, "newUri": uri[:strings.LastIndexByte(uri, '/')+1] + "renamed.fk"})
		}
		reply(msg, map[string]any{"documentChanges": changes})
	case "textDocument/references":
		var params struct {
			Context struct {
				IncludeDeclaration bool `json:"includeDeclaration"`
			} `json:"context"`
		}
		json.Unmarshal(msg.Params, &params)
		text := docs[uri]
		start, end := word(text, offset(text, p.Position))
		found := []map[string]any{}
		for _, f := range related(uri) {
			for _, i := range wholeWords(f.text, text[start:end]) {
				if params.Context.IncludeDeclaration || !strings.HasSuffix(f.text[:i], "func ") {
					found = append(found, map[string]any{"uri": f.uri, "range": span{at(f.text, i), at(f.text, i+end-start)}})
				}
			}
		}
		// Last first: the node puts them in order.
		slices.Reverse(found)
		reply(msg, found)
	case "textDocument/implementation":
		text := docs[uri]
		start, end := word(text, offset(text, p.Position))
		found := []map[string]any{}
		for u, t := range docs {
			for _, i := range wholeWords(t, "impl "+text[start:end]) {
				found = append(found, map[string]any{"uri": u, "range": span{at(t, i), at(t, i+5+end-start)}})
			}
		}
		reply(msg, found)
	case "textDocument/typeDefinition":
		text := docs[uri]
		start, end := word(text, offset(text, p.Position))
		var found []map[string]any
		for _, l := range strings.Split(text, "\n") {
			if f := strings.Fields(l); len(f) == 3 && f[0] == "var" && f[1] == text[start:end] {
				for u, t := range docs {
					if i := strings.Index(t, "type "+f[2]); i >= 0 {
						lineEnd := i + strings.IndexByte(t[i:]+"\n", '\n')
						found = append(found, map[string]any{"targetUri": u, "targetRange": span{at(t, i), at(t, lineEnd)}, "targetSelectionRange": span{at(t, i+5), at(t, i+5+len(f[2]))}})
					}
				}
			}
		}
		reply(msg, found)
	case "textDocument/signatureHelp":
		reply(msg, signatures(docs[uri], offset(docs[uri], p.Position)))
	case "textDocument/formatting", "textDocument/rangeFormatting":
		var params struct {
			Options struct {
				TabSize      int  `json:"tabSize"`
				InsertSpaces bool `json:"insertSpaces"`
			} `json:"options"`
			Range *span `json:"range"`
		}
		json.Unmarshal(msg.Params, &params)
		text := docs[uri]
		edits := []map[string]any{}
		at0 := 0
		for i, l := range strings.Split(text, "\n") {
			lineStart := at0
			at0 += len(l) + 1
			if params.Range != nil && (i < params.Range.Start.Line || i > params.Range.End.Line) {
				continue
			}
			body := strings.TrimLeft(l, "\t")
			formatted := strings.TrimRight(l, " \t")
			if params.Options.InsertSpaces {
				formatted = strings.Repeat(" ", params.Options.TabSize*(len(l)-len(body))) + strings.TrimRight(body, " \t")
			}
			if formatted != l {
				edits = append(edits, map[string]any{"range": span{at(text, lineStart), at(text, lineStart+len(l))}, "newText": formatted})
			}
		}
		reply(msg, edits)
	case "textDocument/inlayHint":
		var params struct {
			Range span `json:"range"`
		}
		json.Unmarshal(msg.Params, &params)
		reply(msg, inlayHints(docs[uri], offset(docs[uri], params.Range.Start), offset(docs[uri], params.Range.End)))
	case "workspace/symbol":
		var params struct {
			Query string `json:"query"`
		}
		json.Unmarshal(msg.Params, &params)
		reply(msg, workspaceSymbols(params.Query))
	case "workspace/executeCommand":
		var params struct {
			Command   string   `json:"command"`
			Arguments []string `json:"arguments"`
		}
		json.Unmarshal(msg.Params, &params)
		if params.Command != "fake.header" {
			reply(msg, nil)
			break
		}
		pending = &msg
		send(message{ID: json.RawMessage(`"apply"`), Method: "workspace/applyEdit", Params: mustJSON(map[string]any{"edit": map[string]any{
			"changes": map[string]any{params.Arguments[0]: []map[string]any{{"range": span{}, "newText": "// header\n"}}}}})})
	default:
		if msg.ID != nil {
			reply(msg, nil)
		}
	}
}

func mustJSON(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}

// symbol is a class or a function of a document.
type symbol struct {
	Name     string    `json:"name"`
	Kind     int       `json:"kind"`
	Range    span      `json:"range"`
	Select   span      `json:"selectionRange"`
	Children []*symbol `json:"children,omitempty"`
}

// symbols are the document symbols of text, a tree or, as
// $FAKELSP_SYMBOLS=flat asks, SymbolInformations.
func symbols(uri, text string) any {
	var top []*symbol
	var class *symbol
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		name, kind := "", 0
		switch {
		case strings.HasPrefix(l, "class ") && strings.HasSuffix(l, "{"):
			name, kind = strings.Fields(l)[1], 5
		case strings.Contains(l, "func "):
			rest := l[strings.Index(l, "func ")+5:]
			name, kind = rest[:strings.IndexAny(rest+"(", "( ")], 12
		case l == "}" && class != nil:
			class.Range.End = position{Line: i, Character: 1}
			class = nil
			continue
		default:
			continue
		}
		col := strings.Index(l, name)
		s := &symbol{Name: name, Kind: kind, Range: span{position{i, 0}, position{i, len(l)}}, Select: span{position{i, col}, position{i, col + len(name)}}}
		switch {
		case kind == 5:
			class = s
			top = append(top, s)
		case class != nil:
			s.Kind = 6
			class.Children = append(class.Children, s)
		default:
			top = append(top, s)
		}
	}
	if os.Getenv("FAKELSP_SYMBOLS") != "flat" {
		return top
	}
	var flat []map[string]any
	var walk func(list []*symbol, container string)
	walk = func(list []*symbol, container string) {
		for _, s := range list {
			info := map[string]any{"name": s.Name, "kind": s.Kind, "location": map[string]any{"uri": uri, "range": s.Range}}
			if container != "" {
				info["containerName"] = container
			}
			flat = append(flat, info)
			walk(s.Children, s.Name)
		}
	}
	walk(top, "")
	return flat
}

// everywhere are the edits of ERROR to OK in the document at uri, of its
// version, and in the files its lines "ALSO <path>" name, on disk.
func everywhere(uri string) []map[string]any {
	text := docs[uri]
	out := []map[string]any{{"textDocument": map[string]any{"uri": uri, "version": versions[uri]}, "edits": replaceErrors(text)}}
	for _, l := range strings.Split(text, "\n") {
		if other, ok := strings.CutPrefix(l, "ALSO "); ok {
			otherURI := uri[:strings.LastIndexByte(uri, '/')+1] + other
			data, err := os.ReadFile(strings.TrimPrefix(otherURI, "file://"))
			if err != nil {
				fail(err)
			}
			out = append(out, map[string]any{"textDocument": map[string]any{"uri": otherURI, "version": nil}, "edits": replaceErrors(string(data))})
		}
	}
	return out
}

func replaceErrors(text string) []map[string]any {
	var edits []map[string]any
	for i := 0; ; i += 5 {
		j := strings.Index(text[i:], "ERROR")
		if j < 0 {
			return edits
		}
		i += j
		edits = append(edits, map[string]any{"range": span{at(text, i), at(text, i+5)}, "newText": "OK"})
	}
}

// organize is the edit sorting the lines "import <name>" of text, nil when
// they are in order.
func organize(text string) map[string]any {
	lines := strings.Split(text, "\n")
	first, last := -1, -1
	for i, l := range lines {
		if strings.HasPrefix(l, "import ") {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return nil
	}
	imports := slices.Clone(lines[first : last+1])
	slices.Sort(imports)
	if slices.Equal(imports, lines[first:last+1]) {
		return nil
	}
	return map[string]any{"range": span{position{first, 0}, position{last, len(lines[last])}}, "newText": strings.Join(imports, "\n")}
}

// changed publishes the diagnostics of a document and does what it says.
func changed(uri string, version int64) {
	text := docs[uri]
	if strings.Contains(text, "CRASH") {
		fail(fmt.Errorf("crashing as %s says", uri))
	}
	if _, rest, ok := strings.Cut(text, "EATMEM "); ok {
		n, _ := strconv.Atoi(strings.Fields(rest)[0])
		block := make([]byte, n<<20)
		for i := range block {
			block[i] = 1
		}
		eaten = append(eaten, block)
		notify("window/showMessage", map[string]any{"type": 2, "message": fmt.Sprintf("ate %d MiB", n)})
	}
	diags := []map[string]any{}
	for i := 0; ; {
		j := strings.Index(text[i:], "ERROR")
		if j < 0 {
			break
		}
		i += j
		diags = append(diags, map[string]any{
			"range":    span{at(text, i), at(text, i+5)},
			"severity": 1, "message": "found ERROR", "source": "fakelsp", "code": 7,
		})
		i += 5
	}
	notify("textDocument/publishDiagnostics", map[string]any{"uri": uri, "version": version, "diagnostics": diags})
}

// word is the identifier around off.
func word(text string, off int) (int, int) {
	isWord := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	start, end := off, off
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		if !isWord(r) {
			break
		}
		start -= size
	}
	for end < len(text) {
		r, size := utf8.DecodeRuneInString(text[end:])
		if !isWord(r) {
			break
		}
		end += size
	}
	return start, end
}

// units counts r in the announced encoding.
func units(r rune) int {
	switch {
	case encoding == "utf-8":
		return utf8.RuneLen(r)
	case r > 0xFFFF:
		return 2
	}
	return 1
}

func offset(text string, p position) int {
	off := 0
	for line := 0; line < p.Line; line++ {
		i := strings.IndexByte(text[off:], '\n')
		if i < 0 {
			return len(text)
		}
		off += i + 1
	}
	for n := 0; n < p.Character && off < len(text) && text[off] != '\n'; {
		r, size := utf8.DecodeRuneInString(text[off:])
		n += units(r)
		off += size
	}
	return off
}

func at(text string, off int) position {
	var p position
	for _, r := range text[:off] {
		if r == '\n' {
			p = position{Line: p.Line + 1}
			continue
		}
		p.Character += units(r)
	}
	return p
}

// file is a document's text, open or on disk.
type file struct {
	uri, text string
	// version is the open document's, nil on disk.
	version any
}

// related are the open documents and the files the lines "ALSO <path>" of
// the document at uri name, on disk, in the order of their URIs.
func related(uri string) []file {
	var out []file
	for u, t := range docs {
		out = append(out, file{u, t, versions[u]})
	}
	for _, l := range strings.Split(docs[uri], "\n") {
		if other, ok := strings.CutPrefix(l, "ALSO "); ok {
			otherURI := uri[:strings.LastIndexByte(uri, '/')+1] + other
			if _, open := docs[otherURI]; open {
				continue
			}
			data, err := os.ReadFile(strings.TrimPrefix(otherURI, "file://"))
			if err != nil {
				fail(err)
			}
			out = append(out, file{uri: otherURI, text: string(data)})
		}
	}
	slices.SortFunc(out, func(a, b file) int { return strings.Compare(a.uri, b.uri) })
	return out
}

// wholeWords are the offsets of needle in text where no letter or digit
// goes on either side of it.
func wholeWords(text, needle string) []int {
	isWord := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	var out []int
	for i := 0; needle != ""; i += len(needle) {
		j := strings.Index(text[i:], needle)
		if j < 0 {
			return out
		}
		i += j
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(needle):])
		if !isWord(before) && !isWord(after) {
			out = append(out, i)
		}
	}
	return out
}

// signatures is the signature help at off of text: the call it is in, of
// the innermost "(" not closed before it, and the parameter its commas
// count; nil outside any.
func signatures(text string, off int) any {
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
	if open < 0 {
		return nil
	}
	start, _ := word(text, open)
	name := text[start:open]
	var sigs []map[string]any
	for _, t := range docs {
		for _, l := range strings.Split(t, "\n") {
			rest, ok := strings.CutPrefix(l, "func "+name+"(")
			if !ok {
				continue
			}
			label := name + "(" + rest
			args := rest[:strings.IndexByte(rest, ')')]
			var params []map[string]any
			at := len(name) + 1
			for _, a := range strings.Split(args, ", ") {
				param := map[string]any{"label": a, "documentation": "the " + strings.Fields(a + " x")[0]}
				if len(sigs) > 0 {
					param["label"] = []int{count(label[:at]), count(label[:at+len(a)])}
				}
				params = append(params, param)
				at += len(a) + 2
			}
			sigs = append(sigs, map[string]any{"label": label, "documentation": map[string]string{"kind": "markdown", "value": "Calls **" + name + "**."}, "parameters": params})
		}
	}
	slices.SortFunc(sigs, func(a, b map[string]any) int { return strings.Compare(a["label"].(string), b["label"].(string)) })
	return map[string]any{"signatures": sigs, "activeSignature": 0, "activeParameter": commas}
}

// count is the length of s in the announced encoding.
func count(s string) int {
	n := 0
	for _, r := range s {
		n += units(r)
	}
	return n
}

// inlayHints are the hints of text from byte from to byte to.
func inlayHints(text string, from, to int) []map[string]any {
	hints := []map[string]any{}
	for i := 0; i < len(text); i++ {
		switch {
		case i < from || i > to:
		case strings.HasPrefix(text[i:], " :="):
			hints = append(hints, map[string]any{"position": at(text, i), "kind": 1,
				"label": []map[string]string{{"value": ": "}, {"value": "int"}}})
		case text[i] == '(' && i > 0 && unicode.IsLetter(rune(text[i-1])) && !strings.HasPrefix(text[i+1:], ")"):
			hints = append(hints, map[string]any{"position": at(text, i+1), "kind": 2, "label": "n:", "paddingRight": true,
				"tooltip": map[string]string{"kind": "markdown", "value": "the **n**"}})
		}
	}
	return hints
}

// workspaceSymbols are the functions of the open documents whose names hold
// query.
func workspaceSymbols(query string) []map[string]any {
	uris := slices.Sorted(maps.Keys(docs))
	found := []map[string]any{}
	if query == "many" {
		for i := range 150 {
			found = append(found, map[string]any{"name": fmt.Sprintf("many%d", i+1), "kind": 12, "containerName": "fake",
				"location": map[string]any{"uri": uris[0], "range": span{}}})
		}
		return found
	}
	for _, u := range uris {
		t := docs[u]
		for i := 0; ; {
			j := strings.Index(t[i:], "func ")
			if j < 0 {
				break
			}
			start := i + j + 5
			end := start + strings.IndexAny(t[start:]+"(", "( \n")
			if strings.Contains(strings.ToLower(t[start:end]), strings.ToLower(query)) {
				found = append(found, map[string]any{"name": t[start:end], "kind": 12, "containerName": "fake",
					"location": map[string]any{"uri": u, "range": span{at(t, start), at(t, end)}}})
			}
			i = end
		}
	}
	return found
}
