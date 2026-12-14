package ide

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	models "github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

type overlapActions struct{ state.Actions }
type overlapReview struct {
	nodev1connect.ReviewServiceClient
}

func (a overlapActions) Node(id string) *state.NodeClients {
	c := a.Actions.Node(id)
	c.Review = overlapReview{c.Review}
	return c
}

func (r overlapReview) GetReview(ctx context.Context, req *nodev1.GetReviewRequest) (*nodev1.GetReviewResponse, error) {
	res, err := r.ReviewServiceClient.GetReview(ctx, req)
	for _, f := range res.GetReview().GetFiles() {
		f.ManualConflict = f.Path == reviewMiddle
	}
	return res, err
}

func (r overlapReview) GetReviewFile(ctx context.Context, req *nodev1.GetReviewFileRequest) (*nodev1.GetReviewFileResponse, error) {
	res, err := r.ReviewServiceClient.GetReviewFile(ctx, req)
	if err == nil && req.Path == reviewMiddle {
		before := strings.Replace(res.Text, "logs why", "logs the error", 1)
		res.BeforeManualText = &before
	}
	return res, err
}

func TestReviewManualComparisonIsReadOnly(t *testing.T) {
	r := newRig(t, 1450, 840, func(a state.Actions) state.Actions { return overlapActions{a} })
	r.openProject()
	r.click("待审阅")
	r.click(reviewMiddle)
	r.click("下一处")
	r.click("查看手改前")
	r.has("手改前 → 已保存版 · 只读", true)
	r.key(ui.KeyY)
	r.key(ui.KeyEscape)
	r.has("手改前 → 已保存版 · 只读", false)
	r.has("2/4 处", true)
	r.click("还原本文件")
	r.has("可能覆盖这些修改", true)
	r.click("取消")
	r.has("本文件剩余 4 处", true)
}

const (
	reviewWorkspace = "workspaces/trizano"
	reviewMiddle    = "src/server.go"
	reviewLast      = "src/zzz.go"
)

func reviewRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, 1500, 850)
	c := r.act.Node("mac-mini").Review
	ctx := context.Background()
	fixture.SetFile(r.act, "mac-mini", reviewWorkspace, reviewLast, "after\n")
	pair, err := c.GetReviewFile(ctx, &nodev1.GetReviewFileRequest{Workspace: reviewWorkspace, Path: reviewLast})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.SetReviewBase(ctx, &nodev1.SetReviewBaseRequest{Workspace: reviewWorkspace, Path: reviewLast, ExpectedBaseSha256: pair.BaseSha256, BaseText: "before\n"})
	if err != nil {
		t.Fatal(err)
	}
	r.openProject()
	return r
}

func TestReviewUsesDiskAndProtectsDraft(t *testing.T) {
	r := reviewRig(t)
	r.ps.ShowFile(trizanoWs, reviewMiddle, 4)
	r.settle()
	r.has("审阅此文件", true)
	r.has("改动操作", false)
	r.focusEditor(reviewMiddle)
	r.type_("1中文")
	draft, dirty := models.For(r.m).DirtyText(trizanoWs, reviewMiddle)
	if !dirty || !strings.Contains(draft, "1中文") {
		t.Fatalf("draft %q", draft)
	}
	r.has("连续审阅", false)
	r.click("审阅此文件")
	r.has("本文件剩余 4 处", true)
	r.has("有未保存草稿", true)
	r.key(ui.KeyN)
	r.click("跳过文件")
	r.has("文件 3/3", true)
	r.click("上一个文件")
	r.click("在源码中编辑")
	r.has("连续审阅", false)
	if got, ok := models.For(r.m).DirtyText(trizanoWs, reviewMiddle); !ok || got != draft {
		t.Fatalf("draft overwritten: %q", got)
	}
}

func TestReviewDecisionsAndUndo(t *testing.T) {
	r := reviewRig(t)
	r.click("待审阅")
	r.click(reviewMiddle)
	r.has("文件 2/3", true)
	r.has("1/4 处 · L3", true)
	r.click("保留此处")
	r.has("本文件剩余 3 处", true)
	r.click("还原此处")
	r.has("本文件剩余 2 处", true)
	r.click("还原本文件")
	r.has("文件 3/3 · 剩 2", true)
	got, _ := fixture.File(r.act, "mac-mini", reviewWorkspace, reviewMiddle)
	if !strings.Contains(got, "\"log\"") || strings.Contains(got, "logs why") || !strings.Contains(got, "func (s *Server) Addr") {
		t.Fatalf("unexpected mixed result %q", got)
	}
	r.click("撤销上次")
	r.has("文件 2/3 · 剩 3", true)
	r.has("本文件剩余 2 处", true)
	r.click("保留此处")
	// Two clicks without advancing the UI clock only decide B.
	if err := r.tt.Click("保留此处"); err != nil {
		t.Fatal(err)
	}
	r.has("文件 3/3 · 剩 2", true)
	r.click("保留此处")
	r.has("文件 3/3 · 剩 2", true)
	r.click("下一个文件")
	r.has("文件 1/3 · 剩 2", true)
	r.click("上一个文件")
	r.has("文件 3/3 · 剩 2", true)
}

func TestReviewRowMenuStartsAtSuccessor(t *testing.T) {
	r := reviewRig(t)
	r.click("待审阅")
	r.click("审阅操作 " + reviewMiddle)
	r.click("保留本文件")
	r.has("文件 3/3 · 剩 2", true)
	r.click("撤销上次")
	r.has("文件 2/3 · 剩 3", true)
	r.key(ui.KeyJ)
	r.has("2/4 处", true)
	r.key(ui.KeyK)
	r.has("1/4 处", true)
	r.key(ui.KeyEscape)
	r.has("连续审阅", false)
}

func TestReviewDriftHoldsPosition(t *testing.T) {
	r := reviewRig(t)
	r.click("待审阅")
	r.click(reviewMiddle)
	fixture.SetFile(r.act, "mac-mini", reviewWorkspace, reviewMiddle, "external\n")
	r.click("还原本文件")
	r.has("待审阅内容已变化", true)
	r.has("文件 2/3", true)
	got, _ := fixture.File(r.act, "mac-mini", reviewWorkspace, reviewMiddle)
	if got != "external\n" {
		t.Fatalf("changed underneath review: %q", got)
	}
}

func TestReviewRefreshingCachedSource(t *testing.T) {
	r := reviewRig(t)
	r.ps.ShowFile(trizanoWs, reviewMiddle, 0)
	r.settle()
	if !strings.Contains(r.active.Text(), "logs why") {
		t.Fatal("fixture does not show the pending source")
	}
	r.click("审阅此文件")
	r.click("还原本文件")
	r.ps.SelectFile(trizanoWs, reviewMiddle)
	r.settle()
	got, _ := fixture.File(r.act, "mac-mini", reviewWorkspace, reviewMiddle)
	if r.active.Text() != got || strings.Contains(got, "logs why") {
		t.Fatalf("stale editor %q, disk %q", r.active.Text(), got)
	}
}

func TestReviewLastDeletionReturnsToSourceAndResetsOrder(t *testing.T) {
	r := newRig(t, 1350, 820)
	c := r.act.Node("mac-mini").Review
	ctx := context.Background()
	_, err := c.AcceptFiles(ctx, &nodev1.AcceptFilesRequest{Workspace: reviewWorkspace, Paths: []string{reviewMiddle}})
	if err != nil {
		t.Fatal(err)
	}
	r.openProject()
	r.ps.ShowFile(trizanoWs, "src/main.go", 2)
	r.settle()
	r.click("待审阅")
	r.click("src/feature.go")
	r.click("删除新文件")
	r.click("确认还原")
	r.has("审阅完成", true)
	r.click("返回编辑")
	if f := r.ps.Files(trizanoWs); f.Reviewing || f.Active != "src/main.go" || len(f.Tabs) != 1 {
		t.Fatalf("missing tab became the editor: %+v", f)
	}
	pair, err := c.GetReviewFile(ctx, &nodev1.GetReviewFileRequest{Workspace: reviewWorkspace, Path: reviewMiddle})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.SetReviewBase(ctx, &nodev1.SetReviewBaseRequest{Workspace: reviewWorkspace, Path: reviewMiddle, ExpectedBaseSha256: pair.BaseSha256, BaseText: "previous\n"})
	if err != nil {
		t.Fatal(err)
	}
	fixture.Emit(r.act, "mac-mini", &nodev1.Event{Kind: &nodev1.Event_Review{Review: &nodev1.ReviewChanged{Workspace: reviewWorkspace, Rev: res.Review.Rev, Files: 1}}})
	r.settle()
	r.click(reviewMiddle)
	r.has("文件 1/1 · 剩 1", true)
}

func TestReviewHunkPreservesEndings(t *testing.T) {
	for _, pair := range [][2]string{
		{"a\r\nb\r\n", "a\r\nchanged\r\n"},
		{"a\nb", "a\n"},
		{"a\n", "a"},
		{"", "start\n"},
		{"removed\n", ""},
	} {
		base, disk := pair[0], pair[1]
		d := editor.DiffState{Old: editor.NewBuffer(base), New: editor.NewBuffer(disk)}
		hs := d.Hunks()
		if len(hs) != 1 {
			t.Fatalf("expected one change for %q: %v", pair, hs)
		}
		if got := reviewHunkText(base, disk, hs[0], true); got != base {
			t.Errorf("restore %q: %q", pair, got)
		}
		if got := reviewHunkText(base, disk, hs[0], false); got != disk {
			t.Errorf("keep %q: %q", pair, got)
		}
	}
}
