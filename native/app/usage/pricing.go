package usage

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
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

var (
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
		dialog.Frame(p.c, dialog.Options{Label: "模型单价配置", MaxWidth: 672, Close: close}, func(wide func() bool) {
			dialog.Header(wide, nil, "模型单价配置（USD / 1M Tokens）", "系统内置常见主流模型离线价格快照；新增自定义规则后将按子串最长匹配优先覆盖对应模型费用计算。")
			dialog.Panel(s.Gap(16), func() { p.rules(all, rows) })
			dialog.Footer(wide, nil, func(tall s.Attr) {
				ui.Button("取消").Style(theme.Outline, tall).OnClick(close)
				ui.Button("").Label("保存覆盖").Style(theme.Primary, tall).Disabled(saving).OnClick(save).Children(func() {
					ui.Text(func() string {
						if saving.Get() {
							return "保存中…"
						}
						return "保存覆盖"
					})
				})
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
