package ide

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// repoScriptsPath is the workspace's own scripts.
const repoScriptsPath = ".trizano/scripts.json"

// repoScriptsTemplate is what creating the workspace's scripts writes: two
// examples to start from.
var repoScriptsTemplate = func() string {
	type script struct {
		ID         string   `json:"id"`
		Name       string   `json:"name"`
		Command    string   `json:"command"`
		Extensions []string `json:"extensions"`
		Icon       string   `json:"icon"`
	}
	out, _ := json.MarshalIndent(map[string][]script{"scripts": {
		{"run-python", "运行 Python", "python3 ${file}", []string{".py"}, "play"},
		{"go-test", "测试当前包", "cd ${fileDirname} && go test ./...", []string{".go"}, "test"},
	}}, "", "  ")
	return string(out) + "\n"
}()

var (
	// A group: a line above all but the first; its header h-7, the content
	// px-2 pt-0.5 pb-2.
	groupBox   = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	groupTitle = s.Of(bare, s.Grow(1), s.MinWidth(0), s.Height(28), s.Gap(4), s.Padding(0, 0, 0, 8), s.FontWeight(s.Semibold), s.FontSize(11), s.FixedLineHeight(16), muted,
		s.Hover(s.TextColor(s.Palette.Text)))
	countChip = s.Of(s.NoShrink(true), s.Padding(0, 6), s.Radius(999), s.Background(theme.Muted), s.FontSize(10), s.FixedLineHeight(14), s.FontWeight(s.Regular), muted, s.FontFeatures("tnum"))
	// A script's row: gap-2 rounded px-2 py-1.5.
	scriptRow = s.Of(bare, s.Align(s.Start), s.Width(s.Fill), s.Gap(8), s.Padding(6, 8), s.Radius(theme.RadiusSM), s.TextAlign(s.Start), hoverable)
	mono11    = s.Of(theme.Mono, s.FontSize(11), s.FixedLineHeight(16), muted)
	// The scripts' error: mx-3 mb-2 rounded-md border bg-destructive/8 px-2.5
	// py-2 text-xs.
	failBox  = s.Of(s.Margin(0, 12, 8, 12), s.Padding(8, 10), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.3)), s.Background(s.Palette.Danger.Alpha(0.08)), theme.TextXS, s.TextColor(s.Palette.Danger), s.Gap(6))
	makeBtn  = s.Of(bare, s.Height(24), s.Gap(6), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background), theme.TextXS, hoverable)
	scriptIn = s.Of(s.Padding(6, 8), theme.TextXS, muted, s.Gap(8))
)

// group is a collapsible group of the extensions view (ExtensionSection).
func group(title string, count func() int, actions func(), body func()) {
	open := ui.NewSignal(true)
	ui.Column().Style(groupBox).Children(func() {
		ui.Row().Style(row, s.Height(28), s.Gap(2), s.Padding(0, 8, 0, 0)).Children(func() {
			ui.ButtonBase().Label(title).Checked(open.Get).Style(groupTitle).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				ui.Show(open.Get, func() { icon.Of(icon.ChevronDown, 14).Style(s.NoShrink(true)) }, func() { icon.Of(icon.ChevronRight, 14).Style(s.NoShrink(true)) })
				ui.Text(title).Style(oneLine)
				ui.Show(func() bool { return count() > 0 }, func() { ui.Text(func() string { return strconv.Itoa(count()) }).Style(countChip) })
			})
			if actions != nil {
				actions()
			}
		})
		ui.Show(open.Get, func() { ui.Column().Style(s.Padding(2, 8, 8, 8)).Children(body) })
	})
}

// extensions is the workspace's scripts, which a click runs: its own and the
// node's (ExtensionsView).
func (b *bench) extensions() {
	entry := scripts.Of(b.m).Watch(b.node, b.wsName)
	source := func(src nodev1.ScriptSource) func() []*nodev1.ProjectScript {
		return func() []*nodev1.ProjectScript {
			var out []*nodev1.ProjectScript
			for _, sc := range entry().Scripts {
				if sc.GetSource() == src {
					out = append(out, sc)
				}
			}
			return out
		}
	}
	repo, node := ui.NewMemoFunc(source(nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY), slices.Equal), ui.NewMemoFunc(source(nodev1.ScriptSource_SCRIPT_SOURCE_NODE), slices.Equal)
	run := func(sc *nodev1.ProjectScript) {
		active := b.openFile()
		if len(sc.GetExtensions()) > 0 && active != "" && !filespane.IsExternal(active) && len(filespane.ScriptsForFile([]*nodev1.ProjectScript{sc}, active)) > 0 {
			b.lay.Panel.Set(true)
			b.part.RunScript(sc, active)
			return
		}
		b.lay.Panel.Set(true)
		scripts.Of(b.m).Run(b.rpc, b.node, b.wsName, sc, func(t string) { b.ps.SetTerminal(b.wsKey, t) })
	}
	viewHeader("扩展", func() { viewButton(icon.RefreshCw, "刷新", func() { scripts.Of(b.m).Reload(b.node, b.wsName) }) })
	scroll := ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).DragAxis(s.Vertical)
	scroll.Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return entry().Error != "" }, func() {
				ui.Column().Style(failBox).Children(func() {
					ui.Text(func() string { return "脚本清单读取失败：" + entry().Error })
					ui.ButtonBase().Label("打开 "+repoScriptsPath).Style(bare, s.FontWeight(s.Medium), s.Underline(true), s.Hover(s.Opacity(0.8))).OnClick(b.openRepoScripts).Children(func() {
						ui.Text("打开 " + repoScriptsPath)
					})
				})
			})
			group("工作区脚本", func() int { return len(repo.Get()) }, func() {
				label := func() string {
					if len(repo.Get()) > 0 {
						return "打开 " + repoScriptsPath
					}
					return "创建 " + repoScriptsPath
				}
				viewButton(icon.FilePlus, "", b.openRepoScripts).Label(label).Tooltip(label)
			}, func() {
				ui.Show(func() bool { return len(repo.Get()) > 0 }, func() { scriptList(repo, run) }, func() {
					ui.Column().Style(scriptIn, s.Align(s.Start)).Children(func() {
						ui.Text("尚未在 " + repoScriptsPath + " 中定义工作区脚本。")
						ui.ButtonBase().Label("创建 " + repoScriptsPath).Style(makeBtn).OnClick(b.openRepoScripts).Children(func() {
							icon.Of(icon.FilePlus, 14)
							ui.Text("创建 " + repoScriptsPath)
						})
					})
				})
			})
			group("本机脚本", func() int { return len(node.Get()) }, nil, func() {
				ui.Show(func() bool { return len(node.Get()) > 0 }, func() { scriptList(node, run) }, func() {
					ui.Text("在节点根目录的 scripts.json 中定义，对该节点的所有工作区生效。").Style(scriptIn)
				})
			})
		})
	})
}

// scriptList is a group's scripts: the name, the extensions it takes and the
// command, which a click runs.
func scriptList(list *ui.Memo[[]*nodev1.ProjectScript], run func(*nodev1.ProjectScript)) {
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Dynamic(func() {
			for _, sc := range list.Get() {
				ui.Row().Group().Style(s.Width(s.Fill)).Children(func() {
					ui.ButtonBase().Label(sc.GetName()).Tooltip(sc.GetCommand()).Style(scriptRow).OnClick(func() { run(sc) }).Children(func() {
						icon.Of(scripts.Icons[sc.GetIcon()], 14).Style(muted, s.NoShrink(true), s.Margin(2, 0, 0, 0))
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Row().Style(row, s.Gap(6)).Children(func() {
								ui.Text(sc.GetName()).Style(oneLine, s.FontSize(13), s.FixedLineHeight(20))
								if len(sc.GetExtensions()) > 0 {
									ui.Text(strings.Join(sc.GetExtensions(), " ")).Style(s.NoShrink(true), s.Padding(0, 4), s.Radius(theme.RadiusSM), s.Background(theme.Muted), theme.Mono, s.FontSize(10), s.FixedLineHeight(14), muted)
								}
							})
							ui.Text(sc.GetCommand()).Style(oneLine, mono11)
						})
						icon.Of(icon.Play, 14).Style(muted, s.NoShrink(true), s.Margin(2, 0, 0, 0), s.Opacity(0), s.GroupHover(s.Opacity(1)))
					})
				})
			}
		})
	})
}

// openRepoScripts opens the workspace's scripts file, making it from a
// template first when there is none.
func (b *bench) openRepoScripts() {
	b.rpc.Do(func(ctx context.Context) error {
		_, err := b.act.Node(b.node).Files.WriteFile(ctx, &nodev1.WriteFileRequest{Workspace: b.wsName, Path: repoScriptsPath, Text: repoScriptsTemplate})
		return err
	}, func(err error) {
		// A file that is there already is opened as it is.
		if err != nil && connect.CodeOf(err) != connect.CodeFailedPrecondition {
			toast.Show(b.c, toast.Toast{Title: "无法打开脚本配置", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		b.files.Refresh(b.wsKey)
		scripts.Of(b.m).Reload(b.node, b.wsName)
		b.ps.ShowFile(b.wsKey, repoScriptsPath, 0)
	})
}
