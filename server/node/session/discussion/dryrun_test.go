package discussion

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestDryRunCommitteeTrajectory(t *testing.T) {
	mode, ok := BuiltinMode("committee")
	if !ok {
		t.Fatal("builtin committee mode missing")
	}

	res, err := DryRun(mode, DryRunOptions{Seed: 1})
	if err != nil {
		t.Fatalf("DryRun: %v", err)
	}
	if res.Err != nil {
		t.Fatalf("DryRun run error: %v", res.Err)
	}

	var stages []string
	for _, step := range res.Steps {
		if step.Batch == nil {
			continue
		}
		if len(stages) == 0 || stages[len(stages)-1] != step.Batch.Stage {
			stages = append(stages, step.Batch.Stage)
		}
	}
	want := []string{"独立盲答", "交叉质询", "主席总结"}
	if !slices.Equal(stages, want) {
		t.Fatalf("stage trajectory = %v, want %v\nfull output:\n%s", stages, want, res.Format())
	}
}

func TestDryRunKnockoutFourAndFiveContenders(t *testing.T) {
	mode, ok := BuiltinMode("knockout")
	if !ok {
		t.Fatal("builtin knockout mode missing")
	}

	cases := []struct {
		name         string
		participants []string
		wantMatches  int
		wantStages   []string
		wantBye      bool
	}{
		{
			name:         "4 contenders + 1 judge",
			participants: []string{"claude", "codex", "opencode", "copilot", "claude"},
			wantMatches:  3,
			wantStages:   []string{"半决赛", "决赛", "冠军点评"},
			wantBye:      false,
		},
		{
			name:         "5 contenders + 1 judge (with bye)",
			participants: []string{"claude", "codex", "opencode", "copilot", "claude", "codex"},
			wantMatches:  4,
			wantStages:   []string{"四分之一决赛", "半决赛", "决赛", "冠军点评"},
			wantBye:      true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := DryRun(mode, DryRunOptions{
				Participants: tc.participants,
				Seed:         2,
			})
			if err != nil {
				t.Fatalf("DryRun: %v", err)
			}
			if res.Err != nil {
				t.Fatalf("DryRun run error: %v\n%s", res.Err, res.Format())
			}

			g := res.Graph
			if !slices.Equal(g.Stages, tc.wantStages) {
				t.Fatalf("stages = %v, want %v\n%s", g.Stages, tc.wantStages, res.Format())
			}
			byID := make(map[string]*nodev1.GraphNode, len(g.Nodes))
			for _, n := range g.Nodes {
				byID[n.Id] = n
			}
			parentOf := make(map[string]string, len(g.Edges))
			for _, e := range g.Edges {
				if e.Kind == "tree" {
					parentOf[e.To] = e.From
				}
			}

			var matchGroups int
			var finalStageID string
			for _, n := range g.Nodes {
				if n.Kind == "group" {
					matchGroups++
				}
				if n.Kind == "stage" && n.Title != "冠军点评" {
					finalStageID = n.Id
				}
			}
			if matchGroups != tc.wantMatches {
				t.Fatalf("match groups = %d, want %d\n%s", matchGroups, tc.wantMatches, res.Format())
			}

			// Every non-finale entry must hang under a group node; final match has exactly 1 winner.
			var finalWinners, finalEliminated int
			for _, n := range g.Nodes {
				if n.Kind != "entry" {
					continue
				}
				pNode := byID[parentOf[n.Id]]
				if pNode.Kind == "stage" {
					if pNode.Title != "冠军点评" {
						t.Fatalf("match entry %+v missing group parent", n)
					}
					continue
				}
				if pNode.Kind != "group" {
					t.Fatalf("unexpected parent kind %q for entry %+v", pNode.Kind, n)
				}
				if parentOf[pNode.Id] == finalStageID {
					switch n.State {
					case "winner":
						finalWinners++
					case "eliminated":
						finalEliminated++
					}
				}
			}
			if finalWinners != 1 || finalEliminated != 1 {
				t.Fatalf("final match winners=%d eliminated=%d, want 1 and 1\n%s", finalWinners, finalEliminated, res.Format())
			}

			var sawBye bool
			for _, st := range res.Steps {
				if strings.Contains(st.Notice, "轮空") {
					sawBye = true
				}
			}
			if sawBye != tc.wantBye {
				t.Fatalf("sawBye = %v, want %v\n%s", sawBye, tc.wantBye, res.Format())
			}
		})
	}
}

func TestDryRunModeratedAlternatesHostAndMember(t *testing.T) {
	mode, ok := BuiltinMode("moderated")
	if !ok {
		t.Fatal("builtin moderated mode missing")
	}
	res, err := DryRun(mode, DryRunOptions{Seed: 1})
	if err != nil {
		t.Fatalf("DryRun: %v", err)
	}
	if res.Err != nil {
		t.Fatalf("DryRun run error: %v\n%s", res.Err, res.Format())
	}

	var roles []string
	for _, step := range res.Steps {
		if step.Batch == nil || step.Batch.InFinale {
			continue
		}
		for _, sp := range step.Batch.Speakers {
			roles = append(roles, sp.Role)
		}
	}
	if len(roles) < 2 {
		t.Fatalf("expected at least 2 speeches in moderated run, got %v\n%s", roles, res.Format())
	}
	if roles[0] != "host" {
		t.Fatalf("first speaker role = %q, want host", roles[0])
	}
	for i := 1; i < len(roles); i++ {
		if roles[i] == roles[i-1] {
			t.Fatalf("roles did not alternate at index %d: %v\n%s", i, roles, res.Format())
		}
	}
}

// P3 #2: dry-run room.write does not touch disk but still records artifacts.
func TestDryRunRoomWriteInMemoryNoDisk(t *testing.T) {
	mode := customScriptMode("dry-write", `
def run(room):
    if room.read("report.md") != None:
        fail("dry-run room.read must return None")
    room.write("report.md", "hello dry-run")
    room.stage("完成")
    room.ask(room.chair, "ok", see = "none")
`, []*nodev1.DiscussionRole{{Id: "member", Label: "成员", MinCount: 2}}, 2)

	res, err := DryRun(mode, DryRunOptions{Seed: 1})
	if err != nil {
		t.Fatalf("DryRun: %v", err)
	}
	if res.Err != nil {
		t.Fatalf("DryRun run error: %v\n%s", res.Err, res.Format())
	}
	want := ".trizano/discussions/dryrun/report.md"
	if !slices.Contains(res.Graph.GetArtifacts(), want) {
		t.Fatalf("artifacts = %v, want %q", res.Graph.GetArtifacts(), want)
	}
	if _, statErr := os.Stat(filepath.FromSlash(want)); !os.IsNotExist(statErr) {
		t.Fatalf("dry-run room.write must not create file on disk, stat err = %v", statErr)
	}
}

// P3 #5: all 5 built-in modes complete dry-run with human_checkpoints off and on; committee writes summary.md.
func TestDryRunAllBuiltinModesCheckpoints(t *testing.T) {
	modeIDs := []string{"committee", "oxford", "review", "moderated", "knockout"}
	for _, id := range modeIDs {
		mode, ok := BuiltinMode(id)
		if !ok {
			t.Fatalf("builtin mode %q missing", id)
		}
		for _, human := range []bool{false, true} {
			name := id + "/human=false"
			if human {
				name = id + "/human=true"
			}
			t.Run(name, func(t *testing.T) {
				opts := DryRunOptions{Seed: 1, HumanCheckpoints: human}
				if id == "knockout" { // two contenders finish in one round, which has no checkpoint
					opts.Participants = []string{"claude", "codex", "opencode", "claude", "codex"}
				}
				res, err := DryRun(mode, opts)
				if err != nil {
					t.Fatalf("DryRun: %v", err)
				}
				if res.Err != nil {
					t.Fatalf("DryRun run error: %v\n%s", res.Err, res.Format())
				}
				var sawCheckpoint bool
				for _, st := range res.Steps {
					if st.Question != "" && slices.Contains(st.Options, "继续下一轮") {
						sawCheckpoint = true
					}
				}
				if human && !sawCheckpoint {
					t.Fatalf("expected checkpoint prompt when human=true\n%s", res.Format())
				}
				if !human && sawCheckpoint {
					t.Fatalf("unexpected checkpoint prompt when human=false\n%s", res.Format())
				}
				if id == "committee" {
					hasSummary := false
					for _, a := range res.Graph.GetArtifacts() {
						if strings.HasSuffix(a, "/summary.md") {
							hasSummary = true
						}
					}
					if !hasSummary {
						t.Fatalf("committee artifacts = %v, want summary.md", res.Graph.GetArtifacts())
					}
				}
			})
		}
	}
}
