package filespane

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// "运行": the project scripts that take the open file (RunButton), one
// button for one script and a menu for several, with mod+r.

var (
	// A tab's action (and the run button): h-6 rounded-md px-1.5 text-xs,
	// muted, bg-accent at 70% hovered.
	tabAction = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(24), s.NoShrink(true), s.Gap(4), s.Padding(0, 6), s.Radius(theme.RadiusMD), theme.TextXS, s.FontWeight(s.Regular),
		s.TextColor(s.Palette.TextMuted), s.Background(s.Transparent), s.BorderWidth(0), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.7)), s.TextColor(s.Palette.Text)))
	// A script's source: ms-auto rounded bg-muted px-1.5 py-0.5 text-[10px].
	sourceBadge = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(theme.Muted), s.FontSize(10), s.FixedLineHeight(14), s.TextColor(s.Palette.TextMuted))
)

// sourceLabels name where a script comes from (SCRIPT_SOURCE_LABELS).
var sourceLabels = map[nodev1.ScriptSource]string{nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY: "仓库", nodev1.ScriptSource_SCRIPT_SOURCE_NODE: "本机"}

// scriptsForFile are the scripts whose extensions match the path, ignoring
// case, compound extensions like ".test.ts" too.
func scriptsForFile(list []*nodev1.ProjectScript, path string) []*nodev1.ProjectScript {
	name := strings.ToLower(path[strings.LastIndex(path, "/")+1:])
	var out []*nodev1.ProjectScript
	for _, sc := range list {
		for _, ext := range sc.GetExtensions() {
			e := strings.ToLower(ext)
			if strings.HasPrefix(e, ".") && len(name) > len(e) && strings.HasSuffix(name, e) {
				out = append(out, sc)
				break
			}
		}
	}
	return out
}

// runButton is nothing when no script takes the open file.
func (pn *pane) runButton() {
	entry := scripts.Of(pn.p.M).Watch(pn.node, pn.p.Workspace.Peek().GetName())
	fileScripts := ui.NewMemoFunc(func() []*nodev1.ProjectScript {
		if pn.active.Get() == "" || pn.external.Get() {
			return nil
		}
		return scriptsForFile(entry().Scripts, pn.active.Get())
	}, slices.Equal)
	open := ui.NewSignal(false)
	run := func(sc *nodev1.ProjectScript) { pn.runScript(sc, pn.active.Peek()) }
	ui.Show(func() bool { return len(fileScripts.Get()) > 0 && pn.paneActive() }, func() {
		keys.Handle(keys.FileRun, func() {
			if list := fileScripts.Peek(); len(list) == 1 {
				run(list[0])
			} else {
				open.Set(true)
			}
		})
	})
	ui.Show(func() bool { return len(fileScripts.Get()) == 1 }, func() {
		ui.DynamicOn(func() *nodev1.ProjectScript { return fileScripts.Get()[0] }, func(only *nodev1.ProjectScript) {
			label := "运行 " + only.GetName()
			ui.Button("").Label(label).Tooltip(label + "  " + keys.Label(keys.KeysOf(keys.FileRun))).Style(tabAction).OnClick(func() { run(only) }).Children(func() {
				icon.Of(scripts.Icons[only.GetIcon()], 14)
				ui.Text("运行")
			})
		})
	})
	ui.Show(func() bool { return len(fileScripts.Get()) > 1 }, func() {
		mb := ui.MenuBase(open)
		mb.Trigger.Label("运行当前文件脚本").Tooltip("运行当前文件脚本（"+keys.Label(keys.KeysOf(keys.FileRun))+"）").Style(tabAction, s.When(open, pressed)).Children(func() {
			icon.Of(icon.Play, 14)
			ui.Text("运行")
			icon.Of(icon.ChevronDown, 12).Style(s.Opacity(0.7))
		})
		mb.Popup(func(p ui.Element) {
			panel(p, 240)
			for _, sc := range fileScripts.Peek() {
				small := narrow()
				mb.Item().Style(menuRow, rowSize(small)).FocusRing(false).Label(sc.GetName()).Tooltip(sc.GetCommand()).OnClick(func() { run(sc) }).Children(func() {
					glyphOf(scripts.Icons[sc.GetIcon()], small).Style(menuGlyph)
					ui.Text(sc.GetName()).Style(grow, oneLine)
					if src := sourceLabels[sc.GetSource()]; src != "" {
						ui.Text(src).Style(sourceBadge)
					}
				})
			}
		}, ui.Placement{Align: s.End})
	})
}

// runScript runs a script on the file in a terminal of its own, after
// saving the file's unsaved edits (runScript with a file).
func (pn *pane) runScript(sc *nodev1.ProjectScript, path string) {
	start := func() {
		var res *nodev1.CreateTerminalResponse
		pn.scope.Do(func(ctx context.Context) (err error) {
			res, err = pn.p.Act.Node(pn.node).Terminals.CreateTerminal(ctx, &nodev1.CreateTerminalRequest{
				Workspace: pn.p.Workspace.Peek().GetName(), Script: sc.GetId(), File: path, Line: int32(pn.ed.CursorLine(pn.wsKey, path)), Docked: true})
			return err
		}, func(err error) {
			if err != nil {
				toast.Show(pn.c, toast.Toast{Title: "无法运行「" + sc.GetName() + "」", Description: toast.Message(err), Tone: toast.Error})
				return
			}
			if pn.ide {
				pn.showTerminal(res.GetTerminal().GetName())
				return
			}
			pn.ps.OpenTerminal(pn.at(), pn.wsKey, res.GetTerminal().GetName())
		})
	}
	if !slices.Contains(pn.ed.DirtyPaths(pn.wsKey), path) {
		start()
		return
	}
	pn.ed.Save(pn.wsKey, path, func(err error) {
		switch {
		case err != nil:
			toast.Show(pn.c, toast.Toast{Title: "保存失败", Description: toast.Message(err), Tone: toast.Error})
		case !slices.Contains(pn.ed.DirtyPaths(pn.wsKey), path):
			start()
		}
	})
}
