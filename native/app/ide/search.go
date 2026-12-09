package ide

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// searchDebounce is how long typing waits for more before it searches
	// (SEARCH_DEBOUNCE_MS), and searchMax how many matches a search asks for
	// (SEARCH_MAX_MATCHES).
	searchDebounce = 180 * time.Millisecond
	searchMax      = 500
	// leadRoom is how far into a matched line its first match may sit before
	// the line is cut at its start, and keepBefore how much of the line stays
	// before the match then.
	leadRoom, keepBefore = 24, 12
)

var (
	// The query's box: mx-2.5 h-7 rounded border bg-background ps-2 pe-1
	// text-[13px], the ring's color once focused, the destructive one on error.
	queryBox = s.Of(row, s.Height(28), s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(0, 4, 0, 8), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(theme.Input),
		s.Background(s.Palette.Background), s.FontSize(13), s.FixedLineHeight(20), s.FocusWithin(s.BorderColor(s.Palette.Focus)))
	queryError = s.BorderColor(s.Palette.Danger)
	queryInput = s.Of(s.Grow(1), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), s.PlaceholderColor(s.Palette.TextMuted))
	// A toggle in it: size-5 rounded; on, the primary's tint and a ring.
	toggleBtn = s.Of(bare, s.Justify(s.Center), s.NoShrink(true), s.Width(20), s.Height(20), s.Radius(theme.RadiusSM), muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	toggleOn  = s.Of(s.Background(s.Palette.Accent.Alpha(0.15)), s.TextColor(s.Palette.Accent), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.4)))
	globInput = s.Of(s.Height(26), s.Padding(0, 8), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background), s.FontSize(12), s.FixedLineHeight(16),
		s.PlaceholderColor(s.Palette.TextMuted.Alpha(0.7)), s.Focused(s.BorderColor(s.Palette.Focus)))
	alertBox = s.Of(s.Margin(0, 10, 6, 10), s.NoShrink(true), s.Padding(4, 8), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.3)), s.Background(theme.ErrorSurface),
		s.FontSize(12), s.FixedLineHeight(16), s.TextColor(theme.DestructiveForeground))
	// A file's row: h-6 gap-1 rounded px-1.5 text-[13px]; a match's: h-[22px]
	// gap-1.5 rounded px-1.5, indented by ps-3.
	fileRow  = s.Of(bare, s.Width(s.Fill), s.Height(24), s.Gap(4), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.FontSize(13), s.FixedLineHeight(20), s.TextAlign(s.Start), hoverable)
	matchRow = s.Of(bare, s.Width(s.Fill), s.Height(22), s.Gap(6), s.Padding(0, 6, 0, 18), s.Radius(theme.RadiusSM), s.TextAlign(s.Start), hoverable)
	lineNo   = s.Of(s.Width(28), s.NoShrink(true), s.TextAlign(s.End), theme.Mono, s.FontSize(11), s.FixedLineHeight(16), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted.Alpha(0.7)))
	hitCount = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), s.Padding(0, 6), s.Radius(999), s.Background(s.Palette.SurfaceHover), theme.Mono, s.FontSize(10), s.FixedLineHeight(16), muted, s.FontFeatures("tnum"))
	hitMark  = s.Of(s.Background(theme.WarningForeground.Alpha(0.3)), s.TextColor(s.Palette.Text))
)

// searchRow is a line of the results: a file with matches, or a match of it.
type searchRow struct {
	group *nodev1.ContentMatchGroup
	match *nodev1.LineMatch
	open  bool
}

func (r searchRow) key() string {
	if r.match == nil {
		return "g:" + r.group.GetPath()
	}
	return "m:" + r.group.GetPath() + ":" + strconv.Itoa(int(r.match.GetLine()))
}

// hits is how many matches a file or a line has.
func hits(g *nodev1.ContentMatchGroup) (n int) {
	for _, m := range g.GetMatches() {
		n += len(m.GetRanges())
	}
	return n
}

// matchSpans is a matched line as the results show it: its leading
// indentation cut, and a line whose first match is far in cut to "…" and the
// last of what comes before it, with each match marked (renderLineMatches).
// The ranges are UTF-8 byte ranges of text.
func matchSpans(text string, ranges []*nodev1.IntRange) []ui.Span {
	lead := len(text) - len(strings.TrimLeft(text, " \t\n\r\f\v"))
	first := lead
	if len(ranges) > 0 {
		first = int(ranges[0].GetStart())
	}
	trim := min(lead, first)
	shift := trim
	if first-trim > leadRoom {
		shift = first - keepBefore
		for shift < len(text) && !utf8.RuneStart(text[shift]) {
			shift++
		}
	}
	var out []ui.Span
	if shift > trim {
		out = append(out, ui.Span{Text: "…"})
	}
	shown := text[shift:]
	cur := 0
	for _, r := range ranges {
		start, end := max(cur, int(r.GetStart())-shift), min(len(shown), int(r.GetEnd())-shift)
		if start >= end {
			continue
		}
		if start > cur {
			out = append(out, ui.Span{Text: shown[cur:start]})
		}
		out = append(out, ui.Span{Text: shown[start:end], Style: hitMark})
		cur = end
	}
	if cur < len(shown) {
		out = append(out, ui.Span{Text: shown[cur:]})
	}
	return out
}

// search is the workspace's content search (SearchView).
func (b *bench) search() {
	query, include, exclude := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	caseOn, wordOn, regexOn, filters := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	type found struct {
		files     []*nodev1.ContentMatchGroup
		truncated bool
	}
	result := ui.NewSignalFunc[*found](nil, nil)
	failure := ui.NewSignal("")
	searching := ui.NewSignal(false)
	collapsed := ui.NewSignalFunc(map[string]bool{}, nil)
	revision := ui.NewSignal(0)
	immediate := false

	type ask struct {
		query, include, exclude string
		caseOn, wordOn, regexOn bool
		revision                int
	}
	var cancel, stop func()
	cancelAll := func() {
		if cancel != nil {
			cancel()
		}
		if stop != nil {
			stop()
		}
	}
	ui.OnCleanup(cancelAll)
	ui.Watch(func() ask {
		return ask{query.Get(), include.Get(), exclude.Get(), caseOn.Get(), wordOn.Get(), regexOn.Get(), revision.Get()}
	}, func(a, _ ask) {
		cancelAll()
		if a.query == "" {
			result.Set(nil)
			failure.Set("")
			searching.Set(false)
			return
		}
		wait := searchDebounce
		if immediate {
			wait = 0
		}
		immediate = false
		searching.Set(true)
		run := func() {
			var res *nodev1.SearchContentResponse
			cancel = b.rpc.Do(func(ctx context.Context) (err error) {
				res, err = b.act.Node(b.node).Files.SearchContent(ctx, &nodev1.SearchContentRequest{Workspace: b.wsName, Query: a.query, Regex: a.regexOn,
					CaseSensitive: a.caseOn, WholeWord: a.wordOn, IncludeGlob: a.include, ExcludeGlob: a.exclude, MaxMatches: searchMax})
				return err
			}, func(err error) {
				searching.Set(false)
				if err != nil {
					failure.Set(toast.Message(err))
					result.Set(nil)
					return
				}
				result.Set(&found{res.GetFiles(), res.GetTruncated()})
				failure.Set("")
				collapsed.Set(map[string]bool{})
			})
		}
		if wait == 0 {
			run()
			return
		}
		timer := time.AfterFunc(wait, func() { b.c.Post(run) })
		stop = func() { timer.Stop() }
	})
	triggerNow := func() {
		if query.Peek() != "" {
			immediate = true
			revision.Set(revision.Peek() + 1)
		}
	}
	allCollapsed := func() bool {
		r := result.Get()
		return r != nil && len(r.files) > 0 && len(collapsed.Get()) == len(r.files)
	}
	hasFilters := func() bool { return strings.TrimSpace(include.Get()) != "" || strings.TrimSpace(exclude.Get()) != "" }
	rows := ui.NewMemoFunc(func() []searchRow {
		r := result.Get()
		if r == nil {
			return nil
		}
		var out []searchRow
		for _, g := range r.files {
			open := !collapsed.Get()[g.GetPath()]
			out = append(out, searchRow{group: g, open: open})
			if open {
				for _, m := range g.GetMatches() {
					out = append(out, searchRow{group: g, match: m})
				}
			}
		}
		return out
	}, slices.Equal[[]searchRow])

	viewHeader("搜索", func() {
		ui.Show(func() bool { return query.Get() != "" }, func() { viewButton(icon.RefreshCw, "刷新", triggerNow) })
		ui.Show(func() bool { r := result.Get(); return r != nil && len(r.files) > 0 }, func() {
			ui.Show(allCollapsed, func() {
				viewButton(icon.ChevronsUpDown, "全部展开", func() { collapsed.Set(map[string]bool{}) })
			}, func() {
				viewButton(icon.ChevronsDownUp, "全部折叠", func() {
					all := map[string]bool{}
					for _, g := range result.Peek().files {
						all[g.GetPath()] = true
					}
					collapsed.Set(all)
				})
			})
		})
		ui.Show(func() bool { return query.Get() != "" || hasFilters() }, func() {
			viewButton(icon.X, "清除搜索结果", func() {
				query.Set("")
				include.Set("")
				exclude.Set("")
			})
		})
	})
	ui.Column().Style(s.NoShrink(true), s.Gap(6), s.Margin(0, 10, 6, 10)).Children(func() {
		ui.Row().Style(row, s.Gap(4)).Children(func() {
			ui.Row().Style(queryBox, s.When(func() bool { return failure.Get() != "" }, queryError)).Children(func() {
				ui.TextInputBase(query).Placeholder("搜索").OnSubmit(triggerNow).Label("搜索内容").Style(queryInput).Focus()
				for _, t := range []struct {
					ic    *ui.SVG
					label string
					on    *ui.Signal[bool]
				}{{icon.CaseSensitive, "区分大小写", caseOn}, {icon.WholeWord, "全字匹配", wordOn}, {icon.Regex, "使用正则表达式", regexOn}} {
					ui.ButtonBase().Label(t.label).Tooltip(t.label).Checked(t.on.Get).Style(toggleBtn, s.When(t.on, toggleOn)).OnClick(func() { t.on.Set(!t.on.Peek()) }).
						Children(func() { icon.Of(t.ic, 14) })
				}
			})
			ui.ButtonBase().Label("包含和排除的文件").Tooltip("包含和排除的文件").Checked(filters.Get).Style(bare, s.Justify(s.Center), s.NoShrink(true), s.Width(28), s.Height(28), s.Radius(theme.RadiusSM), s.Position(s.Relative),
				muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.When(filters, lit)).OnClick(func() { filters.Set(!filters.Peek()) }).Children(func() {
				icon.Of(icon.Ellipsis, 14)
				ui.Show(hasFilters, func() {
					ui.Box().Style(theme.Dot, s.Position(s.Absolute), s.Top(4), s.Right(4), s.Background(s.Palette.Accent))
				})
			})
		})
		ui.Show(filters.Get, func() {
			for _, f := range []struct {
				label, hint string
				v           *ui.Signal[string]
			}{{"包含的文件", "例如 *.go, web/src/**", include}, {"排除的文件", "例如 *_test.go, gen/**", exclude}} {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text(f.label).Style(s.FontSize(11), s.FixedLineHeight(16), muted)
					ui.TextInputBase(f.v).Placeholder(f.hint).OnSubmit(triggerNow).Label(f.label).Style(globInput)
				})
			}
		})
	})
	ui.Show(func() bool { return failure.Get() != "" }, func() { ui.Text(failure).Style(alertBox).Role(ui.RoleAlert) })
	ui.Show(func() bool { return query.Get() == "" && failure.Get() == "" }, func() {
		ui.Text(func() string {
			if k := keys.KeysOf(keys.FilePicker); k != "" {
				return "输入内容在工作区搜索，按文件名查找请用 " + keys.Label(k) + "。"
			}
			return "输入内容在工作区搜索，按文件名查找请用“跳转到文件”。"
		}).Style(muted, s.FontSize(12), s.FixedLineHeight(16), s.Padding(0, 14))
	})
	ui.Show(func() bool {
		return query.Get() != "" && failure.Get() == "" && (searching.Get() || result.Get() != nil)
	}, func() {
		ui.Row().Style(row, s.NoShrink(true), s.Gap(6), s.Padding(0, 12, 4, 12), s.FontSize(11), s.FixedLineHeight(16), muted, s.FontFeatures("tnum")).Children(func() {
			ui.Show(searching.Get, func() { icon.Spinner(12, "正在搜索") })
			ui.Text(func() string {
				r := result.Get()
				switch {
				case r == nil:
					return "正在搜索…"
				case len(r.files) == 0:
					return "没有找到匹配结果"
				}
				total := 0
				for _, g := range r.files {
					total += hits(g)
				}
				out := strconv.Itoa(len(r.files)) + " 个文件中找到 " + strconv.Itoa(total) + " 个结果"
				if r.truncated {
					out += "（已截断）"
				}
				return out
			})
		})
	})
	ui.List(rows, searchRow.key, func(r searchRow, _ ui.ListRow) {
		path := r.group.GetPath()
		if r.match != nil {
			ui.ButtonBase().Label(path + ":" + strconv.Itoa(int(r.match.GetLine()))).Tooltip(path + ":" + strconv.Itoa(int(r.match.GetLine())) + "\n" + r.match.GetText()).Style(matchRow).
				OnClick(func() { b.ps.ShowFile(b.wsKey, path, int(r.match.GetLine())) }).Children(func() {
				ui.Text(strconv.Itoa(int(r.match.GetLine()))).Style(lineNo)
				ui.Spans(matchSpans(r.match.GetText(), r.match.GetRanges())).Style(grow, oneLine, theme.Mono, s.FontSize(12), s.FixedLineHeight(16), s.TextColor(s.Palette.Text.Alpha(0.9)))
			})
			return
		}
		dir, name := path[:max(0, strings.LastIndex(path, "/"))], path[strings.LastIndex(path, "/")+1:]
		ui.ButtonBase().Label(path).Tooltip(path).Checked(func() bool { return r.open }).Style(fileRow).OnClick(func() {
			next := map[string]bool{}
			for k := range collapsed.Peek() {
				next[k] = true
			}
			if next[path] {
				delete(next, path)
			} else {
				next[path] = true
			}
			collapsed.Set(next)
		}).Children(func() {
			icon.Of(icon.ChevronRight, 14).Style(muted, s.NoShrink(true), s.Rotate(func() float32 {
				if r.open {
					return 90
				}
				return 0
			}))
			icon.Seti(path, 14, 13)
			ui.Text(name).Style(s.NoShrink(true), s.FontWeight(s.Medium))
			if dir != "" {
				ui.Text(dir).Style(grow, oneLine, theme.TextXS, muted).TruncateStart()
			}
			ui.Text(strconv.Itoa(hits(r.group))).Style(hitCount)
		})
	}).Label("搜索结果").EstimatedRowHeight(24).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 4, 8, 4))
}
