package taskspane

import (
	"context"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// poll is how often a running command's output is fetched while shown: the
// agent keeps it, and nothing pushes it.
const poll = 2 * time.Second

// escapes are the terminal's escape sequences: control sequences, operating
// system commands, and the two-character ones.
var escapes = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]`)

// stripANSI is the output as a terminal would leave it on screen: escape
// sequences dropped, a line redrawn after a carriage return keeping its last
// state.
func stripANSI(text string) string {
	lines := strings.Split(strings.ReplaceAll(escapes.ReplaceAllString(text, ""), "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = l[strings.LastIndex(l, "\r")+1:]
	}
	return strings.Join(lines, "\n")
}

// pans lets a finger scroll the list from text that can be selected.
func pans(el ui.Element) ui.Element { return el.DragAxis(s.Horizontal) }

// output is the end of a command's output (TaskOutput), fetched once and
// every two seconds while it runs. An error ends the polling but keeps what
// was fetched, with a way to fetch again.
func (v *pane) output(t *state.Task) {
	text, failure, loaded := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(false)
	stopTimer, stopCall := func() {}, func() {}
	ui.OnCleanup(func() { stopTimer() })
	var fetch func()
	fetch = func() {
		stopTimer()
		stopCall()
		var got string
		stopCall = v.rpc.Do(func(ctx context.Context) error {
			res, err := v.p.Act.Node(v.p.Key.Node).Sessions.GetTaskOutput(ctx, &nodev1.GetTaskOutputRequest{Name: t.Name})
			got = res.GetText()
			return err
		}, func(err error) {
			if err != nil {
				failure.Set(toast.Message(err))
				return
			}
			text.Set(stripANSI(got))
			loaded.Set(true)
			failure.Set("")
			if isRunningNow(t) {
				stopTimer = v.c.After(poll, fetch)
			}
		})
	}
	// Fetched as it opens, and again as the task ends, for its last words.
	ui.Watch(func() bool { return isRunning(t) }, func(bool, bool) { fetch() })

	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Show(func() bool { return !loaded.Get() && failure.Get() == "" }, func() { icon.Spinner(14, "加载中").Style(muted) })
		ui.Show(loaded, func() {
			ui.Box().Group().Children(func() {
				ui.ScrollView().Style(surface).Children(func() {
					// A last newline ends the last line, as in a pre, and leaves no line after it.
					pans(ui.Text(func() string {
						return cond(text.Get() == "", "（还没有输出）", strings.TrimSuffix(text.Get(), "\n"))
					}).Selectable())
				})
				ui.Show(func() bool { return text.Get() != "" }, func() { v.copy(text) })
			})
		})
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Row().Style(failed).Children(func() {
				ui.Text(failure.Get).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(failure.Get)
				ui.Button("").Label("重试").Style(ghost).OnClick(fetch).Children(func() {
					icon.Of(icon.RotateCw, 14)
					ui.Text("重试")
				})
			})
		})
	})
}

// isRunningNow is isRunning, read where nothing follows it.
func isRunningNow(t *state.Task) bool {
	return t.Info.Peek().GetState() == nodev1.TaskState_TASK_STATE_RUNNING
}

// copy is the button over the output's corner that copies it: seen as the
// pointer is over the output, or always where nothing hovers.
func (v *pane) copy(text *ui.Signal[string]) {
	copied := ui.NewSignal(false)
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	ui.Box().Style(copyBox, s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusWithin(s.Opacity(1)), s.When(func() bool { return !v.c.Preferences().Hover() }, s.Opacity(1))).Children(func() {
		ui.ButtonBase().Style(copyBtn).Label(func() string { return cond(copied.Get(), "已复制", "复制输出") }).Tooltip("复制输出").OnClick(func() {
			v.c.WriteClipboard(text.Peek())
			copied.Set(true)
			stop()
			stop = v.c.After(2*time.Second, func() { copied.Set(false) })
		}).Children(func() {
			ui.Show(copied, func() { icon.Of(icon.Check, 14) }, func() { icon.Of(icon.Copy, 14) })
		})
	})
}
