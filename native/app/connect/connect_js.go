package connect

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The sizes are those of the web client's Tailwind classes (SignIn.tsx, the
// Connecting screen of main.tsx, and components/ui), at 4 DIPs a step.
var (
	// main: centered, p-4, gap-3 between the lines of the screens without a card.
	page = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16),
		s.Overflow(s.Scroll), s.Background(s.Palette.Background), theme.Body)
	// Card: max-w-sm rounded-2xl border bg-card.
	card = s.Of(s.Width(s.Fill), s.MaxWidth(384), s.NoShrink(true), s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	// CardHeader: p-6, pb-4 above the panel, gap-1.5.
	header = s.Of(s.Padding(24, 24, 16, 24), s.Gap(6))
	// The brand above the title: mb-2 gap-2, the logo size-6.
	brand     = s.Of(s.Gap(8), s.Margin(0, 0, 8, 0))
	brandLogo = s.Of(s.Width(24), s.Height(24))
	// text-sm font-semibold tracking-tight (-0.025em).
	brandName = s.Of(theme.TextSM, s.FontWeight(s.Semibold), s.LetterSpacing(-0.35))
	// CardTitle: text-lg font-semibold.
	title = s.Of(s.FontSize(18), s.FixedLineHeight(18), s.FontWeight(s.Semibold))
	// CardPanel: px-6, gap-3; CardFooter: p-6 pt-4, the buttons stretched, gap-2.
	panel  = s.Of(s.Padding(0, 24), s.Gap(12))
	footer = s.Of(s.Padding(16, 24, 24, 24), s.Gap(8))
	// Alert warning: rounded-xl border px-3.5 py-3, border-warning/32 bg-warning/4.
	warning = s.Of(s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.32)), s.Background(s.Palette.Warning.Alpha(0.04)),
		s.Padding(12, 14), theme.TextSM, muted)
	// The footer's buttons: the default size, stretched.
	primary = s.Of(theme.Primary, s.Width(s.Fill))
	outline = s.Of(theme.Outline, s.Width(s.Fill))
	ghost   = s.Of(theme.Ghost, s.Width(s.Fill))
	text    = theme.TextSM
	small   = s.Of(theme.TextXS, muted)
)

// View is the browser build's sign-in screen, as the web client's: it asks
// the hub at the page's origin whether the browser is signed in, as it is
// after signing in on the web client, and else signs it in with a passkey
// or pairs it. It calls done with the hub once the browser is in.
func View(done func(*client.Hub)) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	// signedOut is set once the hub said the browser is not signed in, and
	// unreachable to why it could not be asked.
	signedOut := ui.NewSignal(false)
	unreachable := ui.NewSignal("")
	check := func() {
		go func() {
			in, err := client.SignedIn(ctx)
			c.Post(func() {
				switch {
				case ctx.Err() != nil: // the view went
				case err != nil:
					unreachable.Set(err.Error())
				case in:
					done(client.Origin())
				default:
					signedOut.Set(true)
				}
			})
		}()
	}
	check()
	ui.Column().Style(page).Children(func() {
		ui.Show(signedOut, func() { signIn(ctx, done) }, func() {
			ui.Show(func() bool { return unreachable.Get() != "" }, func() {
				ui.Textf("无法连接 hub：%s", unreachable).Style(text)
				ui.Button("重试").Style(theme.Outline).OnClick(func() {
					unreachable.Set("")
					check()
				})
			}, connecting)
		})
	})
}

// connecting is the screen while the sign-in is checked.
func connecting() {
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Image(icon.Logo).Style(s.Width(28), s.Height(28))
		ui.Text("Trizano").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.LetterSpacing(-0.4))
	})
	ui.Row().Style(s.Gap(8)).Children(func() {
		icon.Spinner(14, "正在连接")
		ui.Text("正在连接…").Style(small)
	})
}

// stage is a step of signing in.
type stage int

const (
	// choosing between signing in and pairing.
	choosing stage = iota
	// naming the device for the pairing.
	naming
	// pairing, while the owner is to approve the code.
	pairing
	// ended, the pairing denied or expired.
	ended
)

type step struct {
	stage stage
	// code is the pairing's, and proven whether its passkey checked.
	code   string
	proven bool
	// message says how the pairing ended.
	message string
}

// signIn is the card that signs the browser in with a passkey, or pairs it.
func signIn(ctx context.Context, done func(*client.Hub)) {
	c := ui.Current()
	blocker := client.PasskeyBlocker()
	st := ui.NewSignal(step{})
	name := ui.NewSignal(client.DeviceTitle())
	busy := ui.NewSignal(false)
	// stop cancels the pairing going on.
	stop := func() {}
	login := func() {
		busy.Set(true)
		go func() {
			err := client.PasskeyLogin(ctx)
			c.Post(func() {
				switch {
				case ctx.Err() != nil:
				case err != nil:
					busy.Set(false)
					c.AddToast(ui.Toast{Title: "登录失败", Description: err.Error(), Type: "error"})
				default:
					done(client.Origin())
				}
			})
		}()
	}
	pair := func() {
		var pctx context.Context
		pctx, stop = context.WithCancel(ctx)
		busy.Set(true)
		title := strings.TrimSpace(name.Peek())
		go func() {
			state, err := client.PasskeyPair(pctx, title, func(code string, proven bool) {
				c.Post(func() {
					if pctx.Err() == nil {
						st.Set(step{stage: pairing, code: code, proven: proven})
					}
				})
			})
			c.Post(func() {
				switch {
				case pctx.Err() != nil: // cancelled by what reset the step
					return
				case err != nil:
					c.AddToast(ui.Toast{Title: "配对失败", Description: err.Error()})
					st.Set(step{stage: naming})
				case state == hubv1.PairingState_PAIRING_STATE_APPROVED:
					done(client.Origin())
					return
				case state == hubv1.PairingState_PAIRING_STATE_DENIED:
					st.Set(step{stage: ended, message: "这次配对被拒绝了。"})
				default:
					st.Set(step{stage: ended, message: "配对已过期，请重新开始。"})
				}
				busy.Set(false)
			})
		}()
	}
	back := func() {
		stop()
		st.Set(step{stage: choosing})
		busy.Set(false)
	}
	is := func(k stage) func() bool { return func() bool { return st.Get().stage == k } }

	ui.Column().Style(card).Children(func() {
		ui.Column().Style(header).Children(func() {
			ui.Row().Style(brand).Children(func() {
				ui.Image(icon.Logo).Style(brandLogo)
				ui.Text("Trizano").Style(brandName)
			})
			ui.Text(func() string {
				switch st.Get().stage {
				case pairing:
					return "等待批准"
				case naming:
					return "配对这台设备"
				}
				return "登录"
			}).Style(title)
			ui.Text(func() string {
				switch st.Get().stage {
				case pairing:
					return "让已登录的设备或 hub 的主人核对下面的验证码。"
				case naming:
					return "这台设备会创建一个只属于这个 hub 的 passkey，主人批准后就能登录。"
				}
				return "用这台设备上的 passkey 登录；第一次使用请先配对。"
			}).Style(text, s.TextColor(s.Palette.TextMuted))
		})
		ui.Column().Style(panel).Children(func() {
			if blocker != "" {
				ui.Text(blocker).Style(warning)
			}
			ui.Show(is(naming), func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("设备名称，主人审批时会看到").Style(small)
					ui.TextInput(name).Style(theme.Field).Label("设备名称")
				})
			})
			ui.Show(is(pairing), func() { code(st) })
			ui.Show(is(ended), func() { ui.Text(func() string { return st.Get().message }).Style(text) })
		})
		ui.Column().Style(footer).Children(func() {
			ui.DynamicOn(func() stage { return st.Get().stage }, func(k stage) {
				switch k {
				case choosing:
					ui.PrimaryButton("").Label("用 passkey 登录").Style(primary).Disabled(func() bool { return busy.Get() || blocker != "" }).OnClick(login).Children(func() {
						ui.Show(busy, func() { icon.Spinner(16, "登录中") }, func() { icon.Of(icon.KeyRound, 16) })
						ui.Text("用 passkey 登录")
					})
					ui.Button("").Label("配对这台设备").Style(outline).Disabled(blocker != "").OnClick(func() { st.Set(step{stage: naming}) }).Children(func() {
						icon.Of(icon.Laptop, 16)
						ui.Text("配对这台设备")
					})
				case naming:
					ui.PrimaryButton("").Label("创建 passkey 并请求批准").Style(primary).
						Disabled(func() bool { return busy.Get() || strings.TrimSpace(name.Get()) == "" }).OnClick(pair).Children(func() {
						icon.Of(icon.KeyRound, 16)
						ui.Text("创建 passkey 并请求批准")
					})
					ui.Button("返回").Style(ghost).OnClick(back)
				case pairing:
					ui.Button("取消").Style(ghost).OnClick(back)
				case ended:
					ui.PrimaryButton("重新配对").Style(primary).OnClick(func() { st.Set(step{stage: naming}) })
				}
			})
		})
	})
}

// code shows the pairing's code, what it waits for, and how to approve it.
func code(st *ui.Signal[step]) {
	pairingCode(func() string { return st.Get().code }, func() string {
		if st.Get().proven {
			return "等待主人批准…"
		}
		return "请在浏览器弹窗里创建 passkey…"
	})
}
