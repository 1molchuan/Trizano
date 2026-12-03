package discussion

import (
	"slices"
	"testing"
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
