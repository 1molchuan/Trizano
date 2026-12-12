package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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

// ideExtraKey holds the color objects and settings the IDE does not know.
const ideExtraKey = "trizano:ide-settings-extra:v1"

// jsonEntry is a setting as settings.json names it: its key, how it reads
// from the document, and how it is set from one, which the document
// checked first.
type jsonEntry struct {
	key   string
	show  func(*Settings) any
	parse func(*Settings, json.RawMessage) (apply func(), err error)
	reset func(*Settings)
}

func enumEntry[T ~string](key string, pick func(*Settings) *Setting[T]) jsonEntry {
	return jsonEntry{key: key,
		show: func(s *Settings) any { return pick(s).Peek() },
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v T
			set := pick(s)
			if json.Unmarshal(raw, &v) == nil {
				for _, c := range set.Choices {
					if c == v {
						return func() { set.Set(v) }, nil
					}
				}
			}
			names := make([]string, len(set.Choices))
			for i, c := range set.Choices {
				names[i] = fmt.Sprintf("%q", string(c))
			}
			return nil, fmt.Errorf("%s 必须为 %s", key, strings.Join(names, " / "))
		},
		reset: func(s *Settings) { pick(s).Set(pick(s).Default()) },
	}
}

func boolEntry(key string, pick func(*Settings) *Setting[bool]) jsonEntry {
	return jsonEntry{key: key,
		show: func(s *Settings) any { return pick(s).Peek() },
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v bool
			if json.Unmarshal(raw, &v) != nil {
				return nil, fmt.Errorf("%s 必须为布尔值", key)
			}
			return func() { pick(s).Set(v) }, nil
		},
		reset: func(s *Settings) { pick(s).Set(pick(s).Default()) },
	}
}

// intEntry is a whole number of the setting's range.
func intEntry(key string, pick func(*Settings) *Setting[int]) jsonEntry {
	return jsonEntry{key: key,
		show: func(s *Settings) any { return pick(s).Peek() },
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v int
			set := pick(s)
			// A JSON number written 4.0 is no integer to the web.
			if json.Unmarshal(raw, &v) != nil || v < set.Min || v > set.Max {
				return nil, fmt.Errorf("%s 必须为 %d 到 %d 之间的整数", key, set.Min, set.Max)
			}
			return func() { set.Set(v) }, nil
		},
		reset: func(s *Settings) { pick(s).Set(pick(s).Default()) },
	}
}

// ideEntries are the keys in the order the document lists them.
var ideEntries = []jsonEntry{
	enumEntry("workbench.activityBar.location", func(s *Settings) *Setting[ActivityBarLocation] { return s.IDEActivityBarLocation }),
	enumEntry("workbench.sideBar.location", func(s *Settings) *Setting[SideBarLocation] { return s.IDESideBarLocation }),
	boolEntry("workbench.statusBar.visible", func(s *Settings) *Setting[bool] { return s.IDEStatusBarVisible }),
	enumEntry("window.menuBarVisibility", func(s *Settings) *Setting[MenuBarVisibility] { return s.IDEMenuBarVisibility }),
	boolEntry("ide.auxDefaultVisible", func(s *Settings) *Setting[bool] { return s.IDEAuxDefaultVisible }),
	boolEntry("ide.panelDefaultVisible", func(s *Settings) *Setting[bool] { return s.IDEPanelDefaultVisible }),
	enumEntry("ide.closeUnsaved", func(s *Settings) *Setting[CloseUnsaved] { return s.IDECloseUnsaved }),
	boolEntry("explorer.confirmDelete", func(s *Settings) *Setting[bool] { return s.IDEConfirmFileDelete }),
	intEntry("editor.tabSize", func(s *Settings) *Setting[int] { return s.EditorTabSize }),
	boolEntry("editor.insertSpaces", func(s *Settings) *Setting[bool] { return s.EditorInsertSpaces }),
	boolEntry("editor.minimap.enabled", func(s *Settings) *Setting[bool] { return s.EditorMinimap }),
	boolEntry("editor.stickyScroll.enabled", func(s *Settings) *Setting[bool] { return s.EditorStickyScroll }),
	boolEntry("git.blame.editorDecoration.enabled", func(s *Settings) *Setting[bool] { return s.EditorBlame }),
	boolEntry("scm.diffDecorations.enabled", func(s *Settings) *Setting[bool] { return s.EditorChangeMarks }),
	{key: "editor.fontSize",
		show: func(s *Settings) any { return s.CodeFontSize.Peek() },
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v int
			// A JSON number written 13.0 is no integer to the web.
			if json.Unmarshal(raw, &v) != nil || v < s.CodeFontSize.Min || v > s.CodeFontSize.Max {
				return nil, fmt.Errorf("editor.fontSize 必须为 %d 到 %d 之间的整数", s.CodeFontSize.Min, s.CodeFontSize.Max)
			}
			return func() { s.CodeFontSize.Set(v) }, nil
		},
		reset: func(s *Settings) { s.CodeFontSize.Set(s.CodeFontSize.Default()) }},
	{key: "editor.fontFamily",
		show: func(s *Settings) any { return s.CodeFontFamily.Peek() },
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v string
			if json.Unmarshal(raw, &v) != nil {
				return nil, fmt.Errorf("editor.fontFamily 必须为字符串")
			}
			return func() { s.CodeFontFamily.Set(v) }, nil
		},
		reset: func(s *Settings) { s.CodeFontFamily.Set(s.CodeFontFamily.Default()) }},
	{key: "editor.wordWrap",
		show: func(s *Settings) any {
			switch {
			case !s.CodeWrap.Peek():
				return "off"
			case s.EditorWrapColumn.Peek() > 0:
				return "bounded"
			}
			return "on"
		},
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v string
			if json.Unmarshal(raw, &v) != nil || v != "on" && v != "off" && v != "bounded" {
				return nil, fmt.Errorf(`editor.wordWrap 必须为 "off" / "on" / "bounded"`)
			}
			return func() { s.CodeWrap.Set(v != "off") }, nil
		},
		reset: func(s *Settings) { s.CodeWrap.Set(s.CodeWrap.Default()) }},
	intEntry("editor.wordWrapColumn", func(s *Settings) *Setting[int] { return s.EditorWrapColumn }),
	enumEntry("editor.lineNumbers", func(s *Settings) *Setting[LineNumbers] { return s.EditorLineNumbers }),
	enumEntry("editor.renderWhitespace", func(s *Settings) *Setting[Whitespace] { return s.EditorWhitespace }),
	enumEntry("editor.cursorStyle", func(s *Settings) *Setting[CaretShape] { return s.EditorCursorShape }),
	intEntry("editor.ruler", func(s *Settings) *Setting[int] { return s.EditorRuler }),
	boolEntry("editor.scrollBeyondLastLine", func(s *Settings) *Setting[bool] { return s.EditorScrollPastEnd }),
	boolEntry("editor.guides.indentation", func(s *Settings) *Setting[bool] { return s.EditorIndentGuides }),
	boolEntry("editor.detectIndentation", func(s *Settings) *Setting[bool] { return s.EditorDetectIndent }),
	enumEntry("files.eol", func(s *Settings) *Setting[LineEnding] { return s.EditorNewFileEOL }),
	boolEntry("files.trimTrailingWhitespace", func(s *Settings) *Setting[bool] { return s.TrimOnSave }),
	boolEntry("files.insertFinalNewline", func(s *Settings) *Setting[bool] { return s.FinalNewlineOnSave }),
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
	s.CodeColors()
	for _, e := range s.entries {
		if isIDEKey(e.storeKey()) || ideStoreKeys[e.storeKey()] {
			e.pristine()
		}
	}
	return s.IDEJSON()
}

// ideStoreKeys are the stored keys of the settings the document shows.
var ideStoreKeys = map[string]bool{
	"ideActivityBarLocation": true, "ideSideBarLocation": true, "ideStatusBarVisible": true, "ideMenuBarVisibility": true, "ideAuxDefaultVisible": true,
	"idePanelDefaultVisible": true, "editorTabSize": true, "editorInsertSpaces": true, "editorMinimap": true, "editorStickyScroll": true,
	"codeFontSize": true, "codeFontFamily": true, "codeWrap": true,
	"editorWrapColumn": true, "editorLineNumbers": true, "editorWhitespace": true, "editorCursorShape": true, "editorRuler": true,
	"editorScrollPastEnd": true, "editorIndentGuides": true, "editorDetectIndent": true, "editorNewFileEOL": true,
	"trimOnSave": true, "finalNewlineOnSave": true,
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
	for _, e := range ideEntries {
		raw, _ := json.Marshal(e.show(s))
		put(e.key, raw)
	}
	raw, _ := s.st.Local.Get(ideExtraKey)
	kept, _ := decodeObject(raw)
	for _, x := range kept {
		if !isIDEKey(x.key) {
			put(x.key, x.raw)
		}
	}
	compact.WriteByte('}')
	var out bytes.Buffer
	json.Indent(&out, compact.Bytes(), "", "  ")
	return out.String() + "\n"
}

func isIDEKey(key string) bool {
	for _, e := range ideEntries {
		if e.key == key {
			return true
		}
	}
	return false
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
	var apply []func()
	seen := map[string]bool{}
	var kept []extra
	for _, m := range members {
		var entry *jsonEntry
		for i := range ideEntries {
			if ideEntries[i].key == m.key {
				entry = &ideEntries[i]
			}
		}
		if entry == nil {
			kept = append(kept, m)
			continue
		}
		fn, err := entry.parse(s, m.raw)
		if err != nil {
			return fmt.Errorf("%v（%s）", err, placeOf(text, m.at))
		}
		seen[m.key] = true
		apply = append(apply, fn)
	}
	for _, e := range ideEntries {
		if !seen[e.key] {
			e := e
			apply = append(apply, func() { e.reset(s) })
		}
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
	colors, err := codeColors(readExtras(b.String()))
	if err != nil {
		for _, x := range kept {
			if (x.key == SchemeKey || x.key == tokenKey || x.key == benchKey) && strings.HasPrefix(err.Error(), x.key) {
				return fmt.Errorf("%v（%s）", err, placeOf(text, x.at))
			}
		}
		return err
	}
	for _, fn := range apply {
		fn()
	}
	s.saveExtras(b.String(), colors)
	canon := s.canonicalIDEJSON()
	if text == canon {
		s.st.Local.Remove(ideTextKey)
		return nil
	}
	saved, _ := json.Marshal(struct{ Text, Canon string }{text, canon})
	s.st.Local.Set(ideTextKey, string(saved))
	return nil
}
