package settings

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
)

const (
	SchemeKey = "trizano.editor.colorScheme"
	tokenKey  = "editor.tokenColorCustomizations"
	benchKey  = "workbench.colorCustomizations"
)

var ColorSchemes = []string{"default", "soft", "plain"}

var TokenKeys = []string{"comments", "strings", "keywords", "numbers", "types", "functions", "variables", "properties"}
var WorkbenchKeys = []string{
	"editor.background", "editor.foreground", "editor.lineHighlightBackground", "editor.selectionBackground", "editorLineNumber.foreground",
	"editorCursor.foreground", "editorLineNumber.activeForeground", "editor.inactiveSelectionBackground", "editor.findMatchBackground",
	"editorIndentGuide.background1", "editorIndentGuide.activeBackground1", "editorError.foreground", "editorWarning.foreground", "editorInfo.foreground",
}

type ColorRule struct {
	Foreground   string
	Color        style.Color
	Bold, Italic bool
}

// CodeColors is the active scheme with its global and scoped rules merged.
// The original objects live alongside other extra settings so documents
// saved before these keys were supported work without a migration.
type CodeColors struct {
	Scheme string
	Rules  map[string]ColorRule
	Notice string
}

type object = map[string]any

func readExtras(raw string) object {
	values := object{}
	if raw != "" {
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		dec.Decode(&values)
	}
	return values
}

// The JSON-only settings are persisted with the unrecognized keys. Keep
// language rules separate from the global Settings used by the settings UI.
type ideExtras struct {
	colors    CodeColors
	languages map[string]*fileRules
}

type fileRules struct {
	values map[entry]any
	colors CodeColors
}

func (s *Setting[T]) For(language string) T {
	if rules := s.owner.extras.Get().languages[language]; rules != nil {
		if v, ok := rules.values[s]; ok {
			return v.(T)
		}
	}
	return s.Get()
}

func (s *Settings) CodeColors() *CodeColors { return &s.extras.Get().colors }

func (s *Settings) FileColors(language string) *CodeColors {
	extras := s.extras.Get()
	if rules := extras.languages[language]; rules != nil {
		return &rules.colors
	}
	return &extras.colors
}

func (s *Settings) parseExtras(values object) (*ideExtras, string, error) {
	out := &ideExtras{colors: CodeColors{Scheme: "default", Rules: map[string]ColorRule{}}, languages: map[string]*fileRules{}}
	c := &out.colors
	if v, ok := values[SchemeKey]; ok {
		name, _ := v.(string)
		if !slices.Contains(ColorSchemes, name) {
			return nil, SchemeKey, fmt.Errorf("%s 必须为 default / soft / plain", SchemeKey)
		}
		c.Scheme = name
	}
	var unused []string
	for _, key := range []string{tokenKey, benchKey} {
		if v, ok := values[key]; ok {
			if err := c.applyGroup(key, v, &unused); err != nil {
				return nil, key, err
			}
		}
	}
	for key, v := range values {
		if key == tokenKey || key == benchKey || key == SchemeKey {
			continue
		}
		if len(key) < 3 || key[0] != '[' || key[len(key)-1] != ']' {
			unused = append(unused, key)
			continue
		}
		group, ok := v.(object)
		if !ok {
			return nil, key, fmt.Errorf("%s 必须为对象", key)
		}
		rules := &fileRules{values: map[entry]any{}, colors: CodeColors{Scheme: c.Scheme, Rules: maps.Clone(c.Rules)}}
		for name, value := range group {
			if name == tokenKey || name == benchKey {
				if err := rules.colors.applyGroup(name, value, &unused); err != nil {
					return nil, key, fmt.Errorf("%s %w", key, err)
				}
				continue
			}
			e := s.ideKey(name)
			if e == nil || !e.perLanguage {
				unused = append(unused, key+"."+name)
				continue
			}
			raw, _ := json.Marshal(value)
			decoded, err := e.decode(raw)
			if err != nil {
				return nil, key, fmt.Errorf("%s %w", key, err)
			}
			rules.values[e.target] = decoded
		}
		out.languages[key[1:len(key)-1]] = rules
	}
	if len(unused) > 0 {
		slices.Sort(unused)
		c.Notice = "已保留但未生效：" + strings.Join(unused, "、")
	}
	return out, "", nil
}

// Apply the global group before any scoped rules, regardless of member order.
func (c *CodeColors) applyGroup(key string, value any, unused *[]string) error {
	keys := TokenKeys
	if key == benchKey {
		keys = WorkbenchKeys
	}
	group, ok := value.(object)
	if !ok {
		return fmt.Errorf("%s 必须为对象", key)
	}
	scopes := []string{""}
	for _, name := range ColorSchemes {
		scopes = append(scopes, "["+name+"]")
	}
	for _, scope := range scopes {
		rules := group
		if scope != "" {
			val, exists := group[scope]
			if !exists {
				continue
			}
			rules, ok = val.(object)
			if !ok {
				return fmt.Errorf("%s%s 必须为对象", key, scope)
			}
		}
		for k, v := range rules {
			if scope == "" && slices.Contains(scopes[1:], k) {
				continue
			}
			path := key + scope + "." + k
			if !slices.Contains(keys, k) {
				*unused = append(*unused, path)
				continue
			}
			rule := c.Rules[k]
			if err := rule.parse(path, v, key == tokenKey, unused); err != nil {
				return err
			}
			if scope == "" || scope == "["+c.Scheme+"]" {
				c.Rules[k] = rule
			}
		}
	}
	return nil
}

func (r *ColorRule) parse(path string, value any, token bool, unused *[]string) error {
	if fields, ok := value.(object); ok && token {
		for field := range fields {
			if field != "foreground" && field != "fontStyle" {
				*unused = append(*unused, path+"."+field)
			}
		}
		if font, exists := fields["fontStyle"]; exists {
			text, ok := font.(string)
			if !ok {
				return fmt.Errorf("%s.fontStyle 必须为字符串", path)
			}
			words := strings.Fields(text)
			r.Bold = slices.Contains(words, "bold")
			r.Italic = slices.Contains(words, "italic")
			for _, word := range words {
				if word != "bold" && word != "italic" {
					*unused = append(*unused, path+".fontStyle "+word)
				}
			}
		}
		var exists bool
		value, exists = fields["foreground"]
		if !exists {
			return nil
		}
	}
	hex, _ := value.(string)
	color, err := style.ParseHex(hex)
	if err != nil {
		return fmt.Errorf("%s 需要十六进制颜色，如 #569cd6", path)
	}
	r.Foreground, r.Color = hex, color
	return nil
}

func (s *Settings) loadExtras() *ideExtras {
	raw, _ := s.st.Local.Get(ideExtraKey)
	values := readExtras(raw)
	// Earlier versions kept some of today's device settings as unknown keys.
	// Move valid values to their typed settings and leave the rest editable.
	before := len(values)
	for key, value := range values {
		if e := s.ideKey(key); e != nil {
			data, _ := json.Marshal(value)
			if decoded, err := e.decode(data); err == nil {
				e.apply(decoded)
				delete(values, key)
			}
		}
	}
	if len(values) != before {
		s.save()
		data, _ := json.Marshal(values)
		s.storeExtras(string(data))
	}
	extras, _, err := s.parseExtras(values)
	if err != nil {
		return &ideExtras{colors: CodeColors{Scheme: "default", Notice: "设置未生效：" + err.Error()}}
	}
	return extras
}

func (s *Settings) storeExtras(raw string) {
	if raw == "" || raw == "{}" {
		s.st.Local.Remove(ideExtraKey)
	} else {
		s.st.Local.Set(ideExtraKey, raw)
	}
}

func (s *Settings) saveExtras(raw string, extras *ideExtras) {
	s.storeExtras(raw)
	s.extras.Set(extras)
}

// SetColor edits only the effective foreground, keeping font styles and
// unsupported fields. An empty value removes the override.
func (s *Settings) SetColor(key, value string) {
	raw, _ := s.st.Local.Get(ideExtraKey)
	values := readExtras(raw)
	switch {
	case key == SchemeKey && value == "default":
		delete(values, key)
	case key == SchemeKey:
		values[key] = value
	default:
		section := tokenKey
		if slices.Contains(WorkbenchKeys, key) {
			section = benchKey
		}
		group, _ := values[section].(object)
		if group == nil {
			group = object{}
			values[section] = group
		}
		scope := "[" + s.extras.Peek().colors.Scheme + "]"
		local, _ := group[scope].(object)
		target := group
		if v, ok := local[key]; ok {
			fields, objectValue := v.(object)
			if value != "" || !objectValue || fields["foreground"] != nil {
				target = local
			}
		}
		setForeground(target, key, value)
		if len(local) == 0 {
			delete(group, scope)
		}
		if len(group) == 0 {
			delete(values, section)
		}
	}
	extras, _, err := s.parseExtras(values)
	if err != nil {
		s.extras.Set(&ideExtras{colors: CodeColors{Scheme: "default", Notice: "设置未生效：" + err.Error()}})
		return
	}
	data, _ := json.Marshal(values)
	s.saveExtras(string(data), extras)
}

func setForeground(group object, key, value string) {
	target, field := group, key
	if fields, ok := group[key].(object); ok {
		target, field = fields, "foreground"
	}
	if value != "" {
		target[field] = value
		return
	}
	delete(target, field)
	if len(target) == 0 {
		delete(group, key)
	}
}
