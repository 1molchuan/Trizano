package usage

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// priceRow is a custom price being edited: a field for each part of it.
type priceRow struct {
	pattern, input, output, read, write *ui.Signal[string]
}

func (r *priceRow) editable() EditablePrice {
	return EditablePrice{r.pattern.Peek(), r.input.Peek(), r.output.Peek(), r.read.Peek(), r.write.Peek()}
}

// newPriceRow makes the row of a rule's prices as they read in its fields.
func newPriceRow(e EditablePrice) *priceRow {
	return &priceRow{ui.NewSignal(e.ModelPattern), ui.NewSignal(e.InputPerMillion), ui.NewSignal(e.OutputPerMillion), ui.NewSignal(e.CacheReadPerMillion), ui.NewSignal(e.CacheWritePerMillion)}
}

// startRow is a new rule's starting prices, as the web's add button gives
// them: input, output, cache read and cache write per million tokens.
var startRow = EditablePrice{InputPerMillion: "3", OutputPerMillion: "15", CacheReadPerMillion: "0.3", CacheWritePerMillion: "3.75"}

// The dialog, as the web's DialogPopup: on bg-white/48 (bg-black/28 dark), p-4,
// a quarter of the room left above it, max-w-2xl rounded-2xl; under sm a sheet
// stuck to the bottom, as wide as the window, rounded at the top.
var (
	scrim     = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	backdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(scrim), s.Align(s.Center))
	padded    = s.Padding(16)
	sheetRoom = s.Padding(48, 0, 0, 0)
	popup     = s.Of(s.Width(s.Fill), s.MinWidth(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	boxed     = s.Of(s.MaxWidth(672), s.MaxHeight(s.Percent(100)), s.Radius(theme.Radius2XL), s.BorderWidth(1))
	sheet     = s.Of(s.MaxHeight(s.Percent(86)), s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	grip      = s.Of(s.AlignSelf(s.Center), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// The header: p-6 with pb-3 above the panel, pe-12 pb-4 under sm; its
	// title text-xl semibold, leading-none.
	head      = s.Of(s.Gap(8))
	headWide  = s.Padding(24, 24, 12, 24)
	headSheet = s.Padding(24, 48, 16, 24)
	title     = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	explain   = s.Of(theme.TextSM, muted)
	// The panel's body scrolls: p-6 with pt-1 under the header.
	body = s.Of(s.Padding(4, 24, 24, 24), s.Gap(16))
	// The footer: border-t bg-muted/72 py-4 px-6, its buttons at the end;
	// under sm a column from the bottom, buttons min-h-11.
	foot      = s.Of(s.Gap(8), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	footWide  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	footSheet = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	touch     = s.Of(s.MinHeight(44), s.FontSize(16))
	// The close button: absolute end-2 top-2, a ghost icon button, size-11
	// under sm.
	closeBox = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Width(32), s.Height(32), s.Padding(0), s.Radius(theme.RadiusLG), s.BorderWidth(0))
	closeNar = s.Of(s.Width(44), s.Height(44))

	// The rules: a row is a grid of 1.6fr 1fr 1fr 1fr 1fr auto from sm, a
	// card of two columns under it.
	ruleWide = s.Of(s.Columns(s.Tracks(s.Fr(1.6), s.Fr(1), s.Fr(1), s.Fr(1), s.Fr(1), s.Fixed(28))), s.GapX(6), s.Align(s.Center))
	ruleNar  = s.Of(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(6), s.Padding(8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(theme.Muted.Alpha(0.2)))
	ruleHead = s.Of(s.Padding(0, 2), s.FontSize(11), muted)
	caption  = s.Of(s.FontSize(10), muted)
	// A price field: h-8 rounded-md border border-input bg-background px-2
	// text-xs, its border the ring's while focused.
	field = s.Of(s.Height(32), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background), theme.TextXS,
		s.Shadow(s.BoxShadow{}), s.Focused(s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{})))
	note = s.Of(s.Padding(10, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), theme.TextXS, muted)
	// The built-in prices: max-h-48 scrolls, text-[11px], a head under a line.
	builtin   = s.Of(s.MaxHeight(192), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card))
	builtHead = s.Of(theme.Text2XS, muted, s.Padding(6, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(theme.Card), s.Position(s.Sticky), s.Top(0), s.ZIndex(1))
	builtRow  = s.Of(theme.Text2XS, s.Padding(4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	// The model's name takes what the figures leave, which are as wide as the
	// widest, $18.75, needs.
	builtName = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 10), s.SingleLine(true))
	builtNum  = s.Of(s.Width(56), s.NoShrink(true), s.Padding(0, 8), s.TextAlign(s.End), s.SingleLine(true))
	builtLast = s.Of(s.Width(66), s.NoShrink(true), s.Padding(0, 10, 0, 8), s.TextAlign(s.End), s.SingleLine(true))
)

// pricingView is the dialog of the custom prices, which shows while
// p.pricing holds and loads the prices as it opens.
func (p *page) pricingView() {
	all := ui.NewSignalFunc[[]*hubv1.ModelPrice](nil, nil)
	rows := ui.NewSignalFunc[[]*priceRow](nil, nil)
	saving := ui.NewSignal(false)
	ui.Watch(p.pricing.Get, func(open, _ bool) {
		if !open {
			return
		}
		var res *hubv1.GetPricingResponse
		p.scope.Do(func(ctx context.Context) (err error) {
			res, err = p.act.Hub().Usage.GetPricing(ctx, &hubv1.GetPricingRequest{})
			return err
		}, func(err error) {
			if err != nil {
				toast.Show(p.c, toast.Toast{Title: "无法加载价格表", Description: toast.Message(err), Tone: toast.Error})
				return
			}
			all.Set(res.Prices)
			var custom []*priceRow
			for _, price := range res.Prices {
				if price.Custom {
					custom = append(custom, newPriceRow(EditablePrice{price.ModelPattern, Plain(price.InputPerMillion), Plain(price.OutputPerMillion), Plain(price.CacheReadPerMillion), Plain(price.CacheWritePerMillion)}))
				}
			}
			rows.Set(custom)
		})
	})
	save := func() {
		var edited []EditablePrice
		for _, r := range rows.Peek() {
			edited = append(edited, r.editable())
		}
		prices, invalid := CustomPrices(edited)
		if invalid != "" {
			toast.Show(p.c, toast.Toast{Title: "无法保存自定义价格", Description: "「" + invalid + "」的单价必须是不小于 0 的数字", Tone: toast.Error})
			return
		}
		saving.Set(true)
		p.scope.Do(func(ctx context.Context) error {
			_, err := p.act.Hub().Usage.SetPricing(ctx, &hubv1.SetPricingRequest{CustomPrices: prices})
			return err
		}, func(err error) {
			saving.Set(false)
			if err != nil {
				toast.Show(p.c, toast.Toast{Title: "无法保存自定义价格", Description: toast.Message(err), Tone: toast.Error})
				return
			}
			toast.Show(p.c, toast.Toast{Title: "已更新模型价格覆盖", Tone: toast.Success, Duration: 2500 * time.Millisecond})
			p.pricing.Set(false)
			p.reload()
		})
	}
	close := func() { p.pricing.Set(false) }
	ui.Show(p.pricing, func() {
		overlay.Cover()
		ui.Overlay(func() {
			ui.Column().Style(backdrop, either(p.sm, padded, sheetRoom)).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
				ui.Spacer()
				ui.Column().Style(popup, either(p.sm, boxed, sheet)).Label("模型单价配置").Children(func() {
					ui.Box().Style(grip).Hidden(p.sm)
					ui.Column().Style(head, either(p.sm, headWide, headSheet)).Children(func() {
						ui.Text("模型单价配置（USD / 1M Tokens）").Style(title)
						ui.Text("系统内置常见主流模型离线价格快照；新增自定义规则后将按子串最长匹配优先覆盖对应模型费用计算。").Style(explain)
					})
					ui.ScrollView().Style(s.MinHeight(0)).Children(func() {
						ui.Column().Style(body).Children(func() { p.rules(all, rows) })
					})
					ui.Row().Style(foot, either(p.sm, footWide, footSheet)).Children(func() {
						ui.Button("取消").Style(theme.Outline, either(p.sm, none, touch)).OnClick(close)
						ui.Button("").Label("保存覆盖").Style(theme.Primary, either(p.sm, none, touch)).Disabled(saving).OnClick(save).Children(func() {
							ui.Text(func() string {
								if saving.Get() {
									return "保存中…"
								}
								return "保存覆盖"
							})
						})
					})
					ui.Button("").Label("关闭").Style(theme.Ghost, closeBox, either(p.sm, none, closeNar)).OnClick(close).Children(func() {
						icon.Of(icon.X, 16).Style(s.Opacity(0.8))
					})
				})
				ui.Box().Style(s.Grow(3)).Hidden(not(p.sm))
			})
		})
	})
}

// rules is the dialog's body: the custom rules being edited, and the built-in
// prices for reference.
func (p *page) rules(all *ui.Signal[[]*hubv1.ModelPrice], rows *ui.Signal[[]*priceRow]) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("自定义覆盖规则").Style(theme.TextXS, s.FontWeight(s.Medium))
			ui.Button("").Label("新增规则").Style(theme.Outline, theme.ButtonXS, either(p.sm, none, tall)).OnClick(func() {
				rows.Update(func(r []*priceRow) []*priceRow { return append(append([]*priceRow(nil), r...), newPriceRow(startRow)) })
			}).Children(func() {
				icon.Of(icon.Plus, 14).Style(glyph, either(p.sm, none, glyphNar))
				ui.Text("新增规则")
			})
		})
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			ui.Text("当前使用内置价格快照。点击「新增规则」可覆盖任意模型单价（如中转站折后价或私有部署价格）。").Style(note)
		}, func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Box().Style(ruleWide, ruleHead).Hidden(not(p.sm)).Children(func() {
					for _, h := range []string{"模型前缀", "输入 ($/1M)", "输出 ($/1M)", "缓存读", "缓存写"} {
						ui.Text(h)
					}
					ui.Box()
				})
				ui.For(rows, func(r *priceRow) *priceRow { return r }, func(r *priceRow) { p.rule(r, rows) })
			})
		})
	})
	builtins := ui.NewMemoFunc(func() []*hubv1.ModelPrice {
		return slices.DeleteFunc(slices.Clone(all.Get()), func(m *hubv1.ModelPrice) bool { return m.Custom })
	}, slices.Equal[[]*hubv1.ModelPrice])
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text("内置价格快照参考").Style(theme.TextXS, s.FontWeight(s.Medium), muted)
		ui.ScrollView().Style(builtin).Children(func() {
			ui.Row().Style(builtHead).Children(func() {
				ui.Text("模型").Style(builtName)
				ui.Text("输入").Style(builtNum)
				ui.Text("输出").Style(builtNum)
				ui.Text("缓存读").Style(builtNum)
				ui.Text("缓存写").Style(builtLast)
			})
			ui.For(builtins, func(m *hubv1.ModelPrice) string { return m.ModelPattern }, func(m *hubv1.ModelPrice) {
				ui.Row().Style(builtRow).Children(func() {
					ui.Text(m.ModelPattern).Style(builtName)
					ui.Text("$"+Plain(m.InputPerMillion)).Style(builtNum, muted)
					ui.Text("$"+Plain(m.OutputPerMillion)).Style(builtNum, muted)
					ui.Text("$"+Plain(m.CacheReadPerMillion)).Style(builtNum, muted)
					ui.Text("$"+Plain(m.CacheWritePerMillion)).Style(builtLast, muted)
				})
			})
		})
	})
}

// rule is a custom rule's row: a field for its pattern and each price, and a
// button that deletes it.
func (p *page) rule(r *priceRow, rows *ui.Signal[[]*priceRow]) {
	span := func(n int) s.Attr {
		return s.Dynamic(func() s.Attr {
			if p.sm() {
				return s.ColumnSpan(1)
			}
			return s.ColumnSpan(n)
		})
	}
	input := func(caption, hint, placeholder string, v *ui.Signal[string], span s.Attr) {
		ui.Column().Style(s.Gap(2), span).Children(func() {
			ui.Text(caption).Style(s.FontSize(10), muted).Hidden(p.sm)
			ui.TextInput(v).Placeholder(placeholder).Label(hint).Tooltip(hint).Style(field)
		})
	}
	ui.Box().Style(either(p.sm, ruleWide, ruleNar)).Children(func() {
		input("模型前缀", "模型前缀，如 gpt-5", "模型前缀，如 gpt-5", r.pattern, span(2))
		input("输入 ($/1M)", "输入单价 ($/1M)", "输入", r.input, span(1))
		input("输出 ($/1M)", "输出单价 ($/1M)", "输出", r.output, span(1))
		input("缓存读 ($/1M)", "缓存读取单价 ($/1M)", "缓存读", r.read, span(1))
		input("缓存写 ($/1M)", "缓存写入单价 ($/1M)", "缓存写", r.write, span(1))
		ui.Row().Style(s.Justify(s.End), span(2)).Children(func() {
			ui.Button("").Label("删除规则").Style(theme.Ghost, theme.ButtonIconXS, either(p.sm, none, tallIcon)).OnClick(func() {
				rows.Set(removeRow(rows.Peek(), r))
			}).Children(func() {
				icon.Of(icon.Trash2, 14).Style(muted, either(p.sm, none, glyphNar))
			})
		})
	})
}

func removeRow(rows []*priceRow, r *priceRow) []*priceRow {
	out := make([]*priceRow, 0, len(rows))
	for _, o := range rows {
		if o != r {
			out = append(out, o)
		}
	}
	return out
}
