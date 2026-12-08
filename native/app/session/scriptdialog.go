package session

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// scriptRequest is the workspace whose scripts to edit, and whether to start
// with a row to fill in.
type scriptRequest struct {
	node      string
	workspace *nodev1.Workspace
	add       bool
}

// EditScripts opens the editing of a workspace's project scripts, with an
// empty row to fill in when add (ScriptDialog).
func EditScripts(c *ui.Context, node string, workspace *nodev1.Workspace, add bool) {
	hosts[c].script.Set(&scriptRequest{node, workspace, add})
}

// scriptRow is a script being edited; focus says its name takes the focus
// as it shows.
type scriptRow struct {
	id            string
	name, command *ui.Signal[string]
	icon          *ui.Signal[nodev1.ScriptIcon]
	focus         bool
}

func newRow(sc *nodev1.ProjectScript, focus bool) *scriptRow {
	return &scriptRow{id: sc.GetId(), name: ui.NewSignal(sc.GetName()), command: ui.NewSignal(sc.GetCommand()), icon: ui.NewSignal(sc.GetIcon()), focus: focus}
}

var (
	iconPick = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(64), s.Height(28), s.NoShrink(true), s.Padding(0, 8), s.Radius(theme.RadiusLG),
		s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background), s.Cursor(s.CursorPointer))
	smallField = s.Of(theme.Field, s.Height(28), s.Padding(0, 8))
	noScripts  = s.Of(s.Padding(16, 0), s.Align(s.Center), theme.TextSM, s.TextColor(s.Palette.TextMuted))
	manifests  = s.Of(s.Margin(8, 0, 0, 0), s.Gap(12), s.Padding(12, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	// The manifest's failure: rounded-lg border-destructive/30
	// bg-destructive/8 px-3 py-2 text-xs.
	manifestError = s.Of(s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.3)), s.Background(s.Palette.Danger.Alpha(0.08)), theme.TextXS, s.TextColor(s.Palette.Danger))
	manifestHint  = s.Of(s.Margin(4, 0, 0, 0), s.Padding(10, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// A read-only script: rounded-lg border-border/60 bg-muted/35 px-2.5
	// py-1.5 text-xs.
	readOnly = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Background(theme.Muted.Alpha(0.35)), theme.TextXS)
	extBadge = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(theme.Muted), s.FontSize(10), s.FixedLineHeight(14), s.TextColor(s.Palette.TextMuted))
	mono11   = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
)

func scriptDialog(h *host, r *scriptRequest) {
	close := func() { h.script.Set(nil) }
	entry := h.scripts.Watch(r.node, r.workspace.GetName())
	var start []*scriptRow
	for _, sc := range r.workspace.GetScripts() {
		start = append(start, newRow(sc, false))
	}
	if r.add {
		start = append(start, newRow(&nodev1.ProjectScript{}, true))
	}
	rows := ui.NewSignalFunc(start, nil)
	complete := func() bool {
		for _, row := range rows.Get() {
			if strings.TrimSpace(row.name.Get()) == "" || strings.TrimSpace(row.command.Get()) == "" {
				return false
			}
		}
		return true
	}
	save := func() {
		var list []*nodev1.ProjectScript
		for _, row := range rows.Peek() {
			list = append(list, &nodev1.ProjectScript{Id: row.id, Name: strings.TrimSpace(row.name.Peek()), Command: strings.TrimSpace(row.command.Peek()), Icon: row.icon.Peek()})
		}
		h.scope.Do(func(ctx context.Context) error {
			_, err := h.act.Node(r.node).Workspaces.UpdateWorkspace(ctx, &nodev1.UpdateWorkspaceRequest{Name: r.workspace.GetName(), Scripts: &nodev1.ProjectScripts{Scripts: list}})
			return err
		}, h.attempt("无法保存项目脚本", close))
	}
	of := func(source nodev1.ScriptSource) func() []*nodev1.ProjectScript {
		return func() []*nodev1.ProjectScript {
			var out []*nodev1.ProjectScript
			for _, sc := range entry().Scripts {
				if sc.GetSource() == source {
					out = append(out, sc)
				}
			}
			return out
		}
	}
	repo, node := of(nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY), of(nodev1.ScriptSource_SCRIPT_SOURCE_NODE)
	listed := func() bool { return entry().Error != "" || len(repo()) > 0 || len(node()) > 0 }

	dialog.Frame(h.c, dialog.Options{Label: "项目脚本", MaxWidth: 672, Close: close}, func(wide func() bool) {
		dialog.Header(wide, nil, "项目脚本", func() string { return r.workspace.GetTitle() + " 的常用命令，在终端窗格里一键运行。" })
		dialog.Panel(s.Gap(8), func() {
			ui.For(rows.Get, func(row *scriptRow) *scriptRow { return row }, func(row *scriptRow) {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("").Label("图标").Style(iconPick).PopoverMenuButton(func(m *ui.Menu) {
						for _, ic := range scripts.Order {
							m.Item(scripts.Titles[ic]).Checked(row.icon.Peek() == ic).Content(func(ui.MenuItemContent) {
								ui.Row().Style(s.Gap(8)).Children(func() {
									icon.Of(scripts.Icons[ic], 16)
									ui.Text(scripts.Titles[ic])
								})
							}).OnClick(func() { row.icon.Set(ic) })
						}
					}).Children(func() {
						ui.DynamicOn(row.icon.Get, func(ic nodev1.ScriptIcon) { icon.Of(scripts.Icons[ic], 16) })
						icon.Of(icon.ChevronDown, 14).Style(s.Opacity(0.6))
					})
					name := ui.TextInput(row.name).Placeholder("名称").Label("名称").Style(smallField, s.Width(128), s.NoShrink(true))
					if row.focus {
						name.AutoFocus()
					}
					ui.TextInput(row.command).Placeholder("命令，例如 pnpm dev").Label("命令").Style(smallField, s.Grow(1), s.MinWidth(0))
					ui.Button("").Label(func() string {
						if n := row.name.Get(); n != "" {
							return "删除 " + n
						}
						return "删除 脚本"
					}).Style(theme.Ghost, theme.ButtonIconXS).OnClick(func() {
						var next []*scriptRow
						for _, x := range rows.Peek() {
							if x != row {
								next = append(next, x)
							}
						}
						rows.Set(next)
					}).Children(func() { icon.Of(icon.Trash2, 16) })
				})
			})
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Column().Style(noScripts).Children(func() { ui.Text("还没有项目脚本。") }) })
			ui.Button("").Label("添加脚本").Style(theme.Ghost, theme.ButtonSM, s.AlignSelf(s.Start)).OnClick(func() {
				rows.Set(append(rows.Peek()[:len(rows.Peek()):len(rows.Peek())], newRow(&nodev1.ProjectScript{}, true)))
			}).Children(func() {
				icon.Of(icon.Plus, 16)
				ui.Text("添加脚本")
			})
			ui.Show(listed, func() {
				ui.Column().Style(manifests).Children(func() {
					ui.Show(func() bool { return entry().Error != "" }, func() {
						ui.Text(func() string { return "脚本清单读取失败：" + entry().Error }).Style(manifestError)
					})
					manifestGroup("仓库脚本（只读）", ".trizano/scripts.json", repo)
					manifestGroup("本机脚本（只读）", "节点根目录 scripts.json", node)
				})
			}, func() {
				ui.Text("也可以在工作区 .trizano/scripts.json 或节点根目录 scripts.json 中定义只读脚本。").Style(manifestHint)
			})
		})
		dialog.Footer(wide, dialog.Tall, nil, func(tall s.Attr) {
			ui.Button("取消").Style(theme.Ghost, tall).OnClick(close)
			ui.Button("保存").Style(theme.Primary, tall).Disabled(func() bool { return !complete() }).OnClick(save)
		})
	})
}

// manifestGroup is the read-only scripts of a manifest, while it has some
// (ManifestScriptGroup).
func manifestGroup(title, file string, list func() []*nodev1.ProjectScript) {
	ui.Column().Style(s.Gap(6)).Hidden(func() bool { return len(list()) == 0 }).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(8), theme.TextXS).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text.Alpha(0.85)))
			ui.Text(file).Style(mono11)
		})
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.For(list, func(sc *nodev1.ProjectScript) *nodev1.ProjectScript { return sc }, func(sc *nodev1.ProjectScript) {
				ui.Row().Style(readOnly).Children(func() {
					icon.Of(scripts.Icons[sc.GetIcon()], 14).Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(sc.GetName()).Style(s.NoShrink(true), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text.Alpha(0.9)))
					if len(sc.GetExtensions()) > 0 {
						ui.Text(strings.Join(sc.GetExtensions(), " ")).Style(extBadge)
					}
					ui.Text(sc.GetCommand()).Style(mono11, oneLine, s.Grow(1)).Tooltip(sc.GetCommand())
				})
			})
		})
	})
}
