package discussion

import (
	"slices"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The cases of web/src/lib/discussion.test.ts for the logic of the setup,
// and those of the helpers beside them.

func agentsOf(ids ...string) []*nodev1.Agent {
	var out []*nodev1.Agent
	for _, id := range ids {
		out = append(out, &nodev1.Agent{Id: id, Title: id, DefaultModel: id + "-model"})
	}
	return out
}

func roleIDs(d *Draft) []string {
	var out []string
	for _, p := range d.Participants {
		out = append(out, p.Role)
	}
	return out
}

func mode(id string, rounds int32, roles ...*nodev1.DiscussionRole) *nodev1.DiscussionMode {
	return &nodev1.DiscussionMode{Id: id, Roles: roles, Defaults: &nodev1.DiscussionBudget{MaxRounds: rounds}}
}

func role(id string, min, max int32, chair bool) *nodev1.DiscussionRole {
	return &nodev1.DiscussionRole{Id: id, Label: id, MinCount: min, MaxCount: max, IsChair: chair}
}

func TestDefaultsPerMode(t *testing.T) {
	agents := agentsOf("claude", "codex", "opencode")
	committee := DefaultFor(mode("committee", 3, role("member", 2, 6, false)), agents)
	if committee.Preset != "committee" || len(committee.Participants) != 3 || committee.ChairID != "p1" {
		t.Errorf("committee %+v", committee)
	}
	oxford := DefaultFor(mode("oxford", 3, role("pro", 1, 2, false), role("con", 1, 2, false), role("judge", 1, 1, true)), agents)
	if !slices.Equal(roleIDs(oxford), []string{"pro", "con", "judge"}) || oxford.ChairID != "p3" {
		t.Errorf("oxford %v chair %s", roleIDs(oxford), oxford.ChairID)
	}
	review := DefaultFor(mode("review", 4, role("author", 1, 1, true), role("reviewer", 1, 4, false)), agents)
	if !slices.Equal(roleIDs(review), []string{"author", "reviewer", "reviewer"}) || review.ChairID != "p1" {
		t.Errorf("review %v chair %s", roleIDs(review), review.ChairID)
	}
}

func TestDefaultRolesByCounts(t *testing.T) {
	agents := agentsOf("claude", "codex", "opencode")
	// Each minimum is filled in order first, then what is left goes to the first
	// role under its maximum, 0 meaning none.
	triage := DefaultFor(mode("triage", 6, role("lead", 1, 1, false), role("investigator", 0, 0, false), role("scribe", 1, 1, true)), agents)
	if triage.MaxRounds != 6 || !slices.Equal(roleIDs(triage), []string{"lead", "scribe", "investigator"}) || triage.ChairID != "p2" {
		t.Errorf("triage %v chair %s rounds %d", roleIDs(triage), triage.ChairID, triage.MaxRounds)
	}
	// With no chair's role the first participant chairs, and the room is
	// capped at the roles' maximums.
	duel := DefaultFor(mode("duel", 2, role("alpha", 1, 1, false), role("beta", 1, 1, false)), agents)
	if !slices.Equal(roleIDs(duel), []string{"alpha", "beta"}) || duel.ChairID != "p1" {
		t.Errorf("duel %v chair %s", roleIDs(duel), duel.ChairID)
	}
}

func TestWritableByModeOrLegacyRole(t *testing.T) {
	if Writable(mode("committee", 3, role("member", 2, 6, false))) {
		t.Error("committee writes")
	}
	if !Writable(&nodev1.DiscussionMode{Id: "impl", Writable: true}) {
		t.Error("a writable mode does not")
	}
	if !Writable(&nodev1.DiscussionMode{Id: "legacy", Roles: []*nodev1.DiscussionRole{{Id: "coder", CanEdit: true}}}) {
		t.Error("a role that edits does not make it")
	}
}

func TestUniqueNames(t *testing.T) {
	cases := []struct {
		existing []string
		want     string
	}{
		{nil, "Antigravity"},
		{[]string{"Antigravity"}, "Antigravity #2"},
		{[]string{"Antigravity", "Antigravity #2", " Antigravity #3 "}, "Antigravity #4"},
	}
	for _, c := range cases {
		if got := UniqueName("Antigravity", c.existing); got != c.want {
			t.Errorf("%v: %q, want %q", c.existing, got, c.want)
		}
	}
}

func TestValidateParticipants(t *testing.T) {
	m := mode("oxford", 3, role("pro", 1, 2, false), role("con", 1, 1, false))
	of := func(roles ...string) []Participant {
		var out []Participant
		for _, r := range roles {
			out = append(out, Participant{Agent: "claude", Role: r})
		}
		return out
	}
	for _, c := range []struct {
		ps   []Participant
		want string
	}{
		{of("pro"), "请先配置至少 2 位可用参与者"},
		{[]Participant{{Agent: "claude", Role: "pro"}, {Role: "con"}}, "请为每位参与者选择可用智能体"},
		{of("pro", "pro"), "「con」至少需要 1 位（当前 0 位）"},
		{of("pro", "con", "con"), "「con」最多允许 1 位（当前 2 位）"},
		{of("pro", "con"), ""},
	} {
		if got := Validate(m, c.ps); got != c.want {
			t.Errorf("%v: %q, want %q", c.ps, got, c.want)
		}
	}
}

func TestModeFilesAndErrors(t *testing.T) {
	if got := ScriptPath("modes/a.star"); got != ".trizano/modes/a.star" {
		t.Errorf("script %q", got)
	}
	if got := ScriptPath("../shared\\b.star"); got != "shared/b.star" {
		t.Errorf("script %q", got)
	}
	if f, l := BrokenTarget("modes/a.star:12:5: undefined: foo"); f != ".trizano/modes/a.star" || l != 12 {
		t.Errorf("target %q %d", f, l)
	}
	if f, l := BrokenTarget(".trizano/x.star:3: bad"); f != ".trizano/x.star" || l != 3 {
		t.Errorf("target %q %d", f, l)
	}
	if f, l := BrokenTarget("manifest is not JSON"); f != ManifestPath || l != 0 {
		t.Errorf("target %q %d", f, l)
	}
	for src, want := range map[string]string{"builtin": "内置", "user": "用户", "workspace": "仓库", "other": "other"} {
		if got := SourceLabel(src, false); got != want {
			t.Errorf("%s: %q", src, got)
		}
	}
	if SourceLabel("workspace", true) != "已自定义" {
		t.Error("an override is not named so")
	}
}
