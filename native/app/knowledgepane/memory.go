package knowledgepane

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The agents' memory and rule files (MemoryTab.tsx), the workspace's and
// the global ones apart, by agent. Those inside the workspace are read and
// written through FileService's ReadFile and WriteFile, the others through
// ReadExternalFile and WriteExternalFile; a file changed on disk since it
// was read is not written over unasked.

const (
	project = nodev1.AgentMemoryScope_AGENT_MEMORY_SCOPE_PROJECT
	global  = nodev1.AgentMemoryScope_AGENT_MEMORY_SCOPE_GLOBAL
)

var kindLabels = map[nodev1.AgentMemoryKind]string{
	nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_UNSPECIFIED:  "文件",
	nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_INSTRUCTIONS: "指令",
	nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_RULE:         "规则",
	nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_MEMORY:       "自动记忆",
}

var (
	// The scopes' switch: rounded-lg bg-accent p-0.5; a scope h-6 rounded-md
	// px-2.5 text-[11.5px], on the card's face while chosen.
	scopes      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Padding(2), s.Radius(theme.RadiusLG), s.Background(s.Palette.SurfaceHover))
	scopeButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24), s.Padding(0, 10), s.Radius(theme.RadiusMD), s.FontSize(11.5), muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	scopeShown  = s.Of(s.Background(theme.Card), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	memoryHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Margin(0, 0, 10, 0))
	// A failure to list them: mb-2.5, the refresh's banner.
	memoryError = s.Of(errorBanner, s.Margin(0, 0, 10, 0))
	// An agent's heading: px-1 gap-1.5 semibold text-[11px] muted, mb-1.
	agentHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, 4, 4, 4), s.FontWeight(s.Semibold), s.FontSize(11), muted)
	// A file: rounded-[10px] bg-accent px-2.5 py-2, ringed while open, at 75%
	// while it does not exist.
	fileCard   = s.Of(s.Padding(7, 9), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Background(s.Palette.SurfaceHover), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfacePressed)))
	fileOpen   = s.Of(s.Background(s.Palette.SurfacePressed), s.BorderColor(s.Palette.BorderStrong))
	fileAbsent = s.Opacity(0.75)
	fileName   = s.Of(one, s.MinWidth(0), s.FontWeight(s.Semibold), theme.TextXS, s.TextColor(s.Palette.Text))
	fileWhen   = s.Of(s.NoShrink(true), s.FontSize(10.5), muted, tabular)
	filePath   = s.Of(one, s.Margin(2, 0, 0, 0), theme.Mono, s.FontSize(10.5), muted)
	// The file's path under its bar: border-b px-3 py-1.5 text-[11px] muted.
	pathBar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Padding(6, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.FontSize(11), muted)
	// The file's editor: the code font, text-xs leading-relaxed, px-3.5 py-3.
	fileEditor = s.Of(editor, s.Padding(12, 14), s.FontSize(12))
)

// memRow is a row of the files' list: the switch heading it, an agent's
// heading, a file, or what shows for none.
type memRow struct {
	kind  byte
	agent string
	path  string
	// first and last say where in its agent's files a row is.
	first, last bool
}

const (
	rowHead byte = iota
	rowAgent
	rowFile
	rowLoading
	rowNone
)

func baseName(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// agentTitle is an agent's name on the node, else its id capitalized.
func (sh *shell) agentTitle(id string) string {
	for _, n := range sh.m.Nodes.Peek() {
		if n.ID != sh.node {
			continue
		}
		for _, a := range n.Agents.Peek() {
			if a.GetId() == id {
				return a.GetTitle()
			}
		}
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

func (sh *shell) memoryTab() {
	scope := ui.NewSignal(project)
	of := func(sc nodev1.AgentMemoryScope) []*nodev1.AgentMemoryFile {
		return slices.DeleteFunc(slices.Clone(sh.found.Get().Memory), func(f *nodev1.AgentMemoryFile) bool { return f.Scope != sc })
	}
	active := func() []*nodev1.AgentMemoryFile { return of(scope.Get()) }
	// A search finding nothing in the scope shown turns to the other, which
	// project+global-sc is.
	ui.Watch(func() nodev1.AgentMemoryScope {
		q, sc := strings.TrimSpace(sh.query.Get()), scope.Get()
		if q != "" && len(of(sc)) == 0 && len(of(project+global-sc)) > 0 {
			return project + global - sc
		}
		return sc
	}, func(sc, _ nodev1.AgentMemoryScope) { scope.Set(sc) })
	cur := ui.NewMemo(func() string {
		if p := sh.selMemory.Get(); slices.ContainsFunc(active(), func(f *nodev1.AgentMemoryFile) bool { return f.Path == p }) {
			return p
		}
		return ""
	})
	rows := ui.NewMemoFunc(func() []memRow {
		out := []memRow{{kind: rowHead}}
		mem := sh.w.Memory.Get()
		if !mem.Loaded && mem.Loading {
			return append(out, memRow{kind: rowLoading})
		}
		files := active()
		if len(files) == 0 {
			return append(out, memRow{kind: rowNone})
		}
		var agents []string
		for _, f := range files {
			if !slices.Contains(agents, f.Agent) {
				agents = append(agents, f.Agent)
			}
		}
		for i, a := range agents {
			out = append(out, memRow{kind: rowAgent, agent: a, first: i == 0})
			mine := slices.DeleteFunc(slices.Clone(files), func(f *nodev1.AgentMemoryFile) bool { return f.Agent != a })
			for j, f := range mine {
				out = append(out, memRow{kind: rowFile, agent: a, path: f.Path, last: j == len(mine)-1})
			}
		}
		return out
	}, slices.Equal)
	sh.master(cur.Get, func() {
		ui.List(rows, func(r memRow) memRow { return r }, func(r memRow, _ ui.ListRow) {
			switch r.kind {
			case rowHead:
				sh.memoryHead(scope, of)
			case rowLoading:
				ui.Column().Style(s.Padding(32, 0), s.Align(s.Center)).Children(func() { icon.Spinner(24, "加载中") })
			case rowNone:
				ui.Text(func() string {
					if strings.TrimSpace(sh.query.Get()) != "" {
						return "没有匹配的记忆或规则文件"
					}
					return "当前范围内没有已探测到的智能体规则或记忆文件"
				}).Style(emptyText)
			case rowAgent:
				ui.Row().Style(agentHead, s.When(!r.first, s.PaddingTop(12))).Children(func() {
					icon.Agent(r.agent, 14)
					ui.Text(sh.agentTitle(r.agent))
				})
			default:
				sh.fileCard(r, cur.Get)
			}
		}).Style(grow, s.MinHeight(0), listPad)
	}, func(path string) { sh.memoryEditor(path) }, "选择一个规则或记忆文件查看编辑")
}

// memoryHead is the failure to list the files, and the switch of scopes
// with a way to list them again.
func (sh *shell) memoryHead(scope *ui.Signal[nodev1.AgentMemoryScope], of func(nodev1.AgentMemoryScope) []*nodev1.AgentMemoryFile) {
	mem := sh.w.Memory.Get
	again := func() { sh.k.RefreshMemory(sh.node, sh.w.Name) }
	ui.Column().Children(func() {
		ui.Show(func() bool { return mem().Error != "" }, func() {
			ui.Row().Style(memoryError).Children(func() {
				ui.Text(func() string {
					if mem().Loaded {
						return "刷新记忆与规则失败（" + mem().Error + "），已保留上次内容"
					}
					return "加载记忆与规则失败：" + mem().Error
				}).Style(grow)
				ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(again)
				ui.Show(func() bool { return mem().Unimplemented }, func() {
					ui.Button("查看 Hub 更新").Style(theme.Primary, theme.ButtonXS).OnClick(sh.hubUpdate)
				})
			})
		})
		ui.Row().Style(memoryHead).Children(func() {
			ui.Row().Style(scopes).Role(ui.RoleTabList).Label("记忆与规则范围").Children(func() {
				for _, sc := range []nodev1.AgentMemoryScope{project, global} {
					label := map[nodev1.AgentMemoryScope]string{project: "当前项目", global: "全局"}[sc]
					on := func() bool { return scope.Get() == sc }
					ui.Row().Style(scopeButton, s.When(on, scopeShown)).Role(ui.RoleTab).Checked(on).Label(label).OnClick(func() { scope.Set(sc) }).Children(func() {
						ui.Text(label)
						ui.Text(func() string { return strconv.Itoa(len(of(sc))) }).Style(tabCount)
					})
				}
			})
			ui.Spacer()
			ui.Button("").Label("刷新记忆与规则").Tooltip("刷新").Style(theme.Ghost, theme.ButtonIconXS).OnClick(again).Children(func() {
				ui.Show(func() bool { return mem().Loading }, func() {
					spin := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: time.Second, Value: 360}}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
					icon.Of(icon.RefreshCw, 14).Style(ui.LivePose(ui.AnimatedPose{Rotate: spin}))
				}, func() { icon.Of(icon.RefreshCw, 14) })
			})
		})
	})
}

// fileOf is the agents' file of a path as last listed, nil once it is gone.
func (sh *shell) fileOf(path string) func() *nodev1.AgentMemoryFile {
	return ui.NewMemo(func() *nodev1.AgentMemoryFile {
		files := sh.w.Memory.Get().Files
		if i := slices.IndexFunc(files, func(f *nodev1.AgentMemoryFile) bool { return f.Path == path }); i >= 0 {
			return files[i]
		}
		return nil
	}).Get
}

// fileCard is an agent's file: its name, kind and whether it exists, when
// it changed, and where it is.
func (sh *shell) fileCard(r memRow, cur func() string) {
	file := sh.fileOf(r.path)
	name := baseName(r.path)
	exists := func() bool { return file().GetExists() }
	ui.Column().Style(fileCard, s.When(!r.last, s.Margin(0, 0, 6, 0)), s.When(func() bool { return cur() == r.path }, fileOpen), s.When(func() bool { return !exists() }, fileAbsent)).
		Label(name).Focusable().OnClick(func() { sh.selMemory.Set(r.path) }).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			highlight(func() string { return name }, sh.query.Get).Style(fileName)
			ui.Show(func() bool { return file().GetKind() != nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_INSTRUCTIONS }, func() {
				badge(sh.c, kindLabels[ui.Untrack(file).GetKind()], false)
			})
			ui.Show(func() bool { return !exists() }, func() { badge(sh.c, "未创建", false) })
			ui.Spacer()
			ui.Text(func() string {
				if exists() {
					return since(file().GetModifyTime())
				}
				return "点击创建"
			}).Style(fileWhen)
		})
		highlight(func() string { return knowledge.DisplayMemoryPath(r.path, sh.ws().GetPath()) }, sh.query.Get).Style(filePath)
	})
}

// memoryEditor is an agent's file open, to read and write.
func (sh *shell) memoryEditor(path string) {
	file := sh.fileOf(path)
	start := ui.Untrack(file)
	inside := knowledge.IsMemoryFileInWorkspace(path, ui.Untrack(sh.ws).GetPath())
	loading, loadError, saving, conflict := ui.NewSignal(start.GetExists()), ui.NewSignal(""), ui.NewSignal(false), ui.NewSignal(false)
	text, saved, exists := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(start.GetExists())
	sha := ""
	dirty := func() bool { return text.Get() != saved.Get() }
	files := sh.act.Node(sh.node).Files
	read := func() {
		loading.Set(true)
		loadError.Set("")
		var got, sum string
		sh.scope.Do(func(ctx context.Context) error {
			if inside {
				res, err := files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: sh.w.Name, Path: path})
				got, sum = res.GetText(), res.GetSha256()
				return err
			}
			res, err := files.ReadExternalFile(ctx, &nodev1.ReadExternalFileRequest{Path: path})
			got, sum = res.GetText(), res.GetSha256()
			return err
		}, func(err error) {
			loading.Set(false)
			switch {
			case err == nil:
				text.Set(got)
				saved.Set(got)
				sha = sum
				exists.Set(true)
				conflict.Set(false)
			case connect.CodeOf(err) == connect.CodeNotFound:
				text.Set("")
				saved.Set("")
				sha = ""
				exists.Set(false)
				conflict.Set(false)
			default:
				loadError.Set(toast.Message(err))
			}
		})
	}
	ui.Watch(sh.m.Epoch.Get, func(int, int) {
		if start.GetExists() {
			read()
		}
	})
	save := func(overwrite bool) {
		if sh.readOnly.Peek() || saving.Peek() {
			return
		}
		saving.Set(true)
		body := text.Peek()
		var sum string
		sh.scope.Do(func(ctx context.Context) error {
			if inside {
				expected := sha
				if overwrite {
					expected = ""
				}
				res, err := files.WriteFile(ctx, &nodev1.WriteFileRequest{Workspace: sh.w.Name, Path: path, Text: body, ExpectedSha256: expected, Force: overwrite})
				sum = res.GetSha256()
				return err
			}
			expected := sha
			if overwrite {
				cur, err := files.ReadExternalFile(ctx, &nodev1.ReadExternalFileRequest{Path: path})
				switch {
				case connect.CodeOf(err) == connect.CodeNotFound:
					expected = ""
				case err != nil:
					return err
				default:
					expected = cur.GetSha256()
				}
			}
			res, err := files.WriteExternalFile(ctx, &nodev1.WriteExternalFileRequest{Path: path, Text: body, ExpectedSha256: expected})
			sum = res.GetSha256()
			return err
		}, func(err error) {
			saving.Set(false)
			switch {
			case err == nil:
				saved.Set(body)
				sha = sum
				exists.Set(true)
				conflict.Set(false)
				sh.k.RefreshMemory(sh.node, sh.w.Name)
				toast.Show(sh.c, toast.Toast{Title: "文件已保存", Tone: toast.Success, Duration: savedFor})
			case connect.CodeOf(err) == connect.CodeFailedPrecondition:
				conflict.Set(true)
			default:
				toast.Show(sh.c, toast.Toast{Title: "保存文件失败", Description: toast.Message(err), Tone: toast.Error})
			}
		})
	}

	name := baseName(path)
	ui.Row().Style(detailBar).Children(func() {
		ui.Show(func() bool { return !sh.wide() }, func() {
			ui.Button("").Label("返回记忆列表").Style(theme.Ghost, theme.ButtonIconXS).OnClick(func() { sh.selMemory.Set("") }).Children(func() { icon.Of(icon.ArrowLeft, 14) })
		})
		ui.Text(name).Style(one, s.MinWidth(0), s.FontWeight(s.Semibold), s.FontSize(13), s.TextColor(s.Palette.Text))
		if start.GetScope() == global {
			badge(sh.c, "全局", false)
		} else {
			badge(sh.c, "当前项目", false)
		}
		ui.Show(dirty, func() { badge(sh.c, "有改动", true) })
		ui.Show(func() bool { return !exists.Get() && !dirty() }, func() { badge(sh.c, "新建", false) })
		ui.Spacer()
		ui.Show(func() bool { return !sh.readOnly.Get() }, func() {
			ui.Button(func() string {
				switch {
				case saving.Get():
					return "保存中…"
				case exists.Get():
					return "保存"
				}
				return "创建并保存"
			}).Style(theme.Primary, theme.ButtonXS).Disabled(func() bool { return saving.Get() || !dirty() && exists.Get() }).OnClick(func() { save(false) })
		})
		ui.Show(exists.Get, func() {
			ui.Button("").Label("重新载入文件").Tooltip("重新载入").Style(theme.Ghost, theme.ButtonIconXS).OnClick(read).Children(func() { icon.Of(icon.RefreshCw, 14) })
		})
	})
	ui.Row().Style(pathBar).Children(func() {
		ui.Text(knowledge.DisplayMemoryPath(path, ui.Untrack(sh.ws).GetPath())).Tooltip(path).Style(grow, one, theme.Mono)
		ui.Text(start.GetAgent() + " · " + kindLabels[start.GetKind()]).Style(s.NoShrink(true))
	})
	ui.Show(conflict.Get, func() { conflictBanner(saving.Get, read, func() { save(true) }) })
	ui.DynamicOn(func() int {
		switch {
		case loading.Get():
			return 0
		case loadError.Get() != "":
			return 1
		}
		return 2
	}, func(shows int) {
		switch shows {
		case 0:
			ui.Column().Style(center).Children(func() { icon.Spinner(24, "加载中") })
		case 1:
			ui.Column().Style(failed).Children(func() {
				ui.Text(loadError.Get).Style(failedText)
				ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(read)
			})
		default:
			ui.TextArea(text).ReadOnly(sh.readOnly.Get).Placeholder(func() string {
				if exists.Get() {
					return ""
				}
				return "输入内容后点击「创建并保存」以新建此文件…"
			}).OnTextKey(saveKey(func() { save(false) })).Label("编辑 "+name).Style(fileEditor, s.PlaceholderColor(s.Palette.TextMuted))
		}
	})
}
