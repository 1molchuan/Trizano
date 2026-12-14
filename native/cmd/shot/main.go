// Shot draws the window with the sample data into a PNG, without a window or
// a display, to look at a view while working on it.
//
//	go run ./cmd/shot -o /tmp/shot.png -route /s/mac-mini/s1 -w 1200 -h 800
//
// -files opens the files pane of the session shown on files of its workspace
// (src/main.go:12,README.md, the last one shown), and -do then does what it
// says, steps divided by "|": click, rclick, dclick, wait, each but the last
// followed by a name, scroll by a name and a number of DIPs.
// -confirm draws a question over the page, and -toasts a toast of each kind.
// -editor draws a sample file of the workspace trizano in the editor alone, as
// no page holds it yet: -review shows it in review, -find with its find bar.
// -connect draws the pairing screen instead, and -pair that screen with the
// code of a pairing with a hub it runs for the purpose. -markdown draws every
// kind of element of Markdown (markdown.md), and -diagram one of the sample
// diagrams.
package main

import (
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// pairWait is how long -pair waits for the hub's code.
const pairWait = 10 * time.Second

func main() {
	if runPDFWorker() {
		return
	}
	out := flag.String("o", "shot.png", "the PNG to write")
	route := flag.String("route", "/", "the route to show, as /s/mac-mini/s1")
	open := flag.String("open", "", "the session to show, as node/session: -route /s/node/session")
	confirm := flag.Bool("confirm", false, "a question over the page")
	requests := flag.Bool("requests", false, "a device and a node asking to be let in")
	fleet := flag.Bool("fleet", false, "four machines online and one not, as a user with many has")
	crowd := flag.Bool("crowd", false, "ten devices and six entries, as a user with many has")
	toasts := flag.Bool("toasts", false, "a toast of each kind")
	w := flag.Float64("w", 1200, "width in DIPs")
	h := flag.Float64("h", 800, "height in DIPs")
	scale := flag.Float64("scale", 1, "device pixels per DIP")
	dark := flag.Bool("dark", false, "dark appearance")
	variant := flag.String("variant", "", "the preset palette, as the theme picker names it")
	bg := flag.String("bg", "", "a custom background color, #rrggbb")
	accent := flag.String("accent", "", "a custom accent color, #rrggbb")
	pairing := flag.Bool("connect", false, "the pairing screen")
	md := flag.Bool("markdown", false, "every kind of element of Markdown, as markdown.md has them")
	docxPath := flag.String("docx", "", "a local .docx file to render in the native Word viewer")
	diagram := flag.String("diagram", "", "a sample diagram of fixture.Diagrams, as flowchart, drawn as a reply holds it")
	pair := flag.Bool("pair", false, "the pairing screen showing a code")
	file := flag.String("editor", "", "a file of the sample workspace trizano, as src/server.go, in the editor alone")
	review := flag.Bool("review", false, "with -editor, the file in review")
	find := flag.Bool("find", false, "with -editor, the find bar open")
	opened := flag.String("files", "", "files of the workspace trizano to open in the session's files pane, as src/main.go:12,README.md")
	steps := flag.String("do", "", "steps to do: click name|rclick name|dclick name|scroll name n|sleep 500ms|wait")
	desktop := flag.String("desktop", "", "as the desktop app: local, remote or multi, how it reaches its hub")
	bar := flag.String("bar", "", "with -desktop, the room of the system's window buttons: mac (traffic lights at the left) or win (three buttons at the right)")
	failure := flag.String("failure", "", "with -connect and -desktop, why the connect screen shows an error")
	code := flag.String("code", "", "with -connect and -desktop, the code the pairing with a hub shows")
	lsp := flag.Bool("lsp", false, "the nodes answering off the main thread, the workspace trizano with problems for its language session (lsp.go)")
	flag.Parse()
	if *desktop != "" {
		defer desktopShell(*desktop, *failure, *code)()
	}

	// The palette is chosen in a store of the shot's own, not the device's.
	st := store.NewMemory()
	if *variant != "" {
		st.Local.Set("trizano:theme-variant", *variant)
	}
	if *bg != "" || *accent != "" {
		st.Local.Set("trizano:custom-colors", fmt.Sprintf(`{"background":%q,"accent":%q}`, *bg, *accent))
	}
	if *open != "" {
		*route = "/s/" + *open
	}
	var c *ui.Context
	var n *nav.Nav
	var m *state.App
	var active *editor.Handle
	var ps *layout.Panes
	var act state.Actions
	tt := ui.NewTester(func() {
		theme.UseIn(st, settings.New(st))
		if *pairing || *pair {
			connect.View(func(*client.Hub) {})
			return
		}
		c, n = ui.Current(), nav.Use()
		m = state.New()
		if xlsxShot(m) {
			return
		}
		if *file != "" {
			active = editorShot(m, *file, *review)
			return
		}
		if *diagram != "" {
			diagramPage(m, fixture.NewInstant(m), *diagram)
			return
		}
		if *md {
			markdownPage(m, fixture.NewInstant(m))
			return
		}
		if *docxPath != "" {
			docxPage(m, *docxPath)
			return
		}
		ps = panes.Use()
		act = fixture.NewInstant(m)
		if *lsp {
			act = lspSample(act)
		}
		app.View(m, act)
	}, float32(*w), float32(*h))
	if *bar != "" {
		tt.SetTitleBar(map[string]ui.TitleBar{"mac": {Height: 28, Left: 78, Bottom: 28}, "win": {Height: 36, Right: 138, Bottom: 36}}[*bar])
	}
	if !*pairing && !*pair && *file == "" && *docxPath == "" && !hasXLSXShot() {
		n.Go(nav.Parse(*route))
	}
	if *desktop == "remote" && m != nil {
		// A hub of one entry.
		c.Post(func() { m.Entries.Set(m.Entries.Peek()[:1]) })
		tt.Frame()
	}
	if *requests {
		fixture.Requests(m, time.Now())
	}
	if *fleet {
		fixture.Fleet(m)
	}
	if *crowd {
		fixture.Crowd(m, act)
	}
	if *confirm {
		toast.Confirm(c, toast.Request{
			Title: "删除会话「原生界面原型」？", Description: "对话记录会一起删除，无法恢复。", Action: "删除", Destructive: true,
			Option: &toast.Option{Label: "同时清理 Git Worktree 目录", Description: "仅在无未提交改动时安全移除（feat/native）"},
		}, func(bool) {})
	}
	if *toasts {
		toast.Show(c, toast.Toast{Title: "已归档会话", Description: "原生界面原型", Action: "撤销", OnAction: func() {}})
		toast.Show(c, toast.Toast{Title: "已创建提交", Description: "3f2a9c1 · feat(native): add the navigation", Tone: toast.Success})
		toast.Show(c, toast.Toast{Title: "无法打开会话", Description: "节点不可达", Tone: toast.Error})
	}
	tt.SetLocale(theme.Locale)
	tt.SetScale(float32(*scale))
	tt.SetDark(*dark)
	waitXLSXShot(tt)
	if *opened != "" {
		// The page is made by a frame before the panes are asked for files.
		tt.Advance(time.Second)
		scope := "mac-mini/sessions/" + strings.TrimPrefix(*route, "/s/mac-mini/")
		// The panes change inside a frame, as a handler would change them.
		c.Post(func() {
			for _, spec := range strings.Split(*opened, ",") {
				path, line, _ := strings.Cut(spec, ":")
				at, _ := strconv.Atoi(line)
				ps.OpenFile(scope, "mac-mini/workspaces/trizano", path, at)
			}
		})
		tt.Advance(time.Second)
	}
	if *lsp {
		lspWait(tt)
	}
	if *steps != "" {
		for _, step := range strings.Split(*steps, "|") {
			verb, arg, _ := strings.Cut(strings.TrimSpace(step), " ")
			if *lsp && lspStep(tt, c, act, verb, arg) {
				continue
			}
			var err error
			switch verb {
			case "click":
				err = tt.Click(arg)
			case "rclick":
				err = tt.RightClick(arg)
			case "dclick":
				r, ok := tt.Find(arg)
				if !ok {
					err = fmt.Errorf("no %q", arg)
					break
				}
				tt.ClickCount(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 2)
			case "sleep":
				// Real time, for what loads off the main thread: a picture decoding.
				d, _ := time.ParseDuration(arg)
				time.Sleep(d)
			case "scroll":
				name, dy, _ := strings.Cut(arg, " ")
				r, ok := tt.Find(name)
				if !ok {
					err = fmt.Errorf("no %q", name)
					break
				}
				n, _ := strconv.ParseFloat(dy, 32)
				tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, float32(n))
			}
			if err != nil {
				log.Fatalf("%s: %v; texts %q", step, err, tt.Texts())
			}
			tt.Advance(time.Second)
		}
	}
	if *pair {
		tt.Type(serveHub())
		tt.Key(0, ui.KeyEnter)
		code := regexp.MustCompile(`^\d{6}$`)
		for deadline := time.Now().Add(pairWait); !slices.ContainsFunc(tt.Texts(), code.MatchString); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				log.Fatalf("no code shows: %q", tt.Texts())
			}
			tt.Frame()
		}
	}
	// The diagram is laid out as the frames go, apart from them, and again
	// where the appearance has changed since it was first: a moment for that.
	if *diagram != "" {
		time.Sleep(pairWait / 20)
		tt.Frame()
	}
	for deadline := time.Now().Add(pairWait); *diagram != "" && !tt.HasText("放大查看") && !tt.HasText("渲染失败"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			log.Fatalf("no diagram: %q", tt.Texts())
		}
		tt.Frame()
	}
	if *docxPath != "" {
		for deadline := time.Now().Add(pairWait); tt.HasText("正在打开…") && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			tt.Frame()
		}
		// Give background image decoding a moment to settle before capturing.
		time.Sleep(250 * time.Millisecond)
		tt.Frame()
	}
	if *find {
		tt.Advance(time.Second)
		active.Trigger("actions.find")
		tt.Frame()
		tt.Type("Server")
	}
	tt.Advance(time.Second)

	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

// editorShot is the editor alone over a sample file, with the window's
// keys, layers and toasts; it returns the window's editor in use.
func editorShot(m *state.App, path string, review bool) *editor.Handle {
	act := fixture.NewInstant(m)
	editor.Host(m, act, editor.Hooks{ReloadScripts: func(string, string) {}, Dirty: func(bool) {}})
	editor.View(m, act, editor.Tab{
		Node: "mac-mini", Workspace: "workspaces/trizano", WsKey: "mac-mini/workspaces/trizano", Path: path,
		Line: func() editor.Reveal { return editor.Reveal{} }, RevealHunk: func() int { return 0 },
		Reviewing: func() bool { return review }, ReviewRev: func() uint64 { return 0 }, HasNextReviewFile: func() bool { return review },
		Fallback: func(bool) {}, OnQuote: func(editor.Quote) {}, OnNextReviewFile: func() {}, OnRejectWithReason: func(editor.RejectedHunk) {},
	})
	keys.Root()
	overlay.Root()
	toast.Viewport()
	toast.Host()
	return editor.Active()
}

// desktopShell installs the shell of a desktop app of the fixture's, in the
// mode, until the function it returns is called; failure and code are what
// the connect screen shows.
func desktopShell(mode, failure, code string) func() {
	sh := fixture.NewShell(map[string]appshell.Mode{"local": appshell.Standalone, "remote": appshell.Remote, "multi": appshell.Remote}[mode])
	sh.Failure, sh.Code = failure, code
	if mode == "multi" {
		sh.SetState(func(st *appshell.State) { st.Hubs[0].OriginTitle = "VPS 入口" })
	}
	appshell.Current = sh
	return func() { appshell.Current = nil }
}
