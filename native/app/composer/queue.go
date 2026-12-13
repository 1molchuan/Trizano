package composer

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	queueBox = s.Of(s.Margin(0, 0, 4, 0), s.Width(s.Fill))
	queued   = s.Of(s.Gap(8), s.Padding(6, 12), s.Radius(theme.RadiusLG), s.Background(s.Palette.SurfaceHover), theme.TextSM, s.Align(s.Center))
	ghostXS  = s.Of(theme.Ghost, theme.ButtonXS, s.NoShrink(true))
	clayXS   = s.Of(ghostXS, s.TextColor(theme.Clay), s.Hover(s.TextColor(theme.Clay)))
	// badge is a link of the text drawn as the composer's chips are, in a
	// line of words.
	badge = s.Of(s.Gap(2), s.MaxWidth(chipMaxW), s.FontWeight(s.Medium), s.Align(s.Center))
	// stashPanel is the popover of the stash, w-72 rounded-lg, its
	// viewport's p-4 kept; stashHead its header, stashRow a prompt of it.
	stashPanel = s.Of(s.Width(288), s.Padding(16), s.Radius(theme.RadiusLG), s.Gap(0))
	stashHead  = s.Of(s.Padding(8, 12), s.Gap(4), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	stashRow   = s.Of(s.Gap(8), s.Padding(8, 12), s.Align(s.Start), s.BorderColor(theme.Divider), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.5))))
	divided    = s.BorderWidth(1, 0, 0, 0)
	stashText  = s.Of(s.Grow(1), s.MinWidth(0), theme.TextXS, s.FixedLineHeight(19.5), s.MaxLines(2), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer))
	stashDrop  = s.Of(s.Width(20), s.Height(20), s.Padding(0), s.BorderWidth(0), s.Radius(theme.RadiusSM), s.NoShrink(true), s.Background(s.Transparent),
		muted, s.Opacity(0.7), s.Margin(2, 0, 0, 0), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Opacity(1)))
	dot = s.Of(s.Position(s.Absolute), s.Top(2), s.Right(2), s.Width(6), s.Height(6), s.Radius(3), s.Background(theme.Clay))
)

// delegationText is raw text in a line of words of size, its links drawn
// as badges at 0.9em (DelegationText).
func delegationText(text string, size float32) {
	for _, seg := range segments(text) {
		if seg.tok == nil {
			ui.Text(seg.text)
			continue
		}
		t := seg.tok
		color := theme.Delegation
		if t.session {
			color = theme.SessionLink
		}
		ui.Row().Style(badge, s.FontSize(0.9*size), s.TextColor(color)).Children(func() {
			if t.session {
				icon.Of(icon.MessageSquare, chipIcon)
			} else {
				icon.Agent(t.agent, chipIcon)
			}
			ui.Text(t.label).Style(s.SingleLine(true), s.MinWidth(0))
		})
	}
}

func (k *composer) rememberResend(d *nodev1.MessageDelivery) {
	if d.GetState() == nodev1.DeliveryState_DELIVERY_STATE_WAITING_RESEND {
		k.resendID.Set(d.Id)
	}
}

// A discussion turn starts with its topic. Further user items are steers.
// After reconnect the same delivery can also be queued or start a new turn.
func (k *composer) wasDiscussionSteer(id string) bool {
	if k.se.Info.Get().GetDiscussion() == nil {
		return false
	}
	var turn string
	for _, item := range k.m.Timeline(k.se.Key).Items.Get() {
		it := item.Value.Peek()
		if u := it.GetUser(); u != nil {
			if it.Turn == turn && u.DeliveryId == id {
				return true
			}
			turn = it.Turn
		}
	}
	return false
}

func (k *composer) deliveryStatus() {
	// A stop and the next start may arrive in one UI frame.
	initial := k.se.Info.Peek()
	k.rememberResend(initial.GetDelivery())
	ui.OnCleanup(k.act.OnNodeEvent(func(node string, ev *nodev1.Event) {
		se := ev.GetSession().GetSession()
		if se != nil && node == k.se.Key.Node && se.Name == initial.GetName() {
			k.rememberResend(se.Delivery)
		}
	}))
	status := ui.NewMemo(func() string {
		d := k.se.Info.Get().GetDelivery()
		switch d.GetState() {
		case nodev1.DeliveryState_DELIVERY_STATE_STEERED:
			return "驱动已接收原生插话"
		case nodev1.DeliveryState_DELIVERY_STATE_WAITING_RESEND:
			return "等待当前回合停止后重发"
		case nodev1.DeliveryState_DELIVERY_STATE_STARTED:
			if d.Id == k.resendID.Get() {
				return "重发已启动"
			}
			if k.wasDiscussionSteer(d.Id) {
				return "插话未消耗，已退回队列并启动新回合"
			}
			return "消息已发送，新回合已启动"
		case nodev1.DeliveryState_DELIVERY_STATE_FAILED:
			if d.Id == k.resendID.Get() {
				return "重发失败：" + d.Error
			}
			return "发送失败：" + d.Error
		}
		return ""
	})
	ui.Show(func() bool { return status.Get() != "" }, func() {
		ui.Text(status.Get).Style(theme.TextXS, muted, s.Margin(0, 0, 4, 0)).Role(ui.RoleStatus)
	})
}

// queue is the messages the node holds for the turn's end, oldest first,
// each to steer the turn now, take back into the input, or drop.
func (k *composer) queue() {
	if k.start == nil {
		k.deliveryStatus()
	}
	list := ui.NewMemoFunc(func() []string {
		var ids []string
		for _, q := range k.se.Info.Get().GetQueuedMessages() {
			ids = append(ids, q.GetId())
		}
		return ids
	}, slices.Equal)
	// editing is the message being taken back: out of the queue, and in
	// the input, once the node answers.
	editing := ui.NewSignal("")
	ui.Show(func() bool { return len(list.Get()) > 0 }, func() {
		ui.List(list, func(id string) string { return id }, func(id string, _ ui.ListRow) {
			all := k.se.Info.Peek().GetQueuedMessages()
			msg := all[slices.IndexFunc(all, func(q *nodev1.QueuedMessage) bool { return q.GetId() == id })]
			ui.Row().Style(queued).Children(func() {
				icon.Of(icon.Clock, 14).Style(muted)
				ui.Text(func() string {
					d := k.se.Info.Get().GetDelivery()
					if d.GetId() == id && d.State == nodev1.DeliveryState_DELIVERY_STATE_REQUEUED || k.wasDiscussionSteer(id) {
						return "插话未消耗，已退回队列"
					}
					return "排队中"
				}).Style(theme.TextXS, muted, s.NoShrink(true))
				ui.RichText(func() {
					if msg.GetText() == "" {
						var names []string
						for _, a := range msg.GetAttachments() {
							names = append(names, a.GetName())
						}
						ui.Text(strings.Join(names, "、"))
						return
					}
					delegationText(msg.GetText(), 14)
					if n := len(msg.GetAttachments()); n > 0 {
						ui.Text(fmt.Sprintf("（+%d 个附件）", n))
					}
				}).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
				ui.Button("").Label("立即插话").Tooltip("立即插话介入当前回合").Style(clayXS).OnClick(func() {
					k.updateQueue("无法立即插话", func(ctx context.Context) (*nodev1.Session, error) {
						res, err := k.act.Node(k.se.Key.Node).Sessions.UpdateQueuedMessage(ctx, &nodev1.UpdateQueuedMessageRequest{
							Session: "sessions/" + k.se.Key.Session, Id: id, Mode: nodev1.SendMode_SEND_MODE_STEER,
						})
						return res.GetSession(), err
					}, nil)
				}).Children(func() {
					icon.Of(icon.Zap, 12)
					ui.Text("立即插话")
				})
				ui.Show(func() bool { return editing.Get() == id }, func() {
					ui.Button("").Label("编辑").Style(ghostXS).Disabled(true).Children(func() { icon.Spinner(12, "正在取回") })
				}, func() {
					ui.Button("编辑").Style(ghostXS).Disabled(func() bool { return editing.Get() != "" || k.editing() }).OnClick(func() {
						editing.Set(id)
						k.updateQueue("无法取出排队消息", k.deleteQueued(id), func(ok bool) {
							editing.Set("")
							if !ok {
								return
							}
							k.drafts.Update(k.scopeKey, func(d Draft) Draft {
								d.Text = joinLines(msg.GetText(), d.Text)
								d.Attachments = append(slices.Clip(d.Attachments), k.drafts.restore(msg.GetAttachments())...)
								return d
							})
							k.ed.Focus()
						})
					})
				})
				ui.Button("").Label("移出队列").Style(theme.Ghost, theme.ButtonIconXS, s.NoShrink(true)).
					OnClick(func() { k.updateQueue("无法移除排队消息", k.deleteQueued(id), nil) }).
					Children(func() { icon.Of(icon.X, 16) })
			})
		}).RowStyle(s.Padding(0, 0, 4, 0)).Label("排队的消息").Style(queueBox)
	})
}

func (k *composer) deleteQueued(id string) func(context.Context) (*nodev1.Session, error) {
	return func(ctx context.Context) (*nodev1.Session, error) {
		res, err := k.act.Node(k.se.Key.Node).Sessions.DeleteQueuedMessage(ctx, &nodev1.DeleteQueuedMessageRequest{Session: "sessions/" + k.se.Key.Session, Id: id})
		return res.GetSession(), err
	}
}

// updateQueue changes the queue as call does, and puts the session it
// answers in the model; done, when given, hears whether it did.
func (k *composer) updateQueue(title string, call func(context.Context) (*nodev1.Session, error), done func(ok bool)) {
	var se *nodev1.Session
	k.scope.Do(func(ctx context.Context) error {
		var err error
		se, err = call(ctx)
		return err
	}, func(err error) {
		if err != nil {
			k.fail(title, err)
		} else {
			k.rememberResend(se.GetDelivery())
			k.act.PutSession(k.se.Key.Node, se)
		}
		if done != nil {
			done(err == nil)
		}
	})
}

// stashButton is the stash's button and its popover: the prompts set
// aside, newest first, each to take back into the input or drop.
func (k *composer) stashButton() {
	anchor := ui.Button("").Label("草稿暂存箱").Style(tool, s.Dynamic(func() s.Attr {
		// A ghost button shows pressed while its popup is open.
		if k.stashOpen.Get() {
			return s.Background(s.Palette.SurfaceHover)
		}
		return s.Attr{}
	})).
		Tooltip(func() string {
			if strings.TrimSpace(k.raw.Get().text) != "" {
				return "草稿暂存箱 (⌘⇧S 暂存当前)"
			}
			return fmt.Sprintf("草稿暂存箱 (%d)", len(k.stash.items.Get()))
		}).
		OnClick(func() { k.stashOpen.Set(!k.stashOpen.Peek()) }).
		Children(func() {
			icon.Of(icon.Bookmark, 14)
			ui.Show(func() bool { return len(k.stash.items.Get()) > 0 }, func() { ui.Box().Style(dot) })
		})
	ui.Popover(anchor, k.stashOpen, func(panel ui.Element) {
		panel.Style(stashPanel)
		ui.Row().Style(stashHead).Children(func() {
			ui.Text("草稿暂存箱").Style(theme.TextXS, s.FontWeight(s.Medium), s.Grow(1))
			ui.Show(func() bool { return strings.TrimSpace(k.raw.Get().text) != "" }, func() {
				ui.Button("暂存当前").Style(theme.Outline, theme.ButtonXS).OnClick(func() {
					k.stashCurrent()
					k.stashOpen.Set(false)
				})
			})
			ui.Show(func() bool { return len(k.stash.items.Get()) > 0 }, func() {
				ui.Button("清空").Style(theme.Ghost, theme.ButtonXS).OnClick(k.stash.clear)
			})
		})
		ui.Show(func() bool { return len(k.stash.items.Get()) == 0 }, func() {
			ui.Text(func() string {
				if k := keys.KeysOf(keys.ComposerStash); k != "" {
					return "暂无暂存草稿，按 " + keys.Label(k) + " 可随时暂存。"
				}
				return "暂无暂存草稿。"
			}).
				Style(s.Padding(16, 12), theme.TextXS, muted, s.TextAlign(s.Center))
		}, func() {
			ui.List(k.stash.items, func(x stashed) string { return x.ID }, func(x stashed, r ui.ListRow) {
				ui.Row().Style(stashRow, s.Dynamic(func() s.Attr {
					if r.Index() > 0 {
						return divided
					}
					return s.Attr{}
				})).Children(func() {
					ui.Box().Style(stashText).Role(ui.RoleButton).Label(x.Text).OnClick(func() {
						k.drafts.Update(k.scopeKey, func(d Draft) Draft {
							if strings.TrimSpace(d.Text) != "" {
								d.Text += "\n" + x.Text
							} else {
								d.Text = x.Text
							}
							return d
						})
						k.stash.remove(x.ID)
						k.stashOpen.Set(false)
						k.ed.Focus()
					}).Children(func() { ui.RichText(func() { delegationText(x.Text, 12) }).Style(s.MaxLines(2)) })
					ui.Button("").Label("删除暂存草稿").Style(stashDrop).OnClick(func() { k.stash.remove(x.ID) }).
						Children(func() { icon.Of(icon.Trash2, 12) })
				})
			}).Style(s.MaxHeight(224))
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start})
}
