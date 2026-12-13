package settingsui

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	mygo "github.com/egoist/mygo/ui/editor"

	code "github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

var samples = map[string]string{
	"java": `// 订单总额
class Order {
    String label(int count) {
        return "Total: " + count * 12;
    }
}`,
	"go": `// 订单总额
func total(order Order) string {
    amount := order.Count * 12
    return fmt.Sprintf("Total: %d", amount)
}`,
	"ts": `// 订单总额
type Order = { count: number };
function total(order: Order): string {
  const amount = order.count * 12;
  return "Total: " + amount;
}`,
	"json": `{
  "item": "Coffee",
  "count": 2,
  "price": 12,
  "paid": true
}`,
	"md": "# 今日订单\n\n**咖啡** × 2，单价 `12` 元。\n\n[查看详情](./order.json)",
	"diff": `--- a/order.go
+++ b/order.go
@@ -1,3 +1,3 @@
 func total(count int) int {
-    return count * 10
+    return count * 12
 }`,
}

func (p *page) codeColors() {
	p.foldSection(foldSection{id: "ide-code-colors", title: "代码配色", desc: "语法高亮、编辑器颜色和实时预览", rows: []string{"editor-color-scheme"}, body: func() {
		colors := p.set.CodeColors
		scheme := bridge(func() string { return colors().Scheme }, func(v string) { p.set.SetColor(settings.SchemeKey, v) })
		p.row(row{id: "editor-color-scheme", title: "配色预设", desc: func() string { return colors().Notice }, control: func() {
			segmented(scheme, choices(settings.ColorSchemes, "默认", "柔和", "素色"), "配色预设")
		}})
		keys := slices.Concat(settings.TokenKeys, settings.WorkbenchKeys)
		key := ui.NewSignal(keys[0])
		palette := ui.NewMemo(func() *mygo.Theme { return code.CodeTheme(p.set, "") })
		p.row(row{id: "editor-color-item", title: "自定义颜色", control: func() {
			selectOf(p.shell, key, choices(keys, "注释", "字符串", "关键字", "数字", "类型", "函数", "变量", "属性", "背景", "前景", "当前行", "选区", "行号",
				"光标", "当前行号", "非活动选区", "查找匹配", "缩进线", "当前缩进线", "错误", "警告", "信息"), "配色项")
		}, under: func() {
			p.color("代码颜色", func() string { return colors().Rules[key.Get()].Foreground }, func() string {
				c := p.c.Theme().Resolve(theme.CodeColor(palette.Get(), key.Get()))
				return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
			}, nil, func(hex string) { p.set.SetColor(key.Peek(), hex) })
		}})
		lang := ui.NewSignal("java")
		p.row(row{id: "editor-color-preview", title: "实时预览", control: func() {
			selectOf(p.shell, lang, choices([]string{"java", "go", "ts", "json", "md", "diff"}, "Java", "Go", "TS", "JSON", "Markdown", "Diff"), "示例语言")
		}, under: func() {
			ui.Box().Style(s.Height(184), s.Overflow(s.Clip), s.Radius(theme.RadiusLG)).Children(func() {
				ui.DynamicOn(lang.Get, func(ext string) {
					code.ColorPreview("sample."+ext, samples[ext])
				})
			})
		}})
	}})
}
