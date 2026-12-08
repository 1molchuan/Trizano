package worklog

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestFormatElapsed(t *testing.T) {
	t.Run("reads in seconds, minutes or hours", func(t *testing.T) {
		for in, want := range map[float64]string{12.7: "12 秒", 65: "1 分 05 秒", 3720: "1 小时 02 分"} {
			if got := FormatElapsed(in); got != want {
				t.Errorf("FormatElapsed(%v) = %q, want %q", in, got, want)
			}
		}
	})
}

func TestCompactCount(t *testing.T) {
	t.Run("counts thousands as k, to a tenth, as TurnFold's compactCount", func(t *testing.T) {
		for in, want := range map[int64]string{950: "950", 1200: "1.2k", 2000: "2k", 1250: "1.3k"} {
			if got := CompactCount(in); got != want {
				t.Errorf("CompactCount(%v) = %q, want %q", in, got, want)
			}
		}
	})
}

func TestSessionOutputs(t *testing.T) {
	edit := func(ms int64, status nodev1.ToolStatus, changes ...*nodev1.FileChange) *nodev1.Item {
		return &nodev1.Item{Id: fmt.Sprint("i", ms), CreateTime: timestamppb.New(time.UnixMilli(ms)), Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Edit", Status: status, Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{Changes: changes}},
		}}}
	}
	change := func(path string, kind nodev1.FileChangeKind) *nodev1.FileChange {
		return &nodev1.FileChange{Path: path, Kind: kind}
	}
	const (
		add = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
		upd = nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE
		del = nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE
		ok  = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	)
	t.Run("lists added and changed files once, last touched first", func(t *testing.T) {
		got := SessionOutputs([]*nodev1.Item{
			edit(1, ok, change("a.md", add)),
			edit(2, ok, change("b.go", upd)),
			{Id: "u", Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "hi"}}},
			edit(3, ok, change("a.md", upd)),
		})
		want := []Output{{"a.md", time.UnixMilli(3)}, {"b.go", time.UnixMilli(2)}}
		if len(got) != 2 || got[0].Path != want[0].Path || !got[0].Time.Equal(want[0].Time) || got[1].Path != want[1].Path || !got[1].Time.Equal(want[1].Time) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("drops deleted files and failed edits", func(t *testing.T) {
		got := SessionOutputs([]*nodev1.Item{
			edit(1, ok, change("a.md", add), change("c.ts", add)),
			edit(2, ok, change("a.md", del)),
			edit(3, nodev1.ToolStatus_TOOL_STATUS_FAILED, change("d.ts", add)),
		})
		if len(got) != 1 || got[0].Path != "c.ts" {
			t.Errorf("got %v", got)
		}
	})
}
