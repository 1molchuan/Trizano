package settings

import (
	"encoding/json"
	"fmt"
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
var WorkbenchKeys = []string{"editor.background", "editor.foreground", "editor.lineHighlightBackground", "editor.selectionBackground", "editorLineNumber.foreground"}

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

func (s *Settings) CodeColors() *CodeColors { return s.colors.Get() }

func codeColors(values object) (*CodeColors, error) {
	c := &CodeColors{Scheme: "default", Rules: map[string]ColorRule{}}
	if v, ok := values[SchemeKey]; ok {
		name, _ := v.(string)
		if !slices.Contains(ColorSchemes, name) {
			return nil, fmt.Errorf("%s 必须为 default / soft / plain", SchemeKey)
		}
		c.Scheme = name
	}
	var unused []string
	for key, v := range values {
		var keys []string
		switch key {
		case SchemeKey:
			continue
		case tokenKey:
			keys = TokenKeys
		case benchKey:
			keys = WorkbenchKeys
		default:
			unused = append(unused, key)
			continue
		}
		if err := c.applyGroup(key, v, keys, &unused); err != nil {
			return nil, err
		}
	}
	if len(unused) > 0 {
		slices.Sort(unused)
		c.Notice = "已保留但未生效：" + strings.Join(unused, "、")
	}
	return c, nil
}

// Apply the global group before any scoped rules, regardless of member order.
func (c *CodeColors) applyGroup(key string, value any, keys []string, unused *[]string) error {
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

func (s *Settings) loadColors() *CodeColors {
	raw, _ := s.st.Local.Get(ideExtraKey)
	c, err := codeColors(readExtras(raw))
	if err != nil {
		return &CodeColors{Scheme: "default", Notice: "配色未生效：" + err.Error()}
	}
	return c
}

func (s *Settings) saveExtras(raw string, c *CodeColors) {
	if raw == "" || raw == "{}" {
		s.st.Local.Remove(ideExtraKey)
	} else {
		s.st.Local.Set(ideExtraKey, raw)
	}
	s.colors.Set(c)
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
		scope := "[" + s.colors.Peek().Scheme + "]"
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
	c, err := codeColors(values)
	if err != nil {
		s.colors.Set(&CodeColors{Scheme: "default", Notice: "配色未生效：" + err.Error()})
		return
	}
	data, _ := json.Marshal(values)
	s.saveExtras(string(data), c)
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
