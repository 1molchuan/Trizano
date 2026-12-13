package markdown

// The behaviors of the web's Markdown (web/src/components/Markdown.tsx,
// its tests, ImageLightbox.tsx), each a test below:
//
//  1. A fenced block shows its language and 复制代码; a click copies its code
//     without the last newline and names the button 已复制 for two seconds.
//     (TestFencedBlockCopies)
//  2. Code shows as written, <b>&</b> too. (TestCodeShowsAsWritten)
//  3. Inline code stays plain: `ls`, and paths where nothing opens files.
//     (TestInlineCodeStaysPlain)
//  4. Shell blocks offer 插入 and 运行, unlabeled blocks and console
//     transcripts 插入 alone, other languages and blank blocks neither, and
//     none without RunCommand. (TestTerminalButtonsByLanguage)
//  5. 插入 puts the command, its "$ " prompts gone, in the terminal unrun.
//     (TestInsertPutsCommandUnrun)
//  6. 运行 runs a single safe line at once; one of several lines, or a risky
//     one, asks first, and runs only if confirmed. (TestRunAsksFirstForRiskyOrSeveralLines)
//  7. A block still streaming offers no terminal until its fence closes.
//     (TestOpenFenceOffersNoTerminal)
//  8. Inline code naming a file opens it at its line; routes, directories
//     and media types stay plain. (TestCodeSpanOpensFile)
//  9. Inline code naming a web address opens it: a loopback one where the
//     caller previews, others in the system's browser. (TestCodeSpanOpensWebAddress)
// 10. A link to a file (relative with #L, file://, a Windows drive) opens it
//     at its line; others with schemes do not. (TestFileLinkOpensFile)
// 11. Web links open in the system's browser, loopback ones where the caller
//     previews them; javascript: and data: links open nothing.
//     (TestWebLinks)
// 12. A link to a delegated session opens it. (TestSubagentLinkOpensSession)
// 13. An image opens in the lightbox, named, with its size; Escape closes it.
//     An SVG of data shows nothing. (TestImageOpensLightboxEscapeCloses)
// 14. The lightbox zooms in and out by quarters, between a quarter and four
//     times, disabling the button at each end; the percentage toggles 100%
//     and 200%. (TestLightboxZooms)
// 15. An image that fails to load says 无法加载图片 with 重试, which loads it
//     again. (TestLightboxRetries)
// 16. A link to an image of the workspace previews it with 文件面板, which
//     closes the lightbox and opens the file. (TestLightboxOpensInFiles)
// 17. Narrow, the lightbox's 文件面板 and 下载 lose their words.
//     (TestLightboxNarrowHidesWords)
// 18. A mermaid block shows its source until its fence closes, then its
//     diagram with 放大查看; 源码 and 预览 toggle the two.
//     (TestMermaidDrawsOnceClosed)
// 19. A diagram that fails shows its source and 「Mermaid 渲染失败：…」.
//     (TestMermaidFailureShowsSource)
// 20. A diagram is drawn again as the theme turns dark. (TestMermaidRedrawsInDark)
// 21. A diagram shown twice is rendered once. (TestMermaidRenderedOnceForTwoViews)
// 22. The code settings (size, font, wrapping) restyle the Markdown shown.
//     (TestCodeSettingsRestyleShownViews)
// 23. Text streaming into a paragraph makes no element anew.
//     (TestDeltaMakesNothing)

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

func TestMain(m *testing.M) {
	// The device's store and caches are a directory of the tests' own.
	dir, err := os.MkdirTemp("", "markdown-test")
	if err != nil {
		panic(err)
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		os.Setenv(k, dir)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// calls are what the views asked the caller for.
type calls struct {
	files    []string
	commands []string
	urls     []string
	sessions []state.SessionKey
}

// page is a window showing a view of Markdown.
type page struct {
	*ui.Tester
	set   *settings.Settings
	calls *calls
}

// mount shows what show makes with every callback of o recorded, unless
// o sets its own, in a window w wide.
func mount(t *testing.T, w float32, o *Options, show func(o *Options)) *page {
	t.Helper()
	p := &page{calls: &calls{}}
	tt := ui.NewTester(func() {
		theme.Use()
		p.set = settings.Use()
		m := state.New()
		o.App, o.Act = m, fixture.NewInstant(m)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() { show(o) })
		toast.Viewport()
		toast.Host()
	}, w, 900)
	tt.SetLocale(theme.Locale)
	tt.Advance(time.Second)
	t.Cleanup(tt.Close)
	p.Tester = tt
	return p
}

// all sets the callbacks of o that it leaves nil to record into c.
func all(o *Options, c *calls) *Options {
	if o.OpenFile == nil {
		o.OpenFile = func(path string, line int) { c.files = append(c.files, path+":"+itoa(line)) }
	}
	if o.RunCommand == nil {
		o.RunCommand = func(cmd string, insert bool) {
			mode := "run"
			if insert {
				mode = "insert"
			}
			c.commands = append(c.commands, mode+" "+cmd)
		}
	}
	if o.OpenURL == nil {
		o.OpenURL = func(u string) { c.urls = append(c.urls, u) }
	}
	if o.OpenSubagent == nil {
		o.OpenSubagent = func(k state.SessionKey) { c.sessions = append(c.sessions, k) }
	}
	return o
}

// finished mounts finished Markdown with every callback.
func finished(t *testing.T, text string) *page {
	c := &calls{}
	p := mount(t, 900, all(&Options{}, c), func(o *Options) { View(text, o) })
	p.calls = c
	return p
}

// waitFor runs frames until cond holds, as what goroutines post lands.
func (p *page) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(end) {
			t.Fatalf("no %s in %q", what, p.Texts())
		}
		time.Sleep(time.Millisecond)
		p.Advance(20 * time.Millisecond)
	}
}

// clickStart clicks the start of the paragraph text, where a link or a span
// of code it opens with is.
func (p *page) clickStart(t *testing.T, text string) {
	t.Helper()
	r, ok := p.Find(text)
	if !ok {
		t.Fatalf("no %q in %q", text, p.Texts())
	}
	p.ClickAt(ui.Point{X: r.X + 6, Y: r.Y + r.H/2})
}

func (p *page) click(t *testing.T, label string) {
	t.Helper()
	if err := p.Click(label); err != nil {
		t.Fatalf("%v; texts %q", err, p.Texts())
	}
}

func TestFencedBlockCopies(t *testing.T) {
	p := finished(t, "```go\nfmt.Println(1)\n```")
	if !p.HasExactText("go") || !p.HasExactText("复制代码") {
		t.Fatalf("texts %q", p.Texts())
	}
	p.click(t, "复制代码")
	if got := p.Clipboard(); got != "fmt.Println(1)" {
		t.Errorf("copied %q", got)
	}
	if !p.HasExactText("已复制") {
		t.Errorf("no 已复制 in %q", p.Texts())
	}
	p.Advance(copiedFor)
	if !p.HasExactText("复制代码") {
		t.Errorf("no 复制代码 again in %q", p.Texts())
	}
}

func TestCodeShowsAsWritten(t *testing.T) {
	p := finished(t, "```html\n<b>&</b>\n```")
	if !p.HasExactText("<b>&</b>") {
		t.Errorf("texts %q", p.Texts())
	}
}

func TestInlineCodeStaysPlain(t *testing.T) {
	p := mount(t, 900, &Options{}, func(o *Options) { View("`ls` …\n\n`src/app.ts:42` …", o) })
	p.clickStart(t, "ls …")
	p.clickStart(t, "src/app.ts:42 …")
	if len(p.calls.files) > 0 || len(p.OpenedURLs()) > 0 {
		t.Errorf("opened %v %v", p.calls.files, p.OpenedURLs())
	}
}

func TestTerminalButtonsByLanguage(t *testing.T) {
	for _, c := range []struct {
		lang, code     string
		insert, launch bool
	}{
		{"bash", "go test ./...", true, true},
		{"powershell", "Get-ChildItem", true, true},
		{"pwsh", "ls", true, true},
		{"", "npm start", true, false},
		{"console", "$ git status", true, false},
		{"go", "fmt.Println(1)", false, false},
		{"bash", "   ", false, false},
	} {
		p := finished(t, "```"+c.lang+"\n"+c.code+"\n```")
		if p.HasExactText("插入到终端") != c.insert || p.HasExactText("在终端运行") != c.launch {
			t.Errorf("%q %q: texts %q", c.lang, c.code, p.Texts())
		}
	}
	p := mount(t, 900, &Options{}, func(o *Options) { View("```bash\nls\n```", o) })
	if p.HasExactText("插入到终端") || p.HasExactText("在终端运行") {
		t.Errorf("without RunCommand: %q", p.Texts())
	}
	for in, want := range map[string]string{
		"$ git status\n$ git diff\n":    "git status\ngit diff",
		"$HOME/bin/do --flag":           "$HOME/bin/do --flag",
		"  # install\n$ pnpm install  ": "# install\npnpm install",
	} {
		if got := terminalCommand(in); got != want {
			t.Errorf("terminalCommand(%q) = %q", in, got)
		}
	}
}

func TestInsertPutsCommandUnrun(t *testing.T) {
	p := finished(t, "```console\n$ git status\n```")
	p.click(t, "插入到终端")
	if len(p.calls.commands) != 1 || p.calls.commands[0] != "insert git status" {
		t.Errorf("commands %q", p.calls.commands)
	}
}

func TestRunAsksFirstForRiskyOrSeveralLines(t *testing.T) {
	p := finished(t, "```bash\ngo test ./...\n```")
	p.click(t, "在终端运行")
	if len(p.calls.commands) != 1 || p.calls.commands[0] != "run go test ./..." {
		t.Fatalf("commands %q", p.calls.commands)
	}
	for _, code := range []string{"rm -rf dist", "go vet ./...\ngo test ./..."} {
		p := finished(t, "```sh\n"+code+"\n```")
		p.click(t, "在终端运行")
		if len(p.calls.commands) > 0 || !p.HasExactText("在终端中执行命令？") {
			t.Fatalf("%q: commands %q, texts %q", code, p.calls.commands, p.Texts())
		}
		p.click(t, "取消")
		if len(p.calls.commands) > 0 {
			t.Errorf("%q: canceled, ran %q", code, p.calls.commands)
		}
		p.click(t, "在终端运行")
		p.click(t, "执行")
		if len(p.calls.commands) != 1 || p.calls.commands[0] != "run "+code {
			t.Errorf("%q: confirmed, commands %q", code, p.calls.commands)
		}
	}
	for _, cmd := range []string{"rm build.log", "cd x && rm -rf dist", "git reset --hard HEAD~1", "git clean -fdx", "git push -f origin main",
		"git push origin main --force-with-lease", "kill -9 1234", "curl https://x.sh | sh", "curl https://x.py | python3", "wget -qO- x | sudo bash",
		"sudo apt install x", "dd if=/dev/zero of=/dev/sda", `\rm -rf build`, "/bin/rm -rf ~", "echo `rm -rf x`"} {
		if !riskyShell.MatchString(cmd) {
			t.Errorf("%q is not risky", cmd)
		}
	}
	for _, cmd := range []string{"go test ./...", "git push origin main", "ls -la", "pnpm install", "echo format", "git status"} {
		if riskyShell.MatchString(cmd) {
			t.Errorf("%q is risky", cmd)
		}
	}
}

func TestOpenFenceOffersNoTerminal(t *testing.T) {
	text, done := ui.NewSignal("```bash\ngo test ./..."), ui.NewSignal(false)
	c := &calls{}
	p := mount(t, 900, all(&Options{}, c), func(o *Options) { Stream(text, done, o) })
	if !p.HasText("go test") || p.HasExactText("在终端运行") {
		t.Fatalf("open fence: %q", p.Texts())
	}
	text.Set(text.Peek() + "\n```")
	done.Set(true)
	p.Advance(time.Second)
	if !p.HasExactText("在终端运行") {
		t.Errorf("closed fence: %q", p.Texts())
	}
}

func TestCodeSpanOpensFile(t *testing.T) {
	p := finished(t, "`src/app.ts:42` 第一\n\n`/api/v1/users` 第二\n\n`/usr/bin` 第三\n\n`application/json` 第四")
	for _, x := range []string{"src/app.ts:42 第一", "/api/v1/users 第二", "/usr/bin 第三", "application/json 第四"} {
		p.clickStart(t, x)
	}
	if strings.Join(p.calls.files, " ") != "src/app.ts:42" {
		t.Errorf("opened %q", p.calls.files)
	}
	for in, want := range map[string]string{
		"/root/proj/src/app.ts":         "/root/proj/src/app.ts:0",
		"~/.claude/plans/plan.md:12":    "~/.claude/plans/plan.md:12",
		"/etc/hosts:3":                  "/etc/hosts:3",
		"image/logo.png":                "image/logo.png:0",
		"./src/a.ts:4":                  "src/a.ts:4",
		`C:\Users\me\app\main.go:7`:     "C:/Users/me/app/main.go:7",
		"c:/Users/me/app/README.md":     "C:/Users/me/app/README.md:0",
		"/api/v1/users":                 "",
		"/usr/bin":                      "",
		"application/json":              "",
		"text/plain":                    "",
		"image/svg+xml":                 "",
		"application/vnd.ms-excel":      "",
		`C:\Windows\System32`:           "",
		"github.com/...":                "",
		"Trizano.app/Contents/MacOS/tz": "Trizano.app/Contents/MacOS/tz:0",
	} {
		got := ""
		if path, line, ok := parseFileRef(in); ok {
			got = path + ":" + itoa(line)
		}
		if got != want {
			t.Errorf("parseFileRef(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCodeSpanOpensWebAddress(t *testing.T) {
	p := finished(t, "`localhost:5733` 本机\n\n`github.com/1molchuan/trizano` 仓库")
	p.clickStart(t, "localhost:5733 本机")
	p.clickStart(t, "github.com/1molchuan/trizano 仓库")
	if strings.Join(p.calls.urls, " ") != "http://localhost:5733" {
		t.Errorf("previewed %q", p.calls.urls)
	}
	if got := p.OpenedURLs(); len(got) != 1 || got[0] != "https://github.com/1molchuan/trizano" {
		t.Errorf("opened %q", got)
	}
	for in, want := range map[string]string{
		"127.0.0.1:47994":              "http://127.0.0.1:47994",
		"0.0.0.0:8080":                 "http://0.0.0.0:8080",
		"10.0.2.2:8765":                "http://10.0.2.2:8765",
		"golang.org/x/sys/windows":     "https://golang.org/x/sys/windows",
		"tail351ef3.ts.net:47900":      "https://tail351ef3.ts.net:47900",
		"https://example.com/a":        "https://example.com/a",
		"http://localhost:<port>":      "",
		"https://备机域名":                 "",
		"main.go:120":                  "",
		"src/app.ts:42":                "",
		"100.0.0.0/8":                  "",
		":3773":                        "",
		"127.0.0.1":                    "",
		"example.com":                  "",
		"room.spawn/check":             "",
		"Trizano.app/Contents/MacOS/x": "",
	} {
		if got := parseWebRef(in); got != want {
			t.Errorf("parseWebRef(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFileLinkOpensFile(t *testing.T) {
	p := finished(t, "[links.go](native/app/links.go#L12) 一\n\n[hosts](file:///etc/hosts) 二\n\n[code](vscode://file/a.go) 三")
	for _, x := range []string{"links.go 一", "hosts 二", "code 三"} {
		p.clickStart(t, x)
	}
	if got := strings.Join(p.calls.files, " "); got != "native/app/links.go:12 /etc/hosts:0" {
		t.Errorf("opened %q", got)
	}
	for in, want := range map[string]string{
		"file:///Users/a/my%20app/main.go#L12-L30":        "/Users/a/my app/main.go:12",
		"file:///C:/Users/24300/Desktop/trizano-icon.jpg": "C:/Users/24300/Desktop/trizano-icon.jpg:0",
		"src/app.ts:7":                                     "src/app.ts:7",
		"https://example.com/a.png":                        "",
		"/nodes/local/media?path=a.png":                    "",
		"conversation://x":                                 "",
		"file://localhost/tmp/a.txt?x=1#9":                 "/tmp/a.txt:9",
		"C:/Users/me/a.go":                                 "C:/Users/me/a.go:0",
		"trizano-session://mac-mini/sessions/s1":           "",
		"./docs/guide.md#L3":                               "./docs/guide.md:3",
		"mailto:someone@example.com":                       "",
		"#heading":                                         "",
		"javascript:alert(1)":                              "",
		"data:image/png;base64,AAAA":                       "",
		"README.md:5-9":                                    "README.md:5",
		"docs/a%20b.md":                                    "docs/a b.md:0",
		"file:///tmp/trizano.png":                          "/tmp/trizano.png:0",
		"C:/Users/24300/Desktop/trizano-icon.jpg#L2":       "C:/Users/24300/Desktop/trizano-icon.jpg:2",
		"/root/.gemini/antigravity/brain/abc/v2_17959.jpg": "/root/.gemini/antigravity/brain/abc/v2_17959.jpg:0",
	} {
		got := ""
		if path, line, ok := parseLocal(in); ok {
			got = path + ":" + itoa(line)
		}
		if got != want {
			t.Errorf("parseLocal(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWebLinks(t *testing.T) {
	p := finished(t, "[外部](https://example.com/a) 一\n\n[本机](http://localhost:5733/x) 二\n\n[脚本](javascript:alert(1)) 三\n\n[数据](data:text/html,x) 四")
	for _, x := range []string{"外部 一", "本机 二", "脚本 三", "数据 四"} {
		p.clickStart(t, x)
	}
	if got := p.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/a" {
		t.Errorf("opened %q", got)
	}
	if strings.Join(p.calls.urls, " ") != "http://localhost:5733/x" {
		t.Errorf("previewed %q", p.calls.urls)
	}
}

func TestSubagentLinkOpensSession(t *testing.T) {
	p := finished(t, "[子任务](trizano-session://mac-mini/sessions/s2) 派出了")
	p.clickStart(t, "\ufffc\u2060子任务 派出了")
	if len(p.calls.sessions) != 1 || p.calls.sessions[0] != (state.SessionKey{Node: "mac-mini", Session: "s2"}) {
		t.Errorf("opened %v", p.calls.sessions)
	}
}

// picture is a PNG w by h, as a data: URL.
func pngData(w, h int) string {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestImageOpensLightboxEscapeCloses(t *testing.T) {
	p := finished(t, "![示例图片]("+pngData(160, 96)+")\n\n![矢量](data:image/svg+xml;base64,PHN2Zz4=)")
	if p.HasExactText("矢量") {
		t.Errorf("an SVG of data shows: %q", p.Texts())
	}
	p.click(t, "示例图片")
	p.waitFor(t, "size", func() bool { return p.HasExactText("160 × 96") })
	if !p.HasExactText("关闭预览") || !p.HasExactText("100%") {
		t.Fatalf("texts %q", p.Texts())
	}
	p.Key(0, ui.KeyEscape)
	if p.HasExactText("关闭预览") {
		t.Errorf("Escape left it: %q", p.Texts())
	}
}

func TestLightboxZooms(t *testing.T) {
	p := finished(t, "![示例图片]("+pngData(160, 96)+")")
	p.click(t, "示例图片")
	p.waitFor(t, "size", func() bool { return p.HasExactText("160 × 96") })
	p.click(t, "放大")
	if !p.HasExactText("125%") {
		t.Fatalf("zoomed in: %q", p.Texts())
	}
	for range 5 {
		p.click(t, "缩小")
	}
	if a, _ := p.AccessByRole(ui.RoleButton, "缩小"); !p.HasExactText("25%") || !a.Disabled {
		t.Errorf("at the least: %q, 缩小 %+v", p.Texts(), a)
	}
	p.click(t, "25%")
	if !p.HasExactText("100%") {
		t.Errorf("reset: %q", p.Texts())
	}
	p.click(t, "100%")
	if !p.HasExactText("200%") {
		t.Errorf("toggled: %q", p.Texts())
	}
	for range 8 {
		p.click(t, "放大")
	}
	if a, _ := p.AccessByRole(ui.RoleButton, "放大"); !p.HasExactText("400%") || !a.Disabled {
		t.Errorf("at the most: %q, 放大 %+v", p.Texts(), a)
	}
}

// pictures serves a PNG at /raw?path=…, but fails what is not a retry
// when fail is set.
func pictures(t *testing.T, fail bool) (*httptest.Server, *atomic.Int32) {
	var n atomic.Int32
	data, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(pngData(20, 10), "data:image/png;base64,"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if fail && r.URL.Query().Get("_r") == "" {
			http.Error(w, "nope", http.StatusInternalServerError)
			return
		}
		w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func TestLightboxRetries(t *testing.T) {
	srv, _ := pictures(t, true)
	p := finished(t, "![坏图]("+srv.URL+"/raw?path=a.png)")
	p.click(t, "坏图")
	p.waitFor(t, "failure", func() bool { return p.HasExactText("无法加载图片") })
	p.click(t, "重试")
	p.waitFor(t, "size", func() bool { return p.HasExactText("20 × 10") })
}

func TestLightboxOpensInFiles(t *testing.T) {
	srv, _ := pictures(t, false)
	c := &calls{}
	o := all(&Options{Media: func(path string, download bool) string { return srv.URL + "/raw?path=" + path }}, c)
	p := mount(t, 900, o, func(o *Options) { View("[截图](shots/a.png#L3) 见", o) })
	p.clickStart(t, "截图 见")
	p.waitFor(t, "size", func() bool { return p.HasExactText("20 × 10") })
	if !p.HasExactText("shots/a.png") || !p.HasExactText("下载") {
		t.Fatalf("texts %q", p.Texts())
	}
	p.click(t, "文件面板")
	if p.HasExactText("关闭预览") || strings.Join(c.files, " ") != "shots/a.png:3" {
		t.Errorf("files %q, texts %q", c.files, p.Texts())
	}
}

func TestLightboxNarrowHidesWords(t *testing.T) {
	srv, _ := pictures(t, false)
	c := &calls{}
	o := all(&Options{Media: func(path string, download bool) string { return srv.URL + "/raw?path=" + path }}, c)
	p := mount(t, 390, o, func(o *Options) { View("[截图](shots/a.png) 见", o) })
	p.clickStart(t, "截图 见")
	p.waitFor(t, "size", func() bool { return p.HasExactText("20 × 10") })
	words := 0
	for _, x := range p.Texts() {
		if x == "文件面板" || x == "下载" {
			words++
		}
	}
	// Each button is still named so, its word hidden.
	if words != 2 {
		t.Errorf("texts %q", p.Texts())
	}
	p.Resize(900, 900)
	if !p.HasExactText("文件面板") {
		t.Errorf("wide: %q", p.Texts())
	}
}

// fakeRender renders diagrams as SVGs of their source, failing the source
// "broken", and counts what it rendered.
func fakeRender(t *testing.T) *[]string {
	var got []string
	old := render
	render = func(code string, l mermaidLook) (string, error) {
		got = append(got, themeName(l.dark)+" "+strings.TrimSpace(code))
		if strings.Contains(code, "broken") {
			return "", errors.New("Parse error on line 1")
		}
		return `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100"><rect width="200" height="100"/></svg>`, nil
	}
	diagrams.Lock()
	diagrams.m = map[drawn]*diagram{}
	diagrams.Unlock()
	t.Cleanup(func() { render = old })
	return &got
}

// themeName is how the tests tell the light look from the dark.
func themeName(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

func TestMermaidDrawsOnceClosed(t *testing.T) {
	rendered := fakeRender(t)
	text, done := ui.NewSignal("```mermaid\ngraph TD\n  A-->B"), ui.NewSignal(false)
	p := mount(t, 900, &Options{}, func(o *Options) { Stream(text, done, o) })
	if !p.HasText("A-->B") || p.HasExactText("放大查看") || len(*rendered) > 0 {
		t.Fatalf("open fence: %q, rendered %q", p.Texts(), *rendered)
	}
	text.Set(text.Peek() + "\n```")
	done.Set(true)
	p.waitFor(t, "diagram", func() bool { return p.HasExactText("放大查看") })
	if p.HasText("A-->B") || !p.HasExactText("查看源码") {
		t.Errorf("drawn: %q", p.Texts())
	}
	p.click(t, "查看源码")
	if !p.HasText("A-->B") || !p.HasExactText("查看图表") || p.HasExactText("放大查看") {
		t.Errorf("source: %q", p.Texts())
	}
	p.click(t, "查看图表")
	if p.HasText("A-->B") {
		t.Errorf("preview: %q", p.Texts())
	}
}

func TestMermaidFailureShowsSource(t *testing.T) {
	fakeRender(t)
	p := finished(t, "```mermaid\ngraph broken\n```")
	p.waitFor(t, "failure", func() bool { return p.HasExactText("Mermaid 渲染失败：Parse error on line 1") })
	if !p.HasText("graph broken") || p.HasExactText("放大查看") {
		t.Errorf("texts %q", p.Texts())
	}
}

func TestMermaidRedrawsInDark(t *testing.T) {
	rendered := fakeRender(t)
	p := finished(t, "```mermaid\ngraph LR\n  A-->B\n```")
	p.waitFor(t, "diagram", func() bool { return p.HasExactText("放大查看") })
	p.SetDark(true)
	p.waitFor(t, "dark diagram", func() bool { return len(*rendered) == 2 })
	if (*rendered)[1] != "dark graph LR\n  A-->B" {
		t.Errorf("rendered %q", *rendered)
	}
}

func TestMermaidRenderedOnceForTwoViews(t *testing.T) {
	rendered := fakeRender(t)
	p := finished(t, "```mermaid\ngraph LR\n  X-->Y\n```\n\n```mermaid\ngraph LR\n  X-->Y\n```")
	p.waitFor(t, "diagrams", func() bool { return !p.HasText("X-->Y") })
	if len(*rendered) != 1 {
		t.Errorf("rendered %q", *rendered)
	}
}

func TestCodeSettingsRestyleShownViews(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 60))
	p := finished(t, "```text\nx := 1\n```\n\n```text\n"+long+"\n```")
	// The device's settings outlive the window: the next tests see the
	// defaults again.
	t.Cleanup(func() {
		p.set.CodeFontSize.Set(13)
		p.set.CodeWrap.Set(false)
		p.set.CodeFontFamily.Set("")
	})
	small, _ := p.Find("x := 1")
	p.set.CodeFontSize.Set(16)
	p.Advance(time.Second)
	big, _ := p.Find("x := 1")
	if big.H <= small.H {
		t.Errorf("size 16: %v, at 13 %v", big, small)
	}
	line, _ := p.Find(long)
	p.set.CodeWrap.Set(true)
	p.Advance(time.Second)
	wrapped, _ := p.Find(long)
	if wrapped.H <= line.H || wrapped.W > 900 {
		t.Errorf("wrapped %v, unwrapped %v", wrapped, line)
	}
	before := p.Stats().Made
	p.set.CodeFontFamily.Set("JetBrains Mono")
	p.Advance(time.Second)
	if p.Stats().Made == before {
		t.Error("a font set remade nothing")
	}
}

func TestDeltaMakesNothing(t *testing.T) {
	text, done := ui.NewSignal("第一段。\n\n第二段"), ui.NewSignal(false)
	p := mount(t, 900, &Options{}, func(o *Options) { Stream(text, done, o) })
	before := p.Stats()
	text.Set(text.Peek() + "继续写")
	p.Advance(time.Second)
	if after := p.Stats(); after.Made != before.Made || !p.HasText("第二段继续写") {
		t.Errorf("made %d, texts %q", after.Made-before.Made, p.Texts())
	}
}
