package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The IDE's settings.json (web/src/lib/ideSettings.ts): the device settings
// the IDE window shows as one JSON document under VS Code's names, which
// saving it applies. Keys it does not know are kept as they were written.

// IDEJSONPath is the path the document is opened under in the IDE's editor.
const IDEJSONPath = "trizano-settings://settings.json"

// ideExtraKey is where the keys settings.json does not know are kept.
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
	{key: "editor.tabSize",
		show: func(s *Settings) any { return s.EditorTabSize.Peek() },
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v TabSize
			if json.Unmarshal(raw, &v) == nil {
				for _, c := range s.EditorTabSize.Choices {
					if c == v {
						return func() { s.EditorTabSize.Set(v) }, nil
					}
				}
			}
			return nil, fmt.Errorf("editor.tabSize 必须为 2 / 4 / 8")
		},
		reset: func(s *Settings) { s.EditorTabSize.Set(s.EditorTabSize.Default()) }},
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
			if s.CodeWrap.Peek() {
				return "on"
			}
			return "off"
		},
		parse: func(s *Settings, raw json.RawMessage) (func(), error) {
			var v string
			if json.Unmarshal(raw, &v) != nil || v != "on" && v != "off" {
				return nil, fmt.Errorf(`editor.wordWrap 必须为 "off" / "on"`)
			}
			return func() { s.CodeWrap.Set(v == "on") }, nil
		},
		reset: func(s *Settings) { s.CodeWrap.Set(s.CodeWrap.Default()) }},
}

// extra is a key settings.json does not know, with the value as written.
type extra struct {
	key string
	raw json.RawMessage
}

// errNotObject is a document that is no JSON object.
var errNotObject = errors.New("settings.json 根节点必须是一个 JSON 对象")

// decodeObject reads the members of a JSON object in the order written.
func decodeObject(text string) ([]extra, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	if t, err := dec.Token(); err != nil {
		return nil, err
	} else if d, ok := t.(json.Delim); !ok || d != '{' {
		return nil, errNotObject
	}
	var out []extra
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		out = append(out, extra{k.(string), raw})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	// Anything after the object is a syntax error, as JSON.parse takes it.
	if _, err := dec.Token(); err == nil {
		return nil, errors.New("对象之后还有内容")
	}
	return out, nil
}

// IDEJSONBound is IDEJSON, following the settings it shows: a binding reading
// it runs again as one changes.
func (s *Settings) IDEJSONBound() string {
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
}

// IDEJSON is the document as the settings and the keys kept are now, two
// spaces to a level.
func (s *Settings) IDEJSON() string {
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
// nothing; the error names what is wrong, in the words the web shows.
func (s *Settings) ApplyIDEJSON(text string) error {
	members, err := decodeObject(text)
	if err != nil {
		if err == errNotObject {
			return err
		}
		return fmt.Errorf("JSON 语法错误：%v", err)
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
			return err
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
	for _, fn := range apply {
		fn()
	}
	if len(kept) == 0 {
		s.st.Local.Remove(ideExtraKey)
		return nil
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, x := range kept {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(quote(x.key) + ":" + string(x.raw))
	}
	b.WriteByte('}')
	s.st.Local.Set(ideExtraKey, b.String())
	return nil
}
