package panes

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// searchWait lets a word typed in one go search once, as the web's 80 ms.
	searchWait = 80 * time.Millisecond
	// searchLimit is how many files a search shows, as the web's 20.
	searchLimit = 20
	// recentFiles is how many of the files open the launcher offers.
	recentFiles = 6
)

// Server is a dev server listening on a node, as the launcher offers it:
// its name and port, the words at its side, the workspace it opens in and
// its address.
type Server struct {
	Name      string
	Port      int
	Secondary string
	Workspace string
	URL       string
}

// Script is a script of the workspace the launcher offers: its name, the
// command that shows as its tip, the tag of where it comes from ("仓库",
// "本机"), its icon and what runs it.
type Script struct {
	Name, Command, Source string
	Icon                  *ui.SVG
	Run                   func()
}

// quickOpen is the order of the launcher's cards.
var quickOpen = []layout.Kind{layout.Terminal, layout.Files, layout.Diff, layout.Knowledge, layout.Browser, layout.Services, layout.Tasks, layout.Sidechat}

var (
	launcherPage = s.Of(s.Grow(1), s.MinHeight(0))
	// The launcher's column: max-w-lg, gap-6, centered with py-8 px-5 round it.
	launcherBody = s.Of(s.Width(s.Fill), s.MaxWidth(512), s.AlignSelf(s.Center), s.Gap(24), s.Margin(s.AutoMargin, 0))
	// The search field: h-11, a pill on the card's face.
	searchBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(44), s.Gap(10), s.Padding(0, 16), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), theme.TextSM, s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}),
		s.FocusWithin(s.BorderColor(s.Palette.BorderStrong), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus.Alpha(0.25)})))
	searchInput = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(20), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), noShadow, s.PlaceholderColor(s.Palette.TextMuted),
		s.Hover(), s.Focused(s.BorderWidth(0), noShadow))
	noShadow   = s.Shadow([]s.BoxShadow{})
	resultsBox = s.Of(s.Gap(4), s.Padding(6), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card))
	resultRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(8), s.Padding(0, 10), s.Radius(theme.RadiusLG), theme.TextXS, s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.Text.Alpha(0.9)), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6))))
	resultActive = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))
	urlRow       = s.Of(resultRow, s.Background(s.Palette.SurfaceHover.Alpha(0.8)), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))
	nameText     = s.Of(s.FontWeight(s.Medium), s.NoShrink(true))
	matched      = s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.Underline(true), s.DecorationColor(s.Palette.Accent.Alpha(0.5)))
	dirText      = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	noMatch      = s.Of(s.Padding(24, 0), s.TextAlign(s.Center), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	sectionHead  = s.Of(s.Padding(0, 2), theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
	// The cards: grid-cols-2 (3 from sm), gap-2.5, each h-24 on bg-muted/45.
	cards = s.Of(s.Gap(10))
	card  = s.Of(s.Height(96), s.Justify(s.SpaceBetween), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)),
		s.Background(theme.Muted.Alpha(0.45)), s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(s.Palette.BorderStrong), s.Background(s.Palette.SurfaceHover.Alpha(0.6))))
	cardIcon  = s.Of(s.Width(28), s.Height(28), s.Radius(theme.RadiusLG), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text.Alpha(0.85)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	badgeDot  = s.Of(s.Position(s.Absolute), s.Top(-2), s.Right(-2), s.Width(8), s.Height(8), s.Radius(4), s.BorderWidth(2), s.BorderColor(s.Palette.Background))
	cardKeys  = s.Of(theme.Text3XS, s.TextColor(s.Palette.TextMuted), s.Opacity(0), s.GroupHover(s.Opacity(1)))
	openedDot = s.Of(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Text.Alpha(0.45)))
	cardTitle = s.Of(theme.TextXS, s.FontWeight(s.Medium), s.SingleLine(true), s.TextColor(s.Palette.Text))
	// A script's tag: rounded bg-muted px-1 py-0.5 text-[10px], muted.
	scriptTag = s.Of(s.FontSize(10), s.FixedLineHeight(14), s.Padding(2, 4), s.Radius(theme.RadiusSM), s.Background(theme.Muted), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	cardBadge = s.Of(theme.Text3XS, s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	// The servers: gap-1 in a rounded-xl card, p-1.5; each row h-8 gap-2 px-2.5.
	serverList = s.Of(s.Gap(4), s.Padding(6), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card))
	serverRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(8), s.Padding(0, 10), s.Radius(theme.RadiusLG), theme.TextXS, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	chips      = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6))
	chip       = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MaxWidth(s.Fill), s.Padding(4, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), theme.TextXS, s.TextColor(s.Palette.Text.Alpha(0.9)), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
)

// codeExtensions are endings of file names, not of domains, as the web's
// browser/url.ts lists them.
var codeExtensions = strings.Fields("ts tsx js jsx mjs cjs go py rs kt java c cc cpp h hpp cs rb php swift css scss less html htm xml svg json yaml yml toml ini " +
	"md txt proto sql sh bash zsh fish lock env vue svelte astro gradle kts png jpg jpeg gif webp")

var (
	httpURL  = regexp.MustCompile(`(?i)^https?://`)
	portURL  = regexp.MustCompile(`^:\d{2,5}(/.*)?$`)
	loopback = regexp.MustCompile(`(?i)^(localhost|127\.0\.0\.1)(:\d{1,5})?(/.*)?$`)
	tldRe    = regexp.MustCompile(`^[a-z]{2,12}$`)
	hostRe   = regexp.MustCompile(`^[a-zA-Z0-9.-]+$`)
)

// launcherURL is the URL typed in the launcher, "" when it reads as the
// search of a file (parseLauncherUrl).
func launcherURL(raw string) string {
	q := strings.TrimSpace(raw)
	switch {
	case q == "" || strings.ContainsAny(q, " \t\n\r"):
		return ""
	case httpURL.MatchString(q):
		return q
	case portURL.MatchString(q):
		return "http://127.0.0.1" + q
	case loopback.MatchString(q):
		return "http://" + q
	}
	host, _, _ := strings.Cut(q, "/")
	host, _, _ = strings.Cut(host, ":")
	dot := strings.LastIndex(host, ".")
	if dot <= 0 || dot == len(host)-1 {
		return ""
	}
	tld := strings.ToLower(host[dot+1:])
	if !tldRe.MatchString(tld) || slices.Contains(codeExtensions, tld) || !hostRe.MatchString(host) {
		return ""
	}
	return "https://" + q
}

// hit is a file a search found, and the characters of its path matched.
type hit struct {
	path    string
	matched []int
}

// charPositions are the characters at the byte offsets of path.
func charPositions(path string, offsets []int32) []int {
	var out []int
	i := 0
	for off := range path {
		if slices.Contains(offsets, int32(off)) {
			out = append(out, i)
		}
		i++
	}
	return out
}

func baseName(path string) string { return path[strings.LastIndex(path, "/")+1:] }

func dirName(path string) string { return path[:max(0, strings.LastIndex(path, "/"))] }

// launcher is the "new tab" launcher of the panes (NewTabLauncher): a file
// search, which takes a URL too, cards opening each pane, and the files
// open lately.
func launcher(p Props, hooks Hooks) {
	ps := Use()
	c := ui.Current()
	rpc := p.Act.Scope()
	wsKey := p.WsKey()
	query := ui.NewSignal("")
	hits := ui.NewSignalFunc[[]hit](nil, nil)
	active := ui.NewSignal(0)
	q := func() string { return strings.TrimSpace(query.Get()) }
	url := ui.NewMemo(func() string { return launcherURL(q()) })
	// A word typed in one go searches once, as the typing stops.
	wait, cancel := func() {}, func() {}
	ui.Watch(q, func(text, _ string) {
		wait()
		cancel()
		if text == "" {
			hits.Set(nil)
			return
		}
		wait = c.After(searchWait, func() {
			var got []hit
			cancel = rpc.Do(func(ctx context.Context) error {
				res, err := p.Act.Node(p.Key.Node).Files.SearchFiles(ctx, &nodev1.SearchFilesRequest{
					Workspace: p.Session.Info.Peek().GetWorkspace(), Query: text, Limit: searchLimit,
				})
				for _, m := range res.GetMatches() {
					if !m.GetDirectory() {
						got = append(got, hit{m.GetPath(), charPositions(m.GetPath(), m.GetPositions())})
					}
				}
				return err
			}, func(err error) {
				if err != nil {
					p.M.Report(err)
					return
				}
				hits.Set(got)
				active.Set(0)
			})
		})
	})
	ui.OnCleanup(func() { wait() })
	current := func() int { return min(active.Get(), max(0, len(hits.Get())-1)) }
	openFile := func(path string) { ps.OpenFile(p.Scope, wsKey, path, 0) }
	openURL := func() { hooks.OpenURL(p, url.Peek()) }
	feeds := feeds{servers: func() []Server { return nil }, knowledge: func() string { return "" }}
	if hooks.Knowledge != nil {
		feeds.knowledge = hooks.Knowledge(p)
	}
	if hooks.Servers != nil {
		feeds.servers = hooks.Servers(p)
	}

	ui.ScrollView().Style(launcherPage, s.Padding(func() s.Edges {
		if c.Size().Get().Width >= 640 {
			return s.Pad(32, 28)
		}
		return s.Pad(32, 20)
	})).Children(func() {
		ui.Column().Style(launcherBody).Children(func() {
			ui.Row().Style(searchBox).Children(func() {
				icon.Of(icon.Search, 16).Style(s.TextColor(s.Palette.TextMuted))
				ui.TextInput(query).Placeholder("搜索文件或输入 URL…").OnTextKey(func(ev ui.TextKey) bool {
					n := len(hits.Peek())
					switch {
					case ev.Key == ui.KeyEnter && url.Peek() != "" && n == 0:
						openURL()
					case n == 0:
						return false
					case ev.Key == ui.KeyDown:
						active.Set((current() + 1) % n)
					case ev.Key == ui.KeyUp:
						active.Set((current() + n - 1) % n)
					case ev.Key == ui.KeyEnter && url.Peek() != "":
						openURL()
					case ev.Key == ui.KeyEnter:
						openFile(hits.Peek()[current()].path)
					default:
						return false
					}
					return true
				}).Label("搜索文件或输入 URL").AutoFocus().Style(searchInput)
			})
			ui.Show(func() bool { return q() != "" }, func() {
				ui.Column().Style(resultsBox).Role(ui.RoleList).Label("搜索结果").Children(func() {
					ui.Show(func() bool { return url.Get() != "" }, func() {
						ui.Row().Style(urlRow).OnClick(openURL).Children(func() {
							icon.Of(icon.Globe, 14).Style(s.TextColor(s.Palette.Accent))
							ui.Text("在浏览器中打开").Style(nameText)
							ui.Text(url.Get).Style(dirText)
						})
					})
					ui.Show(func() bool { return len(hits.Get()) == 0 && url.Get() == "" }, func() {
						ui.Text("没有匹配的文件").Style(noMatch)
					})
					ui.For(hits, func(h hit) string { return h.path }, func(h hit) {
						i := func() int { return slices.IndexFunc(hits.Get(), func(x hit) bool { return x.path == h.path }) }
						ui.Row().Style(resultRow, s.When(func() bool { return current() == i() }, resultActive)).Label(h.path).
							OnHover(func(in bool) {
								if in {
									active.Set(i())
								}
							}).OnClick(func() { openFile(h.path) }).Children(func() {
							icon.Seti(h.path, 14, 14)
							fileName(h)
							ui.Text(dirName(h.path)).Style(dirText)
						})
					})
				})
			}, func() { quick(p, ps, hooks, wsKey, openFile, feeds) })
		})
	})
}

// fileName is a hit's name, its matched characters marked.
func fileName(h hit) {
	name := baseName(h.path)
	start := utf8.RuneCountInString(h.path) - utf8.RuneCountInString(name)
	ui.RichText(func() {
		i := 0
		for _, r := range name {
			if slices.Contains(h.matched, start+i) {
				ui.Text(string(r)).Style(matched)
			} else {
				ui.Text(string(r))
			}
			i++
		}
	}).Style(nameText)
}

// quick is what the launcher offers before anything is typed: a card for
// each pane, and the files open lately.
func quick(p Props, ps *layout.Panes, hooks Hooks, wsKey string, openFile func(string), feeds feeds) {
	c := ui.Current()
	gits := git.For(p.M, p.Act)
	info := p.Session.Info.Peek()
	tree := gits.Cached(git.Key{Node: p.Key.Node, Workspace: info.GetWorkspace(), Worktree: info.GetWorktreePath()})
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Text("快速打开").Style(sectionHead)
		ui.Box().Style(cards, s.Columns(func() s.TrackList {
			if c.Size().Get().Width >= 640 {
				return s.Repeat(3, s.Fr(1))
			}
			return s.Repeat(2, s.Fr(1))
		})).Children(func() {
			for _, kind := range quickOpen {
				pane := Panes[kind]
				ui.Column().Group().Style(card).Label(pane.Title).OnClick(func() { ps.Open(p.Scope, kind) }).Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
						ui.Box().Style(cardIcon).Children(func() {
							icon.Of(pane.Icon, 16)
							ui.Box().Style(badgeDot, s.Background(func() s.Color { return badgeOf(p, ps, tree, wsKey, kind, feeds).dot })).
								Hidden(func() bool { return badgeOf(p, ps, tree, wsKey, kind, feeds).dot == (s.Color{}) })
						})
						ui.Row().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
							ui.Text(func() string { return keys.Label(keys.KeysOf(pane.Command)) }).Style(cardKeys)
							ui.Box().Style(openedDot).Tooltip("已打开").Hidden(func() bool { return !layout.IsOpen(ps.Layout(p.Scope), kind) })
						})
					})
					ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
						ui.Text(pane.Title).Style(cardTitle)
						ui.Text(func() string { return badgeOf(p, ps, tree, wsKey, kind, feeds).text }).Style(cardBadge).
							Hidden(func() bool { return badgeOf(p, ps, tree, wsKey, kind, feeds).text == "" })
					})
				})
			}
		})
	})
	ui.Show(func() bool { return len(ps.Files(wsKey).Tabs) > 0 }, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text("最近打开的文件").Style(sectionHead)
			ui.Row().Style(chips).Children(func() {
				ui.For(func() []string {
					tabs := ps.Files(wsKey).Tabs
					recent := slices.Clone(tabs[max(0, len(tabs)-recentFiles):])
					slices.Reverse(recent)
					return recent
				}, func(path string) string { return path }, func(path string) {
					ui.Row().Style(chip).Label(path).Tooltip(path).OnClick(func() { openFile(path) }).Children(func() {
						icon.Seti(path, 14, 14)
						ui.Text(baseName(path)).Style(s.SingleLine(true))
					})
				})
			})
		})
	})
	// The workspace's scripts, when it has any.
	if hooks.Scripts != nil {
		if scripts := hooks.Scripts(p); len(scripts) > 0 {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text("工作区脚本").Style(sectionHead)
				ui.Row().Style(chips).Children(func() {
					for _, sc := range scripts {
						ui.Row().Style(chip).Label(sc.Name).Tooltip(sc.Command).OnClick(sc.Run).Children(func() {
							icon.Of(sc.Icon, 14).Style(s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							ui.Text(sc.Name).Style(s.SingleLine(true))
							if sc.Source != "" {
								ui.Text(sc.Source).Style(scriptTag)
							}
						})
					}
				})
			})
		}
	}
	// The servers of the node, to open in the browser pane.
	ui.Show(func() bool { return len(feeds.servers()) > 0 }, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text("开发服务器").Style(sectionHead)
			ui.Column().Style(serverList).Children(func() {
				ui.For(feeds.servers, func(srv Server) string { return strconv.Itoa(srv.Port) + srv.Name }, func(srv Server) {
					ui.Row().Style(serverRow).Label(srv.Name).OnClick(func() { hooks.OpenServer(p, srv) }).Children(func() {
						icon.Of(icon.Globe, 14).Style(s.TextColor(theme.Subtle), s.NoShrink(true))
						ui.Text(srv.Name).Style(s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.Text))
						if srv.Name != ":"+strconv.Itoa(srv.Port) {
							ui.Text(":"+strconv.Itoa(srv.Port)).Style(theme.Mono, s.TextColor(s.Palette.TextMuted), s.NoShrink(true), s.FontFeatures("tnum"))
						}
						if srv.Secondary != "" {
							ui.Text(srv.Secondary).Style(s.Margin(0, 0, 0, s.AutoMargin), s.MinWidth(0), s.SingleLine(true), theme.Text2XS, s.TextColor(s.Palette.TextMuted))
						}
					})
				})
			})
		})
	})
}

// count is what fn counts of the session's node.
func count(p Props, fn func(*state.Node) int) int {
	for _, n := range p.M.Nodes.Get() {
		if n.ID == p.Key.Node {
			return fn(n)
		}
	}
	return 0
}

// feeds are what the launcher follows of the world around the panes: the
// dev servers listening, and the words of the knowledge's badge.
type feeds struct {
	servers   func() []Server
	knowledge func() string
}

// badge is what a card tells of its pane: a dot of a color, and words.
type badge struct {
	dot  s.Color
	text string
}

// badgeOf is a card's badge, bound to what it reads.
func badgeOf(p Props, ps *layout.Panes, tree *git.Tree, wsKey string, kind layout.Kind, feeds feeds) badge {
	info := p.Session.Info.Peek()
	switch kind {
	case layout.Diff:
		st := tree.Status.Get()
		switch {
		case len(st.GetFiles()) == 0:
		case st.GetInsertions() > 0 || st.GetDeletions() > 0:
			return badge{s.Palette.Warning, fmt.Sprintf("+%d −%d", st.GetInsertions(), st.GetDeletions())}
		default:
			return badge{s.Palette.Warning, fmt.Sprintf("%d 个文件", len(st.GetFiles()))}
		}
	case layout.Tasks:
		if n := count(p, func(n *state.Node) int {
			c := 0
			for _, t := range n.Tasks.Get() {
				if strings.HasPrefix(t.Name, info.GetName()+"/") && t.Info.Get().GetState() == nodev1.TaskState_TASK_STATE_RUNNING {
					c++
				}
			}
			return c
		}); n > 0 {
			return badge{theme.Info, fmt.Sprintf("%d 运行中", n)}
		}
	case layout.Terminal:
		if n := count(p, func(n *state.Node) int {
			c := 0
			for _, t := range n.Terminals.Get() {
				if v := t.Info.Get(); v.GetDocked() && v.GetWorkspace() == info.GetWorkspace() && v.GetState() == nodev1.TerminalState_TERMINAL_STATE_RUNNING {
					c++
				}
			}
			return c
		}); n > 0 {
			return badge{s.Palette.Success, fmt.Sprintf("%d 活跃", n)}
		}
	case layout.Browser:
		if n := count(p, func(n *state.Node) int { return len(n.BrowserTabs.Get()) }); n > 0 {
			return badge{text: fmt.Sprintf("%d 个标签", n)}
		}
	case layout.Services:
		if n := len(feeds.servers()); n > 0 {
			return badge{s.Palette.Success, fmt.Sprintf("%d 个服务", n)}
		}
	case layout.Files:
		if n := len(ps.Files(wsKey).Tabs); n > 0 {
			return badge{text: fmt.Sprintf("%d 个标签", n)}
		}
	case layout.Knowledge:
		if text := feeds.knowledge(); text != "" {
			return badge{theme.Info, text}
		}
	}
	return badge{}
}
