package nav

import "testing"

func TestParseAndStringRoundTrip(t *testing.T) {
	for _, c := range []struct {
		s    string
		want Route
	}{
		{"/", Route{}},
		{"/?kind=discussion&mode=debate&node=vps&workspace=workspaces%2Fsite&worktree=feat",
			Route{Node: "vps", Workspace: "workspaces/site", Worktree: "feat", Kind: "discussion", Mode: "debate"}},
		{"/?settings=general", Route{Settings: "general"}},
		{"/s/mac-mini/s1", Route{Page: Session, Node: "mac-mini", Session: "s1"}},
		{"/s/mac-mini/s1?settings=keybindings", Route{Page: Session, Node: "mac-mini", Session: "s1", Settings: "keybindings"}},
		{"/s/mac-mini/s1?row=theme&settings=appearance", Route{Page: Session, Node: "mac-mini", Session: "s1", Settings: "appearance", Row: "theme"}},
		{"/t/mac-mini/t1", Route{Page: Terminal, Node: "mac-mini", Terminal: "t1"}},
		{"/ide", Route{Page: IDE}},
		{"/ide/mac-mini/trizano?file=native%2Fapp%2Fapp.go&line=12&mode=review&session=s1",
			Route{Page: IDE, Node: "mac-mini", Workspace: "trizano", Session: "s1", File: "native/app/app.go", Line: 12, Mode: "review"}},
		{"/usage", Route{Page: Usage}},
		{"/machines", Route{Page: Machines}},
		{"/nope", Route{Page: NotFound, Path: "/nope"}},
		{"/s/mac-mini", Route{Page: NotFound, Path: "/s/mac-mini"}},
	} {
		got := Parse(c.s)
		if got != c.want {
			t.Errorf("Parse(%q) = %+v, want %+v", c.s, got, c.want)
		}
		if s := got.String(); s != c.s {
			t.Errorf("Parse(%q).String() = %q", c.s, s)
		}
	}
	// The web's redirects, and what its search validation drops.
	for s, want := range map[string]string{
		"/settings":                    "/?settings=general",
		"/settings/appearance":         "/?settings=appearance",
		"/?kind=chat&node=vps":         "/?node=vps",
		"/ide/mac-mini/trizano?line=0": "/ide/mac-mini/trizano",
	} {
		if got := Parse(s).String(); got != want {
			t.Errorf("Parse(%q).String() = %q, want %q", s, got, want)
		}
	}
}
