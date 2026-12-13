package ide

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The IDE's part of the language service (package lsp): the workspace's
// lease while the IDE shows it; in the status bar, the errors and warnings
// of the workspace and the state of the open file's server, which a click
// tells more of; the problems as a tab of the bottom panel beside the
// terminals; and going to definitions and problems, recorded in the history.

// Tabs of the bottom panel.
const (
	tabTerminal = "terminal"
	tabProblems = "problems"
)

// stderrLines is how many of the last lines a crashed server wrote the
// status bar's card shows.
const stderrLines = 6

var (
	// The card of the server: popover rows, a code box for its command and
	// what it wrote.
	cardBox   = s.Of(s.Gap(8), s.Padding(12), theme.TextXS)
	cardTitle = s.Of(row, s.Gap(6), s.FontSize(13), s.FontWeight(s.Medium))
	cardCode  = s.Of(s.Padding(6, 8), s.Radius(theme.RadiusMD), s.Background(s.Palette.SurfaceHover), theme.Mono, s.FontSize(11), s.FixedLineHeight(16))
	// A tab of the bottom panel that is not shown, and the count in one.
	panelTabOff = s.Of(s.Padding(4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Transparent), s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Medium), muted,
		s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	panelCount = s.Of(s.Padding(0, 5), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.FontSize(10), s.FixedLineHeight(14))
	// The problems: a file a row, its problems under it, indented.
	problemFile = s.Of(row, s.Gap(6), s.Height(22), s.Padding(0, 8), s.FontSize(12), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	problemLine = s.Of(row, s.Gap(6), s.Height(22), s.Padding(0, 8, 0, 30), s.FontSize(12), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	problemNone = s.Of(s.Padding(12, 14), s.FontSize(12), muted)
)

// language holds the workspace's lease, serves the editors' going to places
// and handles the keys of the problems and of starting the server anew.
func (b *bench) language() {
	b.ls = lsp.For(b.m, b.act).Watch(b.node, b.wsName)
	editor.ServeNavigation(editor.Navigation{GoTo: func(_ string, at editor.Place) { b.goTo(Location{at.Path, at.Line, at.Column}) }})
	keys.Handle(keys.ProblemNext, func() { b.stepProblem(true) })
	keys.Handle(keys.ProblemPrevious, func() { b.stepProblem(false) })
	b.codeActions()
	keys.Handle(keys.InlayHintsToggle, func() { b.set.EditorInlayHints.Set(!b.set.EditorInlayHints.Peek()) })
	keys.Handle(keys.GoWorkspaceSymbol, b.outline.goToWorkspace)
	keys.Handle(keys.LanguageRestart, func() {
		if b.serverOf() != nil {
			b.restartServer(func() {})
		}
	})
	// A file opened to go somewhere in it gets the caret there once shown.
	ui.Watch(func() *editor.Status { return editor.Active().Status.Get() }, func(st, _ *editor.Status) {
		if p := b.pending; p != nil && st != nil && st.WsKey == b.wsKey && st.Path == p.Path {
			b.pending = nil
			b.c.Post(func() { editor.Active().RevealPosition(p.Line, p.Column) })
		}
	})
}

// goTo goes to a place on purpose, as a definition, which the history keeps
// as a place of its own.
func (b *bench) goTo(loc Location) {
	b.hist.Jump(b.wsKey, loc)
	b.suppress = &loc
	if st := editor.Active().Status.Peek(); loc.Path == b.openFile() && st != nil && st.Path == loc.Path {
		editor.Active().RevealPosition(loc.Line, loc.Column)
		return
	}
	b.pending = &loc
	b.ps.ShowFile(b.wsKey, loc.Path, loc.Line)
}

// placeOf is where a problem is, its column in UTF-16 units as far as the
// window holds its file's text.
func (b *bench) placeOf(p lsp.Problem) Location {
	start := p.GetRange().GetStart()
	line, col := int(start.GetLine())+1, int(start.GetCharacter())+1
	if text, ok := editor.For(b.m).Text(b.wsKey, p.Path); ok {
		col = editor.ColumnOf(text, line, int(start.GetCharacter()))
	}
	return Location{p.Path, line, col}
}

// stepProblem goes to the problem after the caret, or before it, round the
// ends of the workspace's (F8, Shift+F8).
func (b *bench) stepProblem(next bool) {
	ps := b.ls.Problems()
	if len(ps) == 0 {
		return
	}
	cur := ui.Untrack(b.cursor.Get)
	after := func(p lsp.Problem) bool {
		at := b.placeOf(p)
		if at.Path != cur.Path {
			return at.Path > cur.Path
		}
		return at.Line > cur.Line || at.Line == cur.Line && at.Column > cur.Column
	}
	i := 0
	if next {
		for i < len(ps) && !after(ps[i]) {
			i++
		}
		i %= len(ps)
	} else {
		i = len(ps) - 1
		for i >= 0 && (after(ps[i]) || b.placeOf(ps[i]) == cur) {
			i--
		}
		i = (i + len(ps)) % len(ps)
	}
	b.goTo(b.placeOf(ps[i]))
}

// openProblems shows the problems' tab of the bottom panel.
func (b *bench) openProblems() {
	b.panelTab.Set(tabProblems)
	b.lay.Panel.Set(true)
}

// problemCounts is the status bar's "✕ 2 ⚠ 5": the workspace's errors and
// warnings, not there with none; a click shows the problems.
func (b *bench) problemCounts() {
	ui.Show(func() bool { e, w := b.ls.Counts(); return e+w > 0 }, func() {
		ui.ButtonBase().Label("问题").Tooltip("问题").Style(statusButton, s.Gap(4)).OnClick(b.openProblems).Children(func() {
			icon.Of(icon.CircleX, 12)
			ui.Text(func() string { e, _ := b.ls.Counts(); return strconv.Itoa(e) })
			icon.Of(icon.TriangleAlert, 12).Style(s.Margin(0, 0, 0, 4))
			ui.Text(func() string { _, w := b.ls.Counts(); return strconv.Itoa(w) })
		})
	})
}

// stateWords are what the status bar says of a server's state.
var stateWords = map[nodev1.LanguageServerState]string{
	nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING:     "未安装",
	nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING:    "启动中",
	nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY:       "就绪",
	nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_CRASHED:     "已崩溃",
	nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED:     "已停止",
	nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_OVER_MEMORY: "超出内存上限",
}

// serverOf is the state of the open file's server, nil for none.
func (b *bench) serverOf() *nodev1.LanguageServerStatus {
	if name := b.ls.ServerOf(b.ps.Files(b.wsKey).Active); name != "" {
		return b.ls.Status(name)
	}
	return nil
}

// progressOf is what a starting server says it does, "" for nothing.
func progressOf(st *nodev1.LanguageServerStatus) string {
	ps := st.GetProgress()
	if len(ps) == 0 {
		return ""
	}
	p := ps[len(ps)-1]
	words := strings.TrimSpace(p.GetTitle() + " " + p.GetMessage())
	if p.Percentage != nil {
		words += " " + strconv.Itoa(int(p.GetPercentage())) + "%"
	}
	return words
}

// serverItem is the status bar's item of the open file's server: its name
// and state, which a click tells more of; not there for a file no server
// serves.
func (b *bench) serverItem() {
	state := func() nodev1.LanguageServerState { return b.serverOf().GetState() }
	ui.Show(func() bool { return b.serverOf() != nil }, func() {
		open := ui.NewSignal(false)
		btn := ui.ButtonBase().Label("语言服务器").Tooltip("语言服务器").Style(statusButton, s.When(open, lit)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.DynamicOn(state, func(st nodev1.LanguageServerState) {
				switch st {
				case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING:
					icon.Spinner(12, "启动中")
				case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY:
					icon.Of(icon.Braces, 12)
				case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING:
					icon.Of(icon.TriangleAlert, 12).Style(s.TextColor(theme.WarningForeground))
				case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED:
					icon.Of(icon.CircleSlash, 12)
				default:
					icon.Of(icon.CircleX, 12).Style(s.TextColor(theme.DestructiveForeground))
				}
			})
			ui.Text(func() string {
				st := b.serverOf()
				words := st.GetName()
				if st.GetState() != nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY {
					words += " " + stateWords[st.GetState()]
				}
				if p := progressOf(st); p != "" {
					words += " · " + p
				}
				return words
			})
		})
		b.serverPopover(btn, open)
	})
}

func (b *bench) serverUnavailable() bool {
	st := b.serverOf()
	return st != nil && st.GetState() != nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY
}

func (b *bench) serverHint() {
	open := ui.NewSignal(false)
	btn := ui.ButtonBase().Label("查看语言服务器状态").Style(row, s.Gap(4), theme.TextXS, s.Cursor(s.CursorPointer)).
		OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(func() string {
			st := b.serverOf()
			return st.GetName() + " " + stateWords[st.GetState()]
		}).Style(s.Underline(true))
		icon.Of(icon.ChevronRight, 12)
	})
	b.serverPopover(btn, open)
}

func (b *bench) serverPopover(btn ui.Element, open *ui.Signal[bool]) {
	ui.PopoverBase(btn, open, func(panel ui.Element) {
		menu.PopoverPanel(panel, 320)
		panel.Label("语言服务器状态")
		b.serverCard()
	}, ui.Placement{Side: ui.SideTop, Align: s.End})
}

// serverCard tells of the open file's server: its name and version, its
// memory against the limit, and what its state asks: the command that
// installs it, what it wrote before it crashed and a way to start it anew.
func (b *bench) serverCard() {
	st := b.serverOf
	ui.Column().Style(cardBox).Children(func() {
		ui.Row().Style(cardTitle).Children(func() {
			ui.Text(func() string { return st().GetName() })
			ui.Text(func() string { return st().GetVersion() }).Style(muted, s.FontWeight(s.Regular))
			ui.Box().Style(s.Grow(1))
			ui.Text(func() string { return stateWords[st().GetState()] }).Style(muted, theme.TextXS, s.FontWeight(s.Regular))
		})
		ui.Show(func() bool { return st().GetResidentBytes() > 0 }, func() {
			ui.Text(func() string {
				return "内存 " + format.Bytes(st().GetResidentBytes()) + " / 上限 " + format.Bytes(st().GetMemoryLimitBytes())
			}).Style(muted)
		})
		ui.Show(func() bool { return progressOf(st()) != "" }, func() { ui.Text(func() string { return progressOf(st()) }).Style(muted) })
		ui.DynamicOn(func() nodev1.LanguageServerState { return st().GetState() }, func(state nodev1.LanguageServerState) {
			switch state {
			case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING:
				ui.Text(func() string { return st().GetError() })
				ui.Show(func() bool { return st().GetName() == "jdtls" }, func() {
					ui.Text("先安装与 jdtls 版本匹配的 JDK，并设置 JAVA_HOME 或把 java 加入 PATH。").Style(muted)
				})
				ui.Text("在这台机器上运行下面的命令安装，装好后重新打开文件：").Style(muted)
				ui.Row().Style(row, s.Gap(6)).Children(func() {
					ui.Text(func() string { return st().GetInstallHint() }).Style(cardCode, grow).Selectable()
					iconButton(icon.Copy, "复制安装命令", 24, 14).OnClick(func() {
						b.c.WriteClipboard(st().GetInstallHint())
						toast.Show(b.c, toast.Toast{Title: "已复制安装命令", Tone: toast.Success})
					})
				})
			case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_CRASHED, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_OVER_MEMORY:
				ui.Text(func() string { return st().GetError() })
				ui.Show(func() bool { return st().GetStderr() != "" }, func() {
					ui.Text(func() string { return lastLines(st().GetStderr(), stderrLines) }).Style(cardCode).Selectable()
				})
				b.restartButton()
			case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED:
				ui.Text("没有打开的文件时已停止，打开这种文件会自动启动。").Style(muted)
			}
		})
	})
}

// restartButton starts the open file's server anew.
func (b *bench) restartButton() {
	busy := ui.NewSignal(false)
	ui.Row().Style(row).Children(func() {
		ui.Button("重启").Label("重启语言服务器").Style(theme.Outline, s.Height(26), theme.TextXS).Disabled(busy.Get).OnClick(func() {
			busy.Set(true)
			b.restartServer(func() { busy.Set(false) })
		})
	})
}

// restartServer starts the open file's server anew; then runs after.
func (b *bench) restartServer(then func()) {
	name := b.serverOf().GetName()
	b.ls.Restart(b.rpc, name, func(err error) {
		then()
		if err != nil {
			toast.Show(b.c, toast.Toast{Title: "无法重启 " + name, Description: toast.Message(err), Tone: toast.Error})
		}
	})
}

// lastLines is the end of a text, at most n lines.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// panelTabs are the bottom panel's tabs: the terminals and the problems,
// with their count.
func (b *bench) panelTabs() {
	tab := func(id, label string, count func() int) {
		ui.Row().Role(ui.RoleTab).Label(label).Checked(func() bool { return b.panelTab.Get() == id }).Style(row, s.Gap(6), s.Dynamic(func() s.Attr {
			if b.panelTab.Get() == id {
				return panelTab
			}
			return panelTabOff
		})).OnClick(func() { b.panelTab.Set(id) }).Children(func() {
			ui.Text(label)
			if count != nil {
				ui.Show(func() bool { return count() > 0 }, func() { ui.Text(func() string { return strconv.Itoa(count()) }).Style(panelCount) })
			}
		})
	}
	tab(tabTerminal, "终端", nil)
	tab(tabProblems, "问题", func() int { return len(b.ls.Problems()) })
}

// entry is a row of the problems: a file's, or one of its problems.
type entry struct {
	path    string
	problem lsp.Problem
	count   int // the file's problems
}

// problemsView lists the workspace's problems by file, each file folded
// away with a click; a click on a problem goes to it. Files no editor holds
// are among them.
func (b *bench) problemsView() {
	folded := ui.NewSignalFunc(map[string]bool{}, nil)
	problems := ui.NewMemoFunc(b.ls.Problems, nil)
	entries := ui.NewMemoFunc(func() []entry {
		var out []entry
		ps, head := problems.Get(), 0
		for i, p := range ps {
			if i == 0 || ps[i-1].Path != p.Path {
				head = len(out)
				out = append(out, entry{path: p.Path})
			}
			out[head].count++
			if !folded.Get()[p.Path] {
				out = append(out, entry{path: p.Path, problem: p})
			}
		}
		return out
	}, nil)
	ui.Show(func() bool { return len(problems.Get()) == 0 }, func() {
		ui.Text("工作区里没有发现问题。").Style(problemNone)
	}, func() {
		ui.List(entries, func(e entry) entry { return e }, func(e entry, _ ui.ListRow) {
			if e.problem.Diagnostic == nil {
				b.problemFileRow(e, folded)
				return
			}
			b.problemRow(e.problem)
		}).Label("问题").EstimatedRowHeight(22).Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 0))
	})
}

// problemFileRow is a file's row: the chevron, its name and folder, how
// many problems it has.
func (b *bench) problemFileRow(e entry, folded *ui.Signal[map[string]bool]) {
	shut := func() bool { return folded.Get()[e.path] }
	dir := path.Dir(e.path)
	ui.Row().Role(ui.RoleButton).Label(e.path).Style(problemFile).OnClick(func() {
		next := map[string]bool{}
		for k, v := range folded.Peek() {
			next[k] = v
		}
		next[e.path] = !next[e.path]
		folded.Set(next)
	}).Children(func() {
		icon.Of(icon.ChevronRight, 12).Style(muted, s.Rotate(func() float32 {
			if shut() {
				return 0
			}
			return 90
		}))
		ui.Text(path.Base(e.path)).Style(s.NoShrink(true))
		if dir != "." {
			ui.Text(dir).Style(muted, oneLine)
		}
		ui.Text(strconv.Itoa(e.count)).Style(panelCount, s.NoShrink(true))
	})
}

// problemSeverities are how the problems show their severity.
var problemSeverities = map[nodev1.DiagnosticSeverity]struct {
	name  string
	icon  *ui.SVG
	color s.Color
}{
	nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_WARNING:     {"警告", icon.TriangleAlert, theme.WarningForeground},
	nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_INFORMATION: {"信息", icon.Info, theme.InfoForeground},
	nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_HINT:        {"提示", icon.Info, s.Palette.TextMuted},
}

// problemRow is a problem: its severity, message and source, and where.
func (b *bench) problemRow(p lsp.Problem) {
	sev, ok := problemSeverities[p.GetSeverity()]
	if !ok {
		sev.name, sev.icon, sev.color = "错误", icon.CircleX, theme.DestructiveForeground
	}
	start := p.GetRange().GetStart()
	where := fmt.Sprintf("[行 %d，列 %d]", start.GetLine()+1, start.GetCharacter()+1)
	message, _, _ := strings.Cut(p.GetMessage(), "\n")
	ui.Row().Style(row).Children(func() {
		ui.Row().Role(ui.RoleButton).Label(p.Path+" "+message).Style(problemLine, s.Grow(1), s.MinWidth(0)).OnClick(func() { b.goTo(b.placeOf(p)) }).Children(func() {
			icon.Of(sev.icon, 13).Style(s.TextColor(sev.color))
			ui.Text(message).Style(oneLine)
			ui.Text(editor.SourceOf(p.Diagnostic)).Style(muted, s.NoShrink(true))
			ui.Text(where).Style(muted, s.NoShrink(true), s.FontFeatures("tnum"))
		})
		iconButton(icon.MessageSquareQuote, "引用诊断并请求修复", 22, 14).OnClick(func() { b.quoteProblem(p, sev.name) })
	})
}

func (b *bench) quoteProblem(p lsp.Problem, severity string) {
	start, end := p.GetRange().GetStart(), p.GetRange().GetEnd()
	loc := &annotations.Location{
		Node: b.node, Workspace: b.wsName, Root: b.ws.Peek().GetPath(), Path: p.Path,
		StartLine: int(start.GetLine()) + 1, EndLine: int(end.GetLine()) + 1,
		Version: uint64(p.Version), BaseSHA: p.Sha256,
	}
	models := editor.For(b.m)
	text, known := models.Text(b.wsKey, p.Path)
	prefix := "diagnostic:"
	note := "请修复这条诊断。"
	if known && lsp.Sha(text) != p.Sha256 {
		prefix += "stale:"
		note = "诊断已过期，请根据当前文件核实后修复。"
		toast.Show(b.c, toast.Toast{Title: "诊断已过期", Description: "文件内容已变化，已引用原诊断。", Tone: toast.Warning})
		text, known = b.ls.ProblemText(p)
	} else {
		loc.Dirty = models.Dirty(b.wsKey, p.Path)
	}
	// Only the diagnosed text can translate LSP byte offsets to UTF-16.
	if known {
		loc.StartColumn = editor.ColumnOf(text, loc.StartLine, int(start.GetCharacter()))
		loc.EndColumn = editor.ColumnOf(text, loc.EndLine, int(end.GetCharacter()))
	}
	at := fmt.Sprintf("%s:%d:%d-%d:%d", p.Path, loc.StartLine, start.GetCharacter()+1, loc.EndLine, end.GetCharacter()+1)
	version := ""
	if p.Version != 0 {
		version = fmt.Sprintf("文档版本 %d，", p.Version)
	}
	quote := fmt.Sprintf("%s · %s %s\n%s\n%s（UTF-8 字节列）\n%sSHA-256 %s",
		severity, p.Server, editor.SourceOf(p.Diagnostic), p.GetMessage(), at, version, p.Sha256)
	scope := b.at.Get()
	annotations.Add(scope, prefix+p.Server+":"+at, quote, note, loc)
	b.lay.Aux.Set(true)
	b.c.Post(func() { composer.FocusInput(scope) })
}

// languageCommands are the commands of the language service: to the
// definition of the word at the caret and its hover, to the next and the
// previous problem, starting the open file's server anew, to a symbol of
// the workspace, and turning the inlay hints on or off.
func (b *bench) languageCommands(noEditor bool, trigger func(id string)) []IdeCommand {
	st := ui.Untrack(b.serverOf)
	none := len(ui.Untrack(b.ls.Problems)) == 0
	run := func(id string) func() { return func() { trigger(id) } }
	return []IdeCommand{
		{ID: "go.definition", Menu: "go", Group: 4, Title: "转到定义", Keys: keys.KeysOf("editor.goToDefinition"), Keywords: []string{"definition", "定义", "跳转"},
			Disabled: noEditor || !st.GetDefinition(), Run: run("goToDefinition")},
		{ID: "go.nextProblem", Menu: "go", Group: 4, Title: "下一个问题", Keys: keys.KeysOf(keys.ProblemNext), Keywords: []string{"problem", "error", "错误", "诊断"}, Disabled: none,
			Run: func() { b.stepProblem(true) }},
		{ID: "go.previousProblem", Menu: "go", Group: 4, Title: "上一个问题", Keys: keys.KeysOf(keys.ProblemPrevious), Keywords: []string{"problem", "error", "错误", "诊断"}, Disabled: none,
			Run: func() { b.stepProblem(false) }},
		{ID: "edit.showHover", Menu: "edit", Group: 4, Title: "显示悬停", Keys: keys.KeysOf("editor.showHover"), Keywords: []string{"hover", "悬停", "说明"},
			Disabled: noEditor || !st.GetHover(), Run: run("showHover")},
		{ID: "view.restartLanguageServer", Menu: "view", Group: 6, Title: "重启语言服务器", Keys: keys.KeysOf(keys.LanguageRestart), Keywords: []string{"language server", "lsp", "语言服务", "重启"},
			Disabled: st == nil, Run: func() { b.restartServer(func() {}) }},
		{ID: "go.workspaceSymbol", Menu: "go", Group: 2, Title: "转到工作区中的符号…", Keys: keys.KeysOf(keys.GoWorkspaceSymbol),
			Keywords: []string{"workspace symbol", "symbol", "符号", "工作区", "项目", "跳转"}, Run: func() { keys.Run(keys.GoWorkspaceSymbol) }},
		{ID: "view.toggleInlayHints", Title: "切换内联提示", Keys: keys.KeysOf(keys.InlayHintsToggle), Keywords: []string{"inlay hints", "内联提示", "参数名", "类型提示"},
			Run: func() { keys.Run(keys.InlayHintsToggle) }},
	}
}
