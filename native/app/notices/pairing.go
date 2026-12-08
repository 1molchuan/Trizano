// Package notices has the window's small notices: the cards of what asks to
// be let in (web/src/components/PairingRequests.tsx), the "待更新" mark of a
// node (NodeUpdate.tsx) and the banner that offers the other entries while
// this one cannot be reached (EntryFallbackBanner.tsx).
package notices

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// sm is Tailwind's sm breakpoint: the web's buttons, badges and fields are
// bigger below it.
const sm = 640

// suppressed are the enrollments something shows inline, per window.
var suppressed = map[*state.App]*ui.Signal[[]string]{}

func hidden(m *state.App) *ui.Signal[[]string] {
	if suppressed[m] == nil {
		suppressed[m] = ui.NewSignalFunc[[]string](nil, nil)
	}
	return suppressed[m]
}

// Suppress stops the card of a node enrollment while something else shows it
// inline, as the form that adds a node does.
func Suppress(m *state.App, enrollment string) {
	h := hidden(m)
	h.Set(append(slices.Clone(h.Peek()), enrollment))
}

// Unsuppress shows the card of the enrollment again.
func Unsuppress(m *state.App, enrollment string) {
	h := hidden(m)
	if i := slices.Index(h.Peek(), enrollment); i >= 0 {
		h.Set(slices.Delete(slices.Clone(h.Peek()), i, i+1))
	}
}

var (
	// The stack: fixed top-4 right-4 (and the safe area), w-84 and at most
	// the window less 2rem, gap-2.
	stack = s.Of(s.Position(s.Absolute), s.Gap(8), s.Width(336))
	// A card: rounded-xl border bg-popover px-4 py-3 shadow-lg/5.
	card   = s.Of(s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), s.Padding(12, 16), theme.ShadowLG)
	nodeCd = s.BorderColor(s.Palette.Accent.Alpha(0.3))
	top    = s.Of(s.Align(s.Start), s.Gap(12))
	body   = s.Of(s.Grow(1), s.MinWidth(0))
	// A line of the body: items-center gap-1.5 for the title's, then the text-xs
	// lines under it.
	titleRow = s.Of(s.Gap(6))
	oneLine  = s.Of(s.SingleLine(true), s.MinWidth(0))
	title    = s.Of(theme.TextSM, s.FontWeight(s.Medium))
	about    = s.Of(s.Margin(2, 0, 0, 0), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	hostLine = s.Of(about, theme.Mono)
	// The code: mt-1.5 font-mono text-lg font-semibold tracking-[0.3em].
	codeLine = s.Of(s.Margin(6, 0, 0, 0), theme.Mono, theme.TextLG, s.FontWeight(s.Semibold), s.LetterSpacing(5.4))
	// The field: mt-2 h-8 font-mono tracking-[0.25em], which its placeholder
	// keeps too (the web's placeholder:tracking-normal sits on the wrapper).
	field = s.Of(theme.Field, theme.Mono, s.Margin(8, 0, 0, 0), s.Width(s.Fill), s.LetterSpacing(3.5))
	// The note: mt-1.5 text-[11px] at 80%, on the 20 the card's text-sm leaves it.
	note    = s.Of(s.Margin(6, 0, 0, 0), theme.Text2XS, s.FixedLineHeight(20), s.TextColor(s.Palette.TextMuted.Alpha(0.8)))
	actions = s.Of(s.Justify(s.End), s.Gap(8), s.Margin(8, 0, 0, 0))
	none    = s.Of()
	// Below sm: text-base, buttons h-8, badges h-5.5 with text-sm, the field
	// at tracking 0.25em of 16.
	bigButton = s.Of(s.Height(32), s.FontSize(16), s.FixedLineHeight(24))
	bigBadge  = s.Of(s.Height(22), s.MinWidth(22), theme.TextSM)
	bigField  = s.Of(s.FontSize(16), s.FixedLineHeight(24), s.LetterSpacing(4))
)

// Requests shows the cards of the devices and nodes that ask to be let in,
// at the window's top right, for the owner to approve after comparing codes.
// Call it once in the window's view.
func Requests(m *state.App, act state.Actions) {
	c := ui.Current()
	hide := hidden(m)
	ui.OnCleanup(func() { delete(suppressed, m) })
	pairings := ui.NewMemoFunc(func() []string {
		return idsOf(m.Pairings.Get(), (*hubv1.Pairing).GetPairing)
	}, slices.Equal)
	enrollments := ui.NewMemoFunc(func() []string {
		ids := idsOf(m.NodeEnrollments.Get(), (*hubv1.NodeEnrollment).GetEnrollment)
		return slices.DeleteFunc(ids, func(id string) bool { return slices.Contains(hide.Get(), id) })
	}, slices.Equal)
	ui.Column().Style(stack, s.Top(func() s.Length { return s.Px(16 + c.SafeArea().Get().Top) }),
		s.Right(func() s.Length { return s.Px(16 + c.SafeArea().Get().Right) }),
		s.MaxWidth(func() s.Length { return s.Px(c.Size().Get().Width - 32) })).Hidden(func() bool { return len(pairings.Get())+len(enrollments.Get()) == 0 }).Children(func() {
		ui.For(pairings, func(id string) string { return id }, func(id string) { pairingCard(m, act, id) })
		ui.For(enrollments, func(id string) string { return id }, func(id string) { enrollmentCard(m, act, id) })
	})
}

func idsOf[T any](list []T, id func(T) string) []string {
	ids := make([]string, len(list))
	for i, x := range list {
		ids[i] = id(x)
	}
	return ids
}

// pick chooses the style by the width of the window.
func pick(c *ui.Context, w, n s.Attr) func() s.Attr {
	return func() s.Attr {
		if c.Size().Get().Width >= sm {
			return w
		}
		return n
	}
}

// decide is one decision of a card at a time: busy while it runs, a second
// press ignored meanwhile, its request ended with the card, and its failure
// toasted with the title.
func decide(c *ui.Context, scope state.Scope, busy *ui.Signal[bool], failure string, call func(ctx context.Context) error) {
	if busy.Peek() {
		return
	}
	busy.Set(true)
	scope.Do(call, func(err error) {
		busy.Set(false)
		if err != nil {
			toast.Show(c, toast.Toast{Title: failure, Description: toast.Message(err), Tone: toast.Error})
		}
	})
}

// button is a card's button: size sm, bigger below sm.
func button(c *ui.Context, label func() string, look s.Attr, busy func() bool, click func()) {
	ui.Button(label).Style(look, theme.ButtonSM, s.Dynamic(pick(c, none, bigButton))).Disabled(busy).OnClick(click)
}

func badge(c *ui.Context, look s.Attr, text string) {
	ui.Box().Style(theme.Badge, look, s.Dynamic(pick(c, none, bigBadge))).Children(func() { ui.Text(text) })
}

func pairingCard(m *state.App, act state.Actions, id string) {
	c := ui.Current()
	scope := act.Scope()
	busy := ui.NewSignal(false)
	cur := func() *hubv1.Pairing {
		i := slices.IndexFunc(m.Pairings.Get(), func(p *hubv1.Pairing) bool { return p.GetPairing() == id })
		if i < 0 {
			return nil
		}
		return m.Pairings.Get()[i]
	}
	first := cur()
	ic := icon.Smartphone
	switch {
	case first.GetKind() == hubv1.DeviceKind_DEVICE_KIND_PASSKEY:
		ic = icon.KeyRound
	case strings.Contains(first.GetTitle(), "桌面") || strings.Contains(first.GetTitle(), "Desktop"):
		ic = icon.Laptop
	}
	run := func(approve bool) {
		failure := "无法拒绝"
		if approve {
			failure = "无法批准"
		}
		decide(c, scope, busy, failure, func(ctx context.Context) error {
			_, err := act.Hub().Devices.DecidePairing(ctx, &hubv1.DecidePairingRequest{Pairing: id, Approve: approve})
			return err
		})
	}
	ui.Column().Style(card).Role(ui.RoleAlert).Label(func() string { return cur().GetTitle() + " 请求登录" }).Children(func() {
		ui.Row().Style(top).Children(func() {
			icon.Of(ic, 16).Style(s.AlignSelf(s.Start), s.Margin(2, 0, 0, 0), s.TextColor(s.Palette.TextMuted))
			ui.Column().Style(body).Children(func() {
				ui.Row().Style(titleRow).Children(func() {
					badge(c, theme.BadgeOutline, "设备")
					ui.Text(func() string { return "「" + cur().GetTitle() + "」请求登录" }).Style(title, oneLine)
				})
				ui.Text(func() string { return "来自 " + cur().GetRemoteAddr() + "，确认对方屏幕上的验证码一致" }).Style(about)
				ui.Text(func() string { return cur().GetCode() }).Style(codeLine)
			})
		})
		ui.Row().Style(actions).Children(func() {
			button(c, func() string { return "拒绝" }, theme.Ghost, busy.Get, func() { run(false) })
			button(c, func() string {
				if cur().GetProven() {
					return "批准"
				}
				return "等待对方验证…"
			}, theme.Primary, func() bool { return busy.Get() || !cur().GetProven() }, func() { run(true) })
		})
	})
}

func enrollmentCard(m *state.App, act state.Actions, id string) {
	c := ui.Current()
	scope := act.Scope()
	busy := ui.NewSignal(false)
	code := ui.NewSignal("")
	cur := func() *hubv1.NodeEnrollment {
		i := slices.IndexFunc(m.NodeEnrollments.Get(), func(e *hubv1.NodeEnrollment) bool { return e.GetEnrollment() == id })
		if i < 0 {
			return nil
		}
		return m.NodeEnrollments.Get()[i]
	}
	entry := func() bool { return cur().GetRole() == hubv1.EnrollmentRole_ENROLLMENT_ROLE_ENTRY }
	// What a role says, the entry's and the node's.
	say := func(forEntry, forNode string) func() string {
		return func() string {
			if entry() {
				return forEntry
			}
			return forNode
		}
	}
	canApprove := func() bool { return cur().GetProven() && len(code.Get()) == 6 }
	run := func(approve bool) {
		failure := say("入口", "节点")()
		if approve {
			failure = "无法批准" + failure
		} else {
			failure = "无法拒绝" + failure
		}
		decide(c, scope, busy, failure, func(ctx context.Context) error {
			req := &hubv1.DecideNodeEnrollmentRequest{Enrollment: id, Approve: approve}
			if approve {
				req.Code = code.Peek()
			}
			_, err := act.Hub().Nodes.DecideNodeEnrollment(ctx, req)
			return err
		})
	}
	// Digits only, six at most.
	ui.Watch(code.Get, func(v, _ string) {
		keep := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, v)
		if len(keep) > 6 {
			keep = keep[:6]
		}
		if keep != v {
			code.Set(keep)
		}
	})
	meta := func() *hubv1.NodeIdentityMetadata { return cur().GetMetadata() }
	host := func() string {
		var parts []string
		user, name := meta().GetUser(), meta().GetHostname()
		os, arch := meta().GetOs(), meta().GetArch()
		switch {
		case user != "" && name != "":
			parts = append(parts, user+"@"+name)
		case name != "" || user != "":
			parts = append(parts, name+user)
		}
		switch {
		case os != "" && arch != "":
			parts = append(parts, os+"/"+arch)
		case os != "" || arch != "":
			parts = append(parts, os+arch)
		}
		return strings.Join(parts, " · ")
	}
	ui.Column().Style(card, nodeCd).Role(ui.RoleAlert).Label(func() string {
		return cur().GetTitle() + say(" 请求作为入口加入", " 请求注册为节点")()
	}).Children(func() {
		ui.Row().Style(top).Children(func() {
			icon.Of(icon.Server, 16).Style(s.AlignSelf(s.Start), s.Margin(2, 0, 0, 0), s.TextColor(s.Palette.Accent))
			ui.Column().Style(body).Children(func() {
				ui.Row().Style(titleRow).Children(func() {
					badge(c, theme.BadgeSecondary, say("入口", "节点")())
					ui.Text(func() string {
						if entry() {
							return "「" + cur().GetTitle() + "」请求作为入口加入"
						}
						return "「" + cur().GetTitle() + "」请求接入"
					}).Style(title, oneLine)
				})
				ui.Text(host).Style(hostLine).Hidden(func() bool { return host() == "" })
				ui.Text(func() string {
					addr := cur().GetRemoteAddr()
					if addr == "" {
						addr = "未知地址"
					}
					if f := cur().GetKeyFingerprint(); f != "" {
						return "来自 " + addr + " · " + f
					}
					return "来自 " + addr
				}).Style(about)
				ui.TextInput(code).Placeholder(say("输入新入口的 6 位验证码", "输入节点终端 6 位验证码")).OnSubmit(func() {
					if canApprove() && !busy.Peek() {
						run(true)
					}
				}).Label(say("新入口 6 位验证码", "节点 6 位验证码")).Style(field, s.Dynamic(pick(c, none, bigField))).Disabled(func() bool { return busy.Get() || !cur().GetProven() })
				ui.Text(say("批准后，这台入口也能签名册（批准或移除设备、节点和入口），请确认是你自己的机器。", "批准后，该节点可经跨节点委派编排其他节点。")).Style(note)
			})
		})
		ui.Row().Style(actions).Children(func() {
			button(c, func() string { return "拒绝" }, theme.Ghost, busy.Get, func() { run(false) })
			button(c, func() string {
				switch {
				case cur().GetProven():
					return "允许接入"
				case entry():
					return "等待对方验证…"
				}
				return "等待节点验证…"
			}, theme.Primary, func() bool { return busy.Get() || !canApprove() }, func() { run(true) })
		})
	})
}
