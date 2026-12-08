package timeline

import (
	"context"
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// editSpec is what the dialog confirming an edit or a withdrawal shows
// (EditConfirmSpec).
type editSpec struct {
	title   string
	notices []string
	files   []*nodev1.ReviewFile
	// restore says the person chooses whether the files go back.
	restore     bool
	confirm     string
	destructive bool
}

// editConfirmSpec is what the dialog shows of what an edit drops, nil
// where it drops nothing past the turn and can go at once
// (editConfirmSpec).
func editConfirmSpec(p *nodev1.PreviewEditResponse, withdraw bool, turn int, agent string) *editSpec {
	restore := p.GetFilesAvailability() == nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE && len(p.GetFiles()) > 0
	unavailable := p.GetFilesAvailability() == nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_TOO_LARGE ||
		p.GetFilesAvailability() == nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_UNAVAILABLE
	var notices []string
	if p.GetDroppedTurns() > 1 {
		notices = append(notices, fmt.Sprintf("将清掉之后的 %d 轮对话", p.GetDroppedTurns()-1))
	}
	if p.GetRunning() {
		notices = append(notices, "会先停止当前这一轮")
	}
	if p.GetQueuedMessages() > 0 {
		notices = append(notices, fmt.Sprintf("排队中的 %d 条消息也会清掉", p.GetQueuedMessages()))
	}
	if p.GetTruncation() == nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD {
		notices = append(notices, fmt.Sprintf("%s 不支持原生截断，会开新会话并用前 %d 轮记录重建上下文", agent, turn-1))
	}
	if unavailable {
		notices = append(notices, "无法回退文件："+p.GetFilesUnavailableReason())
	}
	if !withdraw && !restore && len(notices) == 0 {
		return nil
	}
	sp := &editSpec{title: "确认重新发送？", notices: notices, restore: restore, confirm: "确定", destructive: withdraw}
	switch {
	case withdraw:
		sp.title = "撤回这条消息？"
	case restore:
		sp.title = "重发并回退文件？"
	}
	if restore {
		sp.files = p.GetFiles()
	}
	switch {
	case unavailable:
		sp.confirm = "仅截断对话"
	case withdraw:
		sp.confirm = "撤回"
	}
	return sp
}

// editChoice is what the person chose in the dialog.
type editChoice uint8

const (
	editCancel editChoice = iota
	editKeepFiles
	editRestoreFiles
)

// editAsk is the dialog showing, and what hears the choice.
type editAsk struct {
	spec   *editSpec
	choose func(editChoice)
}

// editedFor is how long the toast of an edit sent shows.
const editedFor = 2500 * time.Millisecond

// Editor returns what sends the edits of the person's messages, as the
// composer in edit mode asks (submitEditMessage): it previews what an edit
// drops and has the person confirm it where it drops more than its turn,
// may put files back, or withdraws the message, then sends text and the
// attachments in place of the message item of the turn numbered turn;
// done hears whether it went. Call it while a view is made: the dialog
// shows over the window while it lasts.
func Editor(m *state.App, act state.Actions) func(se *state.Session, item string, turn int, text string, attachments []string, done func(ok bool)) {
	c := ui.Current()
	scope := act.Scope()
	asking := ui.NewSignalFunc[*editAsk](nil, nil)
	ui.DynamicOn(asking.Get, func(q *editAsk) {
		if q != nil {
			editDialog(c, q, func(ch editChoice) {
				asking.Set(nil)
				q.choose(ch)
			})
		}
	})
	fail := func(title string, err error) {
		toast.Show(c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
	}
	return func(se *state.Session, item string, turn int, text string, attachments []string, done func(ok bool)) {
		key, name := se.Key, se.Info.Peek().GetName()
		sessions := act.Node(key.Node).Sessions
		var preview *nodev1.PreviewEditResponse
		scope.Do(func(ctx context.Context) error {
			var err error
			preview, err = sessions.PreviewEdit(ctx, &nodev1.PreviewEditRequest{Session: name, Item: item})
			return err
		}, func(err error) {
			if err != nil {
				fail("无法预览编辑影响", err)
				done(false)
				return
			}
			withdraw := text == "" && len(attachments) == 0
			send := func(restore bool) {
				// The turn the edit stops ends by hand: no news.
				if preview.GetRunning() {
					notify.MarkInterrupted(key)
				}
				var res *nodev1.EditMessageResponse
				scope.Do(func(ctx context.Context) error {
					var err error
					res, err = sessions.EditMessage(ctx, &nodev1.EditMessageRequest{Session: name, Item: item, Text: text, Attachments: attachments, RestoreFiles: restore})
					return err
				}, func(err error) {
					if err != nil {
						title := "重新发送失败"
						if withdraw {
							title = "撤回失败"
						}
						fail(title, err)
						done(false)
						return
					}
					act.PutSession(key.Node, res.GetSession())
					done(true)
					t := toast.Toast{Title: "已重新发送", Tone: toast.Success, Duration: editedFor}
					if withdraw {
						t.Title = "已撤回消息"
					}
					switch n := res.GetDroppedTurns(); {
					case restore:
						t.Description = "已回退相关文件改动"
					case n > 1 && withdraw:
						t.Description = fmt.Sprintf("已移除 %d 轮对话", n)
					case n > 1:
						t.Description = fmt.Sprintf("已移除后续 %d 轮对话", n-1)
					}
					toast.Show(c, t)
				})
			}
			spec := editConfirmSpec(preview, withdraw, turn, agentTitle(m, key.Node, se.Info.Peek().GetAgent()))
			if spec == nil {
				send(false)
				return
			}
			asking.Set(&editAsk{spec, func(ch editChoice) {
				if ch == editCancel {
					done(false)
					return
				}
				send(ch == editRestoreFiles)
			}})
		})
	}
}

// agentTitle is the title of a node's agent, or its id for one unknown.
func agentTitle(m *state.App, node, agent string) string {
	for _, n := range m.Nodes.Peek() {
		if n.ID != node {
			continue
		}
		for _, a := range n.Agents.Peek() {
			if a.GetId() == agent {
				return a.GetTitle()
			}
		}
	}
	return agent
}

// The dialog is AlertDialog, as toast.Confirm draws it: centered from sm,
// max-w-lg rounded-2xl; a sheet at the bottom under it.
var (
	dialogScrim  = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	dialogBack   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(dialogScrim), s.Align(s.Center))
	dialogPanel  = s.Of(s.Width(s.Fill), s.MinWidth(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	dialogBoxed  = s.Of(s.MaxWidth(512), s.Radius(theme.Radius2XL), s.BorderWidth(1))
	dialogSheet  = s.Of(s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	dialogHead   = s.Of(s.Gap(8), s.Padding(24))
	dialogHeadN  = s.Of(s.Gap(8), s.Padding(24, 24, 16, 24), s.Align(s.Center))
	dialogGrip   = s.Of(s.AlignSelf(s.Center), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	dialogTitle  = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	dialogNotice = s.Of(theme.TextSM, muted)
	dialogFoot   = s.Of(s.Gap(8), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	dialogFootW  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	dialogFootN  = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	editFiles    = s.Of(s.Margin(8, 0, 0, 0), s.MaxHeight(224), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.35)))
	editFile     = s.Of(s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(6, 12), theme.TextXS, s.BorderColor(theme.Divider.Alpha(0.6)))
	editFilePath = s.Of(oneLine, theme.Mono, s.TextColor(s.Palette.Text))
)

// dialogWide is the window width from which the dialog is centered,
// Tailwind's sm.
const dialogWide = 640

// editDialog asks the person to confirm an edit: what it drops, the files
// that would go back, and the choices; Enter takes the primary one, as
// putting the files back where offered, Escape cancels.
func editDialog(c *ui.Context, q *editAsk, choose func(editChoice)) {
	wide := func() bool { return c.Size().Get().Width >= dialogWide }
	pick := func(w, n s.Attr) func() s.Attr {
		return func() s.Attr {
			if wide() {
				return w
			}
			return n
		}
	}
	sp := q.spec
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(dialogBack, s.Dynamic(pick(s.Padding(16), s.Padding(48, 0, 0, 0)))).Modal().
			OverlayShortcut(0, ui.KeyEscape, func() { choose(editCancel) }).Children(func() {
			ui.Spacer()
			ui.Column().Style(dialogPanel, s.Dynamic(pick(dialogBoxed, dialogSheet))).Role(ui.RoleAlertDialog).Label(sp.title).Children(func() {
				ui.Box().Style(dialogGrip).Hidden(wide)
				centered := s.When(func() bool { return !wide() }, s.TextAlign(s.Center))
				ui.Column().Style(s.Dynamic(pick(dialogHead, dialogHeadN))).Children(func() {
					ui.Text(sp.title).Style(dialogTitle, centered)
					for _, n := range sp.notices {
						ui.Text(n).Style(dialogNotice, centered)
					}
					if len(sp.files) > 0 {
						ui.ScrollView().Style(editFiles, s.Width(s.Fill)).Children(func() {
							for i, f := range sp.files {
								ui.Row().Style(editFile, s.When(i > 0, s.BorderWidth(1, 0, 0, 0))).Children(func() {
									ui.Text(f.GetPath()).Style(editFilePath).Tooltip(f.GetPath())
									if f.GetBinary() {
										ui.Text("二进制").Style(muted, s.NoShrink(true))
									} else {
										diffStat(func() worklog.Stat { return worklog.Stat{Adds: int(f.GetAdded()), Dels: int(f.GetRemoved())} }, false)
									}
								})
							}
						})
					}
				})
				ui.Row().Style(dialogFoot, s.Dynamic(pick(dialogFootW, dialogFootN))).Children(func() {
					tall := s.When(func() bool { return !wide() }, s.MinHeight(44))
					ui.Button("取消").Style(theme.Ghost, tall).OnClick(func() { choose(editCancel) })
					if sp.restore {
						ui.Button("不回退文件").Style(theme.Outline, tall).OnClick(func() { choose(editKeepFiles) })
						ui.Button("回退文件").Style(theme.Primary, tall).AutoFocus().OnClick(func() { choose(editRestoreFiles) })
						return
					}
					look := theme.Primary
					if sp.destructive {
						look = theme.Destructive
					}
					ui.Button(sp.confirm).Style(look, tall).AutoFocus().OnClick(func() { choose(editKeepFiles) })
				})
			})
			ui.Box().Style(s.Grow(3)).Hidden(func() bool { return !wide() })
		})
	})
}
