package main

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// markdownText has every kind of element Markdown shows, in parts that the
// parity bench sends as messages of sessions of their own
// (web/parity/seed.mjs), for the web's timeline to show beside this page.
//
//go:embed markdown.md
var markdownText string

// markdownPage shows the parts of markdownText as the timeline shows
// replies, its callbacks all set: -markdown.
func markdownPage(m *state.App, act state.Actions) {
	c := ui.Current()
	say := func(f string, a ...any) { toast.Show(c, toast.Toast{Title: fmt.Sprintf(f, a...)}) }
	o := &markdown.Options{
		OpenFile:     func(p string, line int) { say("打开 %s 第 %d 行", p, line) },
		RunCommand:   func(cmd string, insert bool) { say("终端：%s（插入 %t）", cmd, insert) },
		OpenSubagent: func(key state.SessionKey) { say("子智能体 %s", key.Session) },
		OpenURL:      func(u string) { say("预览 %s", u) },
		App:          m,
		Act:          act,
	}
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Padding(16, 12)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(theme.ChatMax), s.Gap(24)).Children(func() {
			for _, part := range strings.Split(markdownText, "\n<!-- part -->\n") {
				markdown.View(strings.TrimSpace(part), o)
			}
		})
	})
	toast.Viewport()
	toast.Host()
}

// diagramPage shows the sample diagram called name as a reply holds it:
// -diagram.
func diagramPage(m *state.App, act state.Actions, name string) {
	i := slices.IndexFunc(fixture.Diagrams, func(d fixture.Diagram) bool { return d.Name == name })
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(16, 12)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(theme.ChatMax)).Children(func() {
			markdown.View("```mermaid\n"+fixture.Diagrams[i].Source+"\n```", &markdown.Options{App: m, Act: act})
		})
	})
}
