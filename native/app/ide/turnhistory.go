package ide

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

type historyTurn struct {
	id, prompt string
	number     int
	running    bool
}

func historyTurns(tl *state.Timeline, se *state.Session) []historyTurn {
	items := tl.Items.Get()
	values := make([]*nodev1.Item, len(items))
	for i, item := range items {
		values[i] = item.Value.Get()
	}
	numbers := worklog.TurnIndices(values, tl.Earlier.Get())
	var turns []historyTurn
	for _, it := range values {
		id := it.GetTurn()
		if id == "" || it.GetParentToolId() != "" {
			continue
		}
		if n, ok := numbers[id]; ok {
			prompt, _, _ := strings.Cut(it.GetUser().GetText(), "\n")
			turns = append(turns, historyTurn{id: id, number: n, prompt: prompt})
			delete(numbers, id)
		}
	}
	slices.Reverse(turns)
	if len(turns) > 0 {
		turns[0].running = se.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING
	}
	return turns
}

func (b *bench) turnHistory() {
	ui.DynamicOn(b.session.Get, func(se *state.Session) {
		if se == nil {
			notice("请选择对话以查看轮次历史。")
			return
		}
		tl := b.m.Timeline(se.Key)
		ui.Show(tl.Loaded, func() {
			turns := ui.NewMemoFunc(func() []historyTurn { return historyTurns(tl, se) }, slices.Equal)
			picked := ui.NewSignal("")
			selected := ui.NewMemo(func() historyTurn {
				all := turns.Get()
				id := picked.Get()
				for _, turn := range all {
					if turn.id == id {
						return turn
					}
				}
				if len(all) > 0 {
					return all[0]
				}
				return historyTurn{}
			})
			ui.List(turns, func(t historyTurn) historyTurn { return t }, func(t historyTurn, _ ui.ListRow) {
				label := fmt.Sprintf("第 %d 轮", t.number)
				active := func() bool { return selected.Get().id == t.id }
				ui.ButtonBase().Label(label).Tooltip(t.id).Style(reviewRow, s.When(active, s.Background(theme.Muted))).OnClick(func() {
					picked.Set(t.id)
				}).Children(func() {
					ui.Text(label).Style(s.NoShrink(true))
					ui.Text(t.prompt).Style(grow, oneLine, muted)
					if t.running {
						ui.Text("进行中").Style(theme.TextXS, s.NoShrink(true))
					}
				})
			}).Label("已加载轮次").RowHeight(28).Style(s.Padding(0, 8), s.Height(func() s.Length {
				return s.Px(float32(28 * min(4, len(turns.Get()))))
			}))
			ui.Show(func() bool { return tl.Earlier.Get() > 0 }, func() {
				ui.Button("加载更多轮次").Style(theme.Outline, theme.ButtonXS, s.Margin(4, 16)).OnClick(func() { b.act.LoadEarlier(se.Key) })
			})
			ui.DynamicOn(selected.Get, func(t historyTurn) {
				if t.id == "" {
					notice("暂无已加载的轮次。")
					return
				}
				session := se.Info.Peek().GetName()
				ui.Text(fmt.Sprintf("第 %d 轮 · 本轮期间变化", t.number)).Style(theme.TextSM, s.Padding(8, 16, 4, 16))
				notice("起止检查点之间可能包含手动修改或并发任务的改动。")
				b.turnChanges(session, t.id, "", func(res *nodev1.GetTurnChangesResponse) {
					b.historyFiles(session, t, res.GetFiles())
				})
			})
		}, func() { notice("正在加载轮次…") })
	})
}

// Each selection and each open dialog owns its request.
func (b *bench) turnChanges(session, turn, path string, show func(*nodev1.GetTurnChangesResponse)) {
	type result struct {
		changes *nodev1.GetTurnChangesResponse
		failure string
	}
	answer := ui.NewSignal(result{})
	var res *nodev1.GetTurnChangesResponse
	b.act.Scope().Do(func(ctx context.Context) (err error) {
		res, err = b.act.Node(b.node).Review.GetTurnChanges(ctx, &nodev1.GetTurnChangesRequest{Session: session, Turn: turn, Path: path})
		return err
	}, func(err error) {
		if err != nil {
			answer.Set(result{failure: toast.Message(err)})
			return
		}
		answer.Set(result{changes: res})
	})
	ui.DynamicOn(answer.Get, func(r result) {
		switch {
		case r.failure != "":
			notice(r.failure)
		case r.changes == nil:
			notice("正在读取检查点…")
		case r.changes.GetUnavailableReason() != "":
			notice(r.changes.GetUnavailableReason())
		default:
			show(r.changes)
		}
	})
}

func (b *bench) historyFiles(session string, turn historyTurn, files []*nodev1.ReviewFile) {
	if len(files) == 0 {
		notice("本轮期间没有文件变化。")
		return
	}
	var added, removed int64
	for _, f := range files {
		added += int64(f.GetAdded())
		removed += int64(f.GetRemoved())
	}
	ui.Row().Style(reviewTotals, s.Padding(8, 16)).Children(func() {
		ui.Text(fmt.Sprintf("%d 个文件", len(files)))
		historyStats(added, removed)
	})
	open := ui.NewSignal[*nodev1.ReviewFile](nil)
	ui.List(ui.NewMemoFunc(func() []*nodev1.ReviewFile { return files }, nil), (*nodev1.ReviewFile).GetPath, func(f *nodev1.ReviewFile, _ ui.ListRow) {
		path := f.GetPath()
		ui.ButtonBase().Label(path).Tooltip(path).Style(reviewRow).OnClick(func() { open.Set(f) }).Children(func() {
			icon.Seti(path, 14, 13)
			ui.Text(path).Style(grow, oneLine).TruncateStart()
			ui.Text(historyKind(f)).Style(theme.TextXS, muted, s.NoShrink(true))
			if f.GetBinary() {
				ui.Text("二进制").Style(theme.TextXS, muted, s.NoShrink(true))
			} else {
				historyStats(int64(f.GetAdded()), int64(f.GetRemoved()))
			}
		})
	}).Label("本轮期间变化").RowHeight(28).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8))
	ui.DynamicOn(open.Get, func(f *nodev1.ReviewFile) {
		if f == nil {
			return
		}
		dialog.Frame(b.c, dialog.Options{Label: "轮次差异", MaxWidth: 1200, Close: func() { open.Set(nil) },
			Fixed: func(size ui.Size) (float32, float32) { return size.Width * .94, size.Height * .82 },
		}, func(wide func() bool) {
			source := fmt.Sprintf("%s/%s · 第 %d 轮（%s）· %s · %s", b.node, session, turn.number, turn.id, historyKind(f), f.GetPath())
			dialog.Header(wide, nil, "轮次差异 · 只读", source)
			b.turnChanges(session, turn.id, f.GetPath(), func(res *nodev1.GetTurnChangesResponse) {
				b.historyDiff(f.GetPath(), res.GetFile())
			})
		})
	})
}

func historyKind(f *nodev1.ReviewFile) string {
	switch f.GetKind() {
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD:
		return "新增"
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE:
		return "删除"
	default:
		return "修改"
	}
}

func historyStats(added, removed int64) {
	ui.Text(fmt.Sprintf("+%d", added)).Style(stat, s.TextColor(theme.DiffAdd))
	ui.Text(fmt.Sprintf("−%d", removed)).Style(stat, s.TextColor(theme.DiffDel))
}

func (b *bench) historyDiff(path string, f *nodev1.GetReviewFileResponse) {
	switch {
	case f.GetBinary():
		notice("二进制文件，无法显示文本差异。")
		return
	case f.GetTruncated():
		notice("文件过大，无法显示文本差异。")
		return
	}
	version := func(exists bool, sha string) string {
		if !exists {
			return "不存在"
		}
		return sha[:min(12, len(sha))]
	}
	notice(fmt.Sprintf("开始 %s → 结束 %s", version(f.GetBaseExists(), f.GetBaseSha256()), version(f.GetExists(), f.GetSha256())))
	// Disk only tells us about drift. Both buffers come from the checkpoints.
	status := ui.NewSignal("正在比对磁盘版本…")
	var disk *nodev1.FileStat
	b.act.Scope().Do(func(ctx context.Context) error {
		res, err := b.act.Node(b.node).Files.StatFiles(ctx, &nodev1.StatFilesRequest{Workspace: b.wsName, Files: []*nodev1.FileStamp{{Path: path}}})
		if err != nil {
			return err
		}
		disk = res.GetFiles()[0]
		return nil
	}, func(err error) {
		switch {
		case err != nil:
			status.Set("无法比对磁盘版本：" + toast.Message(err))
		case disk.GetExists() != f.GetExists() || disk.GetSha256() != f.GetSha256():
			status.Set("文件后来已修改，当前显示本轮结束时的版本。")
		default:
			status.Set("打开时磁盘与结束检查点一致。")
		}
	})
	ui.Text(status).Style(theme.TextXS, s.Padding(4, 16, 12, 16))
	ui.DynamicOn(func() [4]any {
		return [4]any{b.c.Theme().Dark, b.set.CodeColors(), b.set.CodeWrap.Get(), b.set.CodeFontSize.Get()}
	}, func([4]any) {
		th := ui.Untrack(b.c.Theme)
		colors := *theme.Editor
		colors.Added, colors.Deleted, colors.Background = th.Resolve(theme.DiffAdd), th.Resolve(theme.DiffDel), th.Resolve(s.Palette.Background)
		colors.Text = th.Resolve(colors.Text)
		theme.ApplyCode(&colors, ui.Untrack(b.set.CodeColors))
		d := &editor.DiffState{
			Old: editor.NewBuffer(f.GetBaseText()), New: editor.NewBuffer(f.GetText()), Layout: editor.DiffUnified,
			Theme: &colors, Font: editor.Font{Family: theme.Font, Size: float32(b.set.CodeFontSize.Peek())}, LineHeight: 1.5, Wrap: b.set.CodeWrap.Peek(),
		}
		lang := editor.LanguageFor(path)
		d.Old.SetLanguage(lang)
		d.New.SetLanguage(lang)
		editor.DiffView(d).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	})
}
