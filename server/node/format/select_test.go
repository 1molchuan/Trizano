package format

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func always(string) bool { return true }
func never(string) bool  { return false }

func TestResolvePrefersFileNameThenExtensionThenLanguage(t *testing.T) {
	table := map[string]*nodev1.FormatterSettings{
		"a": {Command: []string{"a"}}, "b": {Command: []string{"b"}}, "c": {Command: []string{"c"}},
	}
	for _, tc := range []struct {
		defaults  map[string]string
		want, key string
	}{
		{map[string]string{"build.mk": "a", ".mk": "b", "make": "c"}, "a", "build.mk"},
		{map[string]string{".mk": "b", "make": "c"}, "b", ".mk"},
		{map[string]string{"make": "c"}, "c", "make"},
	} {
		r := Resolve(table, tc.defaults, "sub/build.mk", "make", always)
		if r.Chosen != tc.want || r.Key != tc.key || r.Err != nil {
			t.Errorf("defaults %v: chose %q by %q (%v), want %q by %q", tc.defaults, r.Chosen, r.Key, r.Err, tc.want, tc.key)
		}
	}
}

func TestResolveOffAndAmbiguity(t *testing.T) {
	table := Table(nil)
	if r := Resolve(table, map[string]string{".go": "off"}, "x.go", "go", always); connect.CodeOf(r.Err) != connect.CodeNotFound || r.Chosen != "" {
		t.Errorf("off: %+v", r)
	}
	if r := Resolve(table, nil, "x.txt", "", always); connect.CodeOf(r.Err) != connect.CodeNotFound {
		t.Errorf("no formatter: %+v", r)
	}
	// ruff and black both list Python: ambiguous, unless only one is installed.
	r := Resolve(table, nil, "x.py", "python", always)
	if connect.CodeOf(r.Err) != connect.CodeFailedPrecondition || len(r.Candidates) != 2 || r.Chosen != "" {
		t.Errorf("ambiguous: %+v", r)
	}
	if r := Resolve(table, nil, "x.py", "python", func(n string) bool { return n == "black" }); r.Chosen != "black" || r.Err != nil {
		t.Errorf("only black installed: %+v", r)
	}
	if r := Resolve(table, nil, "x.py", "python", never); r.Chosen != "" {
		t.Errorf("none installed: %+v", r)
	}
	// A default picks one of the two, and may name one that does not list the file.
	if r := Resolve(table, map[string]string{".py": "ruff"}, "x.py", "python", never); r.Chosen != "ruff" {
		t.Errorf("default: %+v", r)
	}
	if r := Resolve(table, map[string]string{".txt": "prettier"}, "x.txt", "", never); r.Chosen != "prettier" {
		t.Errorf("default not listing the file: %+v", r)
	}
	// A preset the settings disable is no candidate, and not a valid default.
	off := Table(map[string]*nodev1.FormatterSettings{"black": {Disabled: true}})
	if r := Resolve(off, nil, "x.py", "python", never); r.Chosen != "ruff" {
		t.Errorf("black disabled: %+v", r)
	}
	if r := Resolve(off, map[string]string{".py": "black"}, "x.py", "python", always); connect.CodeOf(r.Err) != connect.CodeFailedPrecondition {
		t.Errorf("default disabled: %+v", r)
	}
}

func TestResolveLSPIsExplainedNotUsed(t *testing.T) {
	r := Resolve(Table(nil), map[string]string{".go": "lsp"}, "x.go", "go", always)
	if connect.CodeOf(r.Err) != connect.CodeFailedPrecondition || r.Chosen != "" {
		t.Fatalf("%+v", r)
	}
	if got := r.Err.Error(); !strings.Contains(got, "语言服务器") {
		t.Errorf("message %q does not say it is the language server", got)
	}
}

func TestSettingsOverrideThePresets(t *testing.T) {
	table := Table(map[string]*nodev1.FormatterSettings{
		"prettier": {Command: []string{"mine", "${file}"}, FileTypes: []string{".md"}},
		"extra":    {Command: []string{"extra"}, FileTypes: []string{".abc"}},
	})
	// Replaced as a whole: the preset's languages are gone.
	if got := table["prettier"]; got.Command[0] != "mine" || len(got.Languages) != 0 {
		t.Errorf("prettier: %v", got)
	}
	if r := Resolve(table, nil, "x.ts", "typescript", always); r.Err == nil {
		t.Errorf("a .ts file still finds prettier: %+v", r)
	}
	if r := Resolve(table, nil, "x.abc", "", always); r.Chosen != "extra" {
		t.Errorf("added formatter: %+v", r)
	}
	if table["gofmt"] == nil || table["rustfmt"] == nil || len(table) != 11 {
		t.Errorf("table has %d formatters", len(table))
	}
}

func TestValidateSettings(t *testing.T) {
	for name, ns := range map[string]*nodev1.NodeSettings{
		"no command":    {Formatters: map[string]*nodev1.FormatterSettings{"x": {}}},
		"bad input":     {Formatters: map[string]*nodev1.FormatterSettings{"x": {Command: []string{"x"}, Input: "pipe"}}},
		"bad env":       {Formatters: map[string]*nodev1.FormatterSettings{"x": {Command: []string{"x"}, Env: []string{"A"}}}},
		"reserved name": {Formatters: map[string]*nodev1.FormatterSettings{"off": {Command: []string{"x"}}}},
		"empty default": {FormatDefault: map[string]string{".go": ""}},
	} {
		if connect.CodeOf(ValidateSettings(ns)) != connect.CodeInvalidArgument {
			t.Errorf("%s: accepted", name)
		}
	}
	ok := &nodev1.NodeSettings{Formatters: map[string]*nodev1.FormatterSettings{"black": {Disabled: true}, "x": {Command: []string{"x"}, Input: "file"}}, FormatDefault: map[string]string{".go": "off"}}
	if err := ValidateSettings(ok); err != nil {
		t.Error(err)
	}
}
