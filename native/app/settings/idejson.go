package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// The IDE's settings.json (web/src/lib/ideSettings.ts): the device settings
// the IDE window shows as one JSON document under VS Code's names, which
// saving it applies. Keys it does not know are kept as they were written.
// The document may be written as VS Code's are, with comments and a comma
// left after the last member (jsonc.go); what is wrong with it is told with
// the line and the column it is at.

// IDEJSONPath is the path the document is opened under in the IDE's editor.
const IDEJSONPath = "trizano-settings://settings.json"

// ideExtraKey holds colors, language overrides and keys the IDE does not know.
const ideExtraKey = "trizano:ide-settings-extra:v1"

var colorDefaults = map[string]string{SchemeKey: `"default"`, tokenKey: "{}", benchKey: "{}"}

// A setting's JSON name, value and validation live together. The editor and
// language overrides use the same decoder, including the UI's numeric limits.
type jsonEntry struct {
	key         string
	target      entry
	show        func() any
	decode      func(json.RawMessage) (any, error)
	apply       func(any)
	perLanguage bool
}

func option[T ~string | ~int | bool](key string, set *Setting[T]) jsonEntry {
	return jsonEntry{
		key: key, target: set,
		show: func() any { return set.Peek() },
		decode: func(raw json.RawMessage) (any, error) {
			var v T
			valid := string(raw) != "null" && json.Unmarshal(raw, &v) == nil
			if len(set.Choices) != 0 {
				if valid && slices.Contains(set.Choices, v) {
					return v, nil
				}
				names := make([]string, len(set.Choices))
				for i, c := range set.Choices {
					encoded, _ := json.Marshal(c)
					names[i] = string(encoded)
				}
				return nil, fmt.Errorf("%s 必须为 %s", key, strings.Join(names, " / "))
			}
			switch n := any(v).(type) {
			case int:
				if !valid || n < set.Min || n > set.Max {
					return nil, fmt.Errorf("%s 必须为 %d 到 %d 之间的整数", key, set.Min, set.Max)
				}
			case bool:
				if !valid {
					return nil, fmt.Errorf("%s 必须为布尔值", key)
				}
			case string:
				if !valid {
					return nil, fmt.Errorf("%s 必须为字符串", key)
				}
			}
			return v, nil
		},
		apply: func(value any) {
			if value == nil {
				set.sig.Set(set.Default())
				return
			}
			set.sig.Set(value.(T))
		},
	}
}

func fileOption[T ~string | ~int | bool](key string, set *Setting[T]) jsonEntry {
	e := option(key, set)
	e.perLanguage = true
	return e
}

func (s *Settings) ideEntries() []jsonEntry {
	wrap := fileOption("editor.wordWrap", s.CodeWrap)
	wrap.show = func() any {
		switch {
		case !s.CodeWrap.Peek():
			return "off"
		case s.EditorWrapColumn.Peek() > 0:
			return "bounded"
		default:
			return "on"
		}
	}
	wrap.decode = func(raw json.RawMessage) (any, error) {
		var v string
		if json.Unmarshal(raw, &v) != nil || v != "on" && v != "off" && v != "bounded" {
			return nil, fmt.Errorf("editor.wordWrap 必须为 \"off\" / \"on\" / \"bounded\"")
		}
		return v != "off", nil
	}
	hints := fileOption("editor.inlayHints.enabled", s.EditorInlayHints)
	hints.show = func() any {
		if s.EditorInlayHints.Peek() {
			return "on"
		}
		return "off"
	}
	hints.decode = func(raw json.RawMessage) (any, error) {
		switch string(raw) {
		case "\"on\"", "true":
			return true, nil
		case "\"off\"", "false":
			return false, nil
		}
		return nil, fmt.Errorf("editor.inlayHints.enabled 必须为 \"on\" / \"off\"")
	}
	return []jsonEntry{
		option("workbench.activityBar.location", s.IDEActivityBarLocation),
		option("workbench.sideBar.location", s.IDESideBarLocation),
		option("workbench.statusBar.visible", s.IDEStatusBarVisible),
		option("window.menuBarVisibility", s.IDEMenuBarVisibility),
		option("ide.auxDefaultVisible", s.IDEAuxDefaultVisible),
		option("ide.panelDefaultVisible", s.IDEPanelDefaultVisible),
		option("ide.closeUnsaved", s.IDECloseUnsaved),
		option("explorer.confirmDelete", s.IDEConfirmFileDelete),
		option("ide.previewImageSide", s.IDEPreviewImageSide),
		option("ide.markdownWidth", s.IDEMarkdownWidth),
		fileOption("editor.tabSize", s.EditorTabSize),
		fileOption("editor.insertSpaces", s.EditorInsertSpaces),
		option("editor.minimap.enabled", s.EditorMinimap),
		option("editor.stickyScroll.enabled", s.EditorStickyScroll),
		option("git.blame.editorDecoration.enabled", s.EditorBlame),
		option("scm.diffDecorations.enabled", s.EditorChangeMarks),
		fileOption("editor.fontSize", s.CodeFontSize),
		fileOption("editor.fontFamily", s.CodeFontFamily),
		fileOption("editor.lineHeight", s.EditorLineHeight),
		wrap,
		fileOption("editor.wordWrapColumn", s.EditorWrapColumn),
		fileOption("editor.lineNumbers", s.EditorLineNumbers),
		fileOption("editor.renderWhitespace", s.EditorWhitespace),
		fileOption("editor.cursorStyle", s.EditorCursorShape),
		fileOption("editor.ruler", s.EditorRuler),
		fileOption("editor.scrollBeyondLastLine", s.EditorScrollPastEnd),
		fileOption("editor.guides.indentation", s.EditorIndentGuides),
		fileOption("editor.detectIndentation", s.EditorDetectIndent),
		fileOption("editor.bracketPairColorization.enabled", s.EditorBracketColors),
		fileOption("editor.formatOnSave", s.FormatOnSave),
		fileOption("files.eol", s.EditorNewFileEOL),
		fileOption("files.trimTrailingWhitespace", s.TrimOnSave),
		fileOption("files.insertFinalNewline", s.FinalNewlineOnSave),
		option("editor.languageServices.enabled", s.EditorLanguageServices),
		fileOption("editor.snippets.enabled", s.EditorSnippets),
		fileOption("editor.parameterHints.enabled", s.EditorParameterHints),
		hints,
		option("vim.enabled", s.EditorVim),
		option("diffEditor.layout", s.DiffLayout),
		option("diffEditor.ignoreTrimWhitespace", s.DiffIgnoreWhitespace),
		option("diffEditor.wordDiff", s.DiffWordDiff),
		option("diffEditor.collapseFiles", s.DiffCollapsed),
		option("terminal.integrated.fontSize", s.TerminalFontSize),
		option("terminal.integrated.fontFamily", s.TerminalFontFamily),
		option("terminal.integrated.cursorStyle", s.TerminalCursorStyle),
		option("terminal.integrated.cursorBlinking", s.TerminalCursorBlink),
		option("terminal.integrated.scrollback", s.TerminalScrollback),
		option("terminal.integrated.followTitle", s.TerminalFollowTitle),
	}
}

// extra is a key settings.json does not know, with the value as written, and
// where in the text its member starts.
type extra struct {
	key string
	raw json.RawMessage
	at  int
}

// problem is what is wrong with the document, and where: the offset of the
// byte, from 0, in the text as written.
type problem struct {
	at  int
	msg string
}

func (p *problem) Error() string { return p.msg }

// errNotObject is a document that is no JSON object.
const errNotObject = "settings.json 根节点必须是一个 JSON 对象"

// decodeObject reads the members of a JSON object in the order written; the
// text may have comments and a comma after the last member.
func decodeObject(text string) ([]extra, *problem) {
	clean := []byte(text)
	if at, ok := MaskComments(clean); !ok {
		return nil, &problem{at, "块注释没有结束"}
	}
	MaskTrailingCommas(clean)
	dec := json.NewDecoder(bytes.NewReader(clean))
	fail := func(err error) *problem {
		if se, ok := err.(*json.SyntaxError); ok {
			// Offset is how many bytes were read, the one that is wrong the last.
			return &problem{max(int(se.Offset)-1, 0), err.Error()}
		}
		return &problem{int(dec.InputOffset()), err.Error()}
	}
	if t, err := dec.Token(); err != nil {
		return nil, fail(err)
	} else if d, ok := t.(json.Delim); !ok || d != '{' {
		return nil, &problem{int(dec.InputOffset()) - 1, errNotObject}
	}
	// What is read next starts after the white space the decoder has left.
	start := func() int {
		at := int(dec.InputOffset())
		for at < len(clean) && bytes.IndexByte([]byte(" \t\r\n,"), clean[at]) >= 0 {
			at++
		}
		return at
	}
	var out []extra
	for dec.More() {
		at := start()
		k, err := dec.Token()
		if err != nil {
			return nil, fail(err)
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, fail(err)
		}
		out = append(out, extra{k.(string), raw, at})
	}
	if _, err := dec.Token(); err != nil {
		return nil, fail(err)
	}
	// Anything after the object is a syntax error, as JSON.parse takes it.
	at := start()
	if _, err := dec.Token(); err == nil {
		return nil, &problem{at, "对象之后还有内容"}
	} else if err != io.EOF {
		return nil, fail(err)
	}
	return out, nil
}

// placeOf tells where the byte at offset is in the text: "第 3 行，第 5 列", both
// from 1, the column counted in characters.
func placeOf(text string, offset int) string {
	offset = min(offset, len(text))
	line := strings.Count(text[:offset], "\n") + 1
	start := strings.LastIndexByte(text[:offset], '\n') + 1
	return fmt.Sprintf("第 %d 行，第 %d 列", line, utf8.RuneCountInString(text[start:offset])+1)
}

// IDEJSONBound is IDEJSON, following the settings it shows: a binding reading
// it runs again as one changes.
func (s *Settings) IDEJSONBound() string {
	s.extras.Get()
	for _, e := range s.ide {
		e.target.pristine()
	}
	return s.IDEJSON()
}

// ideTextKey is where the document as it was last saved is kept, with the
// document the settings made of it then.
const ideTextKey = "trizano:ide-settings-text:v1"

// IDEJSON is the document: as it was last saved, comments and all, for as
// long as the settings are what saving it made them; else as the settings and
// the keys kept are now, two spaces to a level.
func (s *Settings) IDEJSON() string {
	canon := s.canonicalIDEJSON()
	if raw, ok := s.st.Local.Get(ideTextKey); ok {
		var saved struct{ Text, Canon string }
		json.Unmarshal([]byte(raw), &saved)
		if saved.Canon == canon {
			return saved.Text
		}
	}
	return canon
}

// canonicalIDEJSON is the document the settings and the keys kept make.
func (s *Settings) canonicalIDEJSON() string {
	var compact bytes.Buffer
	compact.WriteByte('{')
	put := func(k string, raw []byte) {
		if compact.Len() > 1 {
			compact.WriteByte(',')
		}
		compact.WriteString(quote(k) + ":")
		compact.Write(raw)
	}
	raw, _ := s.st.Local.Get(ideExtraKey)
	kept, _ := decodeObject(raw)
	present := make(map[string]bool, len(kept))
	for _, x := range kept {
		present[x.key] = true
	}
	for _, e := range s.ide {
		if present[e.key] {
			continue
		}
		raw, _ := json.Marshal(e.show())
		put(e.key, raw)
	}
	for _, key := range []string{SchemeKey, tokenKey, benchKey} {
		if !present[key] {
			put(key, []byte(colorDefaults[key]))
		}
	}
	for _, x := range kept {
		put(x.key, x.raw)
	}
	compact.WriteByte('}')
	var out bytes.Buffer
	json.Indent(&out, compact.Bytes(), "", "  ")
	return out.String() + "\n"
}

func (s *Settings) ideKey(key string) *jsonEntry {
	for i := range s.ide {
		if s.ide[i].key == key {
			return &s.ide[i]
		}
	}
	return nil
}

// IDEKeys lists property names at the start of a key. Only the text before
// the key needs to parse, so a half-written value later in the file is fine.
func (s *Settings) IDEKeys(before string) []string {
	data := []byte(before)
	if _, ok := MaskComments(data); !ok {
		return nil
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[len(data)-1] != '{' && data[len(data)-1] != ',' {
		return nil
	}
	MaskTrailingCommas(data)
	dec := json.NewDecoder(bytes.NewReader(data))
	var scope []string
	var name string
	for {
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			scope = append(scope, name)
		case json.Delim('}'), json.Delim(']'):
			scope = scope[:len(scope)-1]
		default:
			name, _ = token.(string)
		}
	}
	if len(scope) == 0 {
		return nil
	}
	for _, key := range scope {
		switch key {
		case tokenKey:
			if slices.Contains(TokenKeys, scope[len(scope)-1]) {
				return []string{"foreground", "fontStyle"}
			}
			return TokenKeys
		case benchKey:
			return WorkbenchKeys
		}
	}
	file := len(scope) == 2 && strings.HasPrefix(scope[1], "[")
	if len(scope) != 1 && !file {
		return nil
	}
	keys := make([]string, 0, len(s.ide)+3)
	for _, e := range s.ide {
		if !file || e.perLanguage {
			keys = append(keys, e.key)
		}
	}
	if !file {
		keys = append(keys, SchemeKey)
	}
	return append(keys, tokenKey, benchKey)
}

// ApplyIDEJSON checks the document and applies it: a known key left out is
// its default, an unknown one is kept. A document that is not valid changes
// nothing; the error names what is wrong and where, in the words the web
// shows. The document is kept as it is written, to show again as it was.
func (s *Settings) ApplyIDEJSON(text string) error {
	members, bad := decodeObject(text)
	if bad != nil {
		if bad.msg == errNotObject {
			return fmt.Errorf("%s（%s）", errNotObject, placeOf(text, bad.at))
		}
		return fmt.Errorf("JSON 语法错误（%s）：%s", placeOf(text, bad.at), bad.msg)
	}
	values := make(map[entry]any)
	var kept []extra
	for _, m := range members {
		e := s.ideKey(m.key)
		if e == nil {
			if string(m.raw) != colorDefaults[m.key] {
				kept = append(kept, m)
			}
			continue
		}
		v, err := e.decode(m.raw)
		if err != nil {
			return fmt.Errorf("%v（%s）", err, placeOf(text, m.at))
		}
		values[e.target] = v
	}
	var b strings.Builder
	if len(kept) > 0 {
		b.WriteByte('{')
		for i, x := range kept {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(quote(x.key) + ":" + string(x.raw))
		}
		b.WriteByte('}')
	}
	extras, key, err := s.parseExtras(readExtras(b.String()))
	if err != nil {
		for _, x := range kept {
			if x.key == key {
				return fmt.Errorf("%v（%s）", err, placeOf(text, x.at))
			}
		}
		return err
	}
	for _, e := range s.ide {
		e.apply(values[e.target])
	}
	s.save()
	s.saveExtras(b.String(), extras)
	canon := s.canonicalIDEJSON()
	if text == canon {
		s.st.Local.Remove(ideTextKey)
		return nil
	}
	saved, _ := json.Marshal(struct{ Text, Canon string }{text, canon})
	s.st.Local.Set(ideTextKey, string(saved))
	return nil
}
