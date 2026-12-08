package discussion

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// createRequest opens the dialog of a new mode on a tab ("agent" or
// "manual"), with the template the manual one starts from.
type createRequest struct{ tab, template string }

var (
	// The tabs: grid-cols-2 gap-1 rounded-lg border border-border/80
	// bg-muted/50 p-1 text-xs; a tab rounded-md px-2.5 py-1.5 medium, the
	// chosen one on the background with shadow-xs.
	tabs = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Muted.Alpha(0.5)), theme.TextXS)
	tab  = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(6, 10), s.Radius(theme.RadiusMD), s.BorderWidth(0),
		s.Background(s.Transparent), s.FontWeight(s.Medium), muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	tabOn = s.Of(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	// A labelled field: gap-1.5, its label text-xs medium.
	labelled = s.Of(s.Gap(6), s.Align(s.Stretch))
	fieldTag = s.Of(theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	// The description: a text area of four lines, rounded-lg border bg-background px-3 py-2 text-sm.
	describe = s.Of(s.Width(s.Fill), s.Height(100), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background), theme.TextSM,
		s.PlaceholderColor(s.Palette.TextMuted), s.Focused(s.BorderColor(s.Palette.Focus)))
)

// defaultModeID is the id a new mode takes: the template's with -custom, or
// my-mode, numbered from 2 while a mode has it.
func defaultModeID(template string, modes []*nodev1.DiscussionMode) string {
	base := "my-mode"
	if template != "" {
		base = template + "-custom"
	}
	id := base
	for n := 2; ; n++ {
		taken := false
		for _, m := range modes {
			taken = taken || m.GetId() == id
		}
		if !taken {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

// createDialog is the dialog that makes a mode of the workspace
// (DiscussionModeCreateDialog): an agent writes it in the IDE, or it is
// made from a template and opened there.
func (r *Room) createDialog(req *createRequest) {
	c := r.c
	close := func() { r.create.Set(nil) }
	valid := ui.Untrack(r.valid)
	hasManifest := false
	for _, info := range ui.Untrack(r.modes.Get) {
		hasManifest = hasManifest || info.GetSource() == "workspace"
	}
	tabNow := ui.NewSignal(req.tab)
	description := ui.NewSignal("")
	template := ui.NewSignal(req.template)
	title := ui.NewSignal("")
	id := ui.NewSignal(defaultModeID(req.template, valid))
	idTouched := false
	creating := ui.NewSignal(false)
	failure := ui.NewSignal("")

	options := []option{{"", "空白骨架"}}
	for _, m := range valid {
		options = append(options, option{m.GetId(), m.GetTitle()})
	}
	// The id follows the template while the person has not written one: what
	// it holds that this did not put there is written.
	given := id.Peek()
	ui.Watch(id.Get, func(v, _ string) {
		if v != given {
			idTouched = true
		}
	})
	chooseTemplate := bridge(template.Get, func(next string) {
		if !idTouched || id.Peek() == defaultModeID(template.Peek(), valid) {
			given = defaultModeID(next, valid)
			id.Set(given)
			idTouched = false
		}
		template.Set(next)
		failure.Set("")
	})
	node, ws := r.target()
	startWithAgent := func() {
		desc := strings.TrimSpace(description.Peek())
		if desc == "" {
			return
		}
		file := ""
		if hasManifest {
			file = ManifestPath
		}
		close()
		r.hooks.AuthorMode(node, ws, AuthorPrompt(desc), file)
	}
	createManually := func() {
		mid, name := strings.TrimSpace(id.Peek()), strings.TrimSpace(title.Peek())
		if mid == "" || name == "" || creating.Peek() {
			return
		}
		creating.Set(true)
		failure.Set("")
		var res *nodev1.CreateDiscussionModeResponse
		r.edit(func(err error) {
			creating.Set(false)
			failure.Set(toast.Message(err))
		}, func(ctx context.Context) ([]string, error) {
			var err error
			res, err = r.act.Node(node).Sessions.CreateDiscussionMode(ctx, &nodev1.CreateDiscussionModeRequest{Workspace: ws, From: template.Peek(), Id: mid, Title: name})
			return []string{res.GetManifestPath(), res.GetScriptPath()}, err
		}, func([]string) {
			creating.Set(false)
			r.Reload()
			close()
			r.hooks.EditMode(node, ws, res.GetScriptPath(), 0, res.GetId())
		})
	}

	dialog.Frame(c, dialog.Options{Label: "新建讨论模式", MaxWidth: 512, Close: close}, func(wide func() bool) {
		dialog.Header(wide, nil, "新建讨论模式", "")
		dialog.Panel(s.Gap(16), func() {
			ui.Row().Style(tabs).Children(func() {
				side := func(label string, ic *ui.SVG, name string) {
					b := ui.Button("").Label(label).Style(tab, s.When(func() bool { return tabNow.Get() == name }, tabOn)).OnClick(func() { tabNow.Set(name) })
					b.Children(func() {
						mark := icon.Of(ic, 14)
						if name == "agent" {
							mark.Style(s.TextColor(theme.Clay))
						}
						ui.Text(label)
					})
				}
				side("让智能体帮我写", icon.Sparkles, "agent")
				side("手动从模板创建", icon.FileCode, "manual")
			})
			ui.Show(func() bool { return tabNow.Get() == "agent" }, func() {
				ui.Column().Style(labelled).Children(func() {
					ui.Text("讨论流程描述").Style(fieldTag)
					ui.TextArea(description).Placeholder("描述你想要的讨论流程，例如：安全红蓝对抗、三轮方案评审…").Label("讨论流程描述输入").AutoFocus().Style(describe)
				})
			}, func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					ui.Column().Style(labelled).Children(func() {
						ui.Text("模板").Style(fieldTag)
						pick(chooseTemplate, options, func() string { return "模板选择" }, s.Height(36), s.Padding(0, 10), theme.TextSM, s.Radius(theme.RadiusLG), s.BorderColor(theme.Input), s.Background(s.Palette.Background))
					})
					ui.Column().Style(labelled).Children(func() {
						ui.Text("模式名称").Style(fieldTag)
						ui.TextInput(title).Placeholder("例如：安全红蓝对抗").OnSubmit(createManually).Label("模式名称输入").AutoFocus().Style(theme.Field)
					})
					ui.Column().Style(labelled).Children(func() {
						ui.Text("模式 ID").Style(fieldTag)
						ui.TextInput(id).Placeholder(defaultModeID(req.template, valid)).OnSubmit(createManually).Label("模式 ID 输入").Style(theme.Field, codeFont)
					})
					ui.Text("文件将写入当前仓库 .trizano/").Style(theme.TextXS, muted)
					ui.Show(func() bool { return failure.Get() != "" }, func() {
						ui.Text(failure.Get).Style(theme.TextXS, s.TextColor(s.Palette.Danger))
					})
				})
			})
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("取消").Style(theme.Ghost, tall).OnClick(close)
			ui.Show(func() bool { return tabNow.Get() == "agent" }, func() {
				ui.Button("打开 IDE 开始编写").Style(theme.Primary, tall).Disabled(func() bool { return strings.TrimSpace(description.Get()) == "" }).OnClick(startWithAgent)
			}, func() {
				ui.Button("").Label(func() string {
					if creating.Get() {
						return "正在创建…"
					}
					return "创建并在 IDE 中打开"
				}).Style(theme.Primary, tall).Disabled(func() bool {
					return creating.Get() || strings.TrimSpace(title.Get()) == "" || strings.TrimSpace(id.Get()) == ""
				}).OnClick(createManually).Children(func() {
					ui.Text(func() string {
						if creating.Get() {
							return "正在创建…"
						}
						return "创建并在 IDE 中打开"
					})
				})
			})
		})
	})
}
