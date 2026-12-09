// Command fakelsp is a language server for tests of the node's language
// service. It keeps the documents it is sent, applying incremental changes,
// and answers from their text:
//
//   - diagnostics: an error on every "ERROR", published with the version;
//   - hover: the word at the position, in Markdown;
//   - definition: where "func <word>" is, in any open document;
//   - completion: "alpha" replacing the word before the position and "beta",
//     resolved with documentation and an import.
//
// A document that holds "CRASH" makes it exit; one that holds "EATMEM <n>"
// makes it take n MiB, after which it shows a warning "ate <n> MiB".
//
// $FAKELSP_LOG names a file it appends every message it gets to, one JSON
// object per line, after a "start" one with its pid. $FAKELSP_CRASH=start
// makes it exit at once; $FAKELSP_HANG=1 makes it ignore shutdown and exit.
// $FAKELSP_ENCODING is the position encoding it announces; it counts in
// UTF-16 otherwise.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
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
	out      = bufio.NewWriter(os.Stdout)
	logFile  *os.File
	encoding = os.Getenv("FAKELSP_ENCODING")
	docs     = map[string]string{}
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
			continue // A response to a request of ours.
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
			"textDocumentSync":   map[string]any{"openClose": true, "change": 2, "save": map[string]any{"includeText": true}},
			"completionProvider": map[string]any{"triggerCharacters": []string{"."}, "resolveProvider": true},
			"hoverProvider":      true,
			"definitionProvider": true,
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
		docs[uri] = p.TextDocument.Text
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
		docs[uri] = text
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
	default:
		if msg.ID != nil {
			reply(msg, nil)
		}
	}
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
