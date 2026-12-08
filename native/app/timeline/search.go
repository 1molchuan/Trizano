package timeline

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// searchWait is how long typing rests before the node is asked
// (SEARCH_DEBOUNCE_MS): fast typing does not flood it.
const searchWait = 200 * time.Millisecond

// searchable is the text of an item the search looks in; streamed is its
// field that deltas append to.
func searchable(it *nodev1.Item, streamed string) string {
	switch b := it.GetBody().(type) {
	case *nodev1.Item_User:
		return b.User.GetText()
	case *nodev1.Item_Text, *nodev1.Item_Reasoning:
		return streamed
	case *nodev1.Item_Tool:
		t := b.Tool
		sub := ""
		if d := t.GetSubagent(); d != nil {
			sub = d.GetSubagentType() + " " + d.GetPrompt() + " " + d.GetProgress()
		}
		return strings.Join([]string{t.GetTitle(), t.GetName(), streamed, t.GetOutputTail(), t.GetShell().GetCommand(), sub}, " ")
	case *nodev1.Item_Notice:
		return b.Notice.GetText()
	case *nodev1.Item_Prompt:
		return b.Prompt.GetTitle() + " " + b.Prompt.GetBody()
	case *nodev1.Item_Discussion:
		return b.Discussion.GetParticipantName() + " " + b.Discussion.GetStance() + " " + b.Discussion.GetText()
	}
	return ""
}

// searchMatches are the items holding the query, in timeline order
// (searchMatches). Thoughts the timeline leaves out are not searched, but
// a subagent's own, which its overlay shows.
func searchMatches(items []*state.Item, query string, showReasoning bool) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var ids []string
	for _, it := range items {
		v := it.Value.Get()
		if !showReasoning && v.GetParentToolId() == "" && v.GetReasoning() != nil {
			continue
		}
		if strings.Contains(strings.ToLower(searchable(v, it.Text.Get())), q) {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

// merged are the hits of the loaded items, the local ones and the node's,
// after those in the turns not loaded (MergedSearch).
type merged struct {
	// all is earlier then matches; matches are loaded, in timeline order;
	// earlier are in turns not loaded.
	all, matches, earlier []string
}

func mergeMatches(items []string, local, remote []string, earlier int) merged {
	matched := map[string]bool{}
	for _, id := range local {
		matched[id] = true
	}
	var out merged
	for _, id := range remote {
		if slices.Contains(items, id) {
			matched[id] = true
		} else if earlier > 0 {
			out.earlier = append(out.earlier, id)
		}
	}
	for _, id := range items {
		if matched[id] {
			out.matches = append(out.matches, id)
		}
	}
	out.all = append(slices.Clone(out.earlier), out.matches...)
	return out
}

// searchStep is the hit a step goes to, whose turns may need loading.
type searchStep struct {
	id        string
	index     int
	needsLoad bool
}

// stepSearch is the next hit, or the one before, across all of them.
func stepSearch(m merged, idx, delta int) (searchStep, bool) {
	total := len(m.all)
	if total == 0 {
		return searchStep{}, false
	}
	index := (idx + delta + total) % total
	if idx < 0 {
		index = total - 1
		if delta > 0 {
			index = 0
		}
	}
	return searchStep{m.all[index], index, index < len(m.earlier)}, true
}

// selectedHit is the hit chosen, by its item, and the place it had.
type selectedHit struct {
	id string
	at int
}

// matchIndex is the chosen hit's place among the hits; once it is gone,
// the place it had, kept within them; -1 for none.
func matchIndex(matches []string, sel *selectedHit) int {
	if sel == nil || len(matches) == 0 {
		return -1
	}
	if at := slices.Index(matches, sel.id); at >= 0 {
		return at
	}
	return min(sel.at, len(matches)-1)
}

var (
	// The bar (TimelineSearchBar): top-2 right-4, w-72, a card at 95%.
	searchBar = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(16), s.ZIndex(30), s.Width(288), s.MaxWidth(s.Percent(100)),
		s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card.Alpha(0.95)), theme.ShadowPanel)
	searchRow   = s.Of(s.Gap(4), s.Padding(6, 10))
	searchInput = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(16), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent),
		s.Shadow([]s.BoxShadow{}), s.Focused(s.Shadow([]s.BoxShadow{})), theme.TextXS, s.PlaceholderColor(theme.Placeholder))
	searchCount = s.Of(s.FontSize(11), muted, s.NoShrink(true), s.FontFeatures("tnum"))
	iconXS      = s.Of(theme.Ghost, theme.ButtonIconXS, s.NoShrink(true), s.Disabled(s.Opacity(0.64), s.Cursor(s.CursorDefault)))
	searchFoot  = s.Of(s.Padding(4, 10), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider.Alpha(0.6)))
	earlierHits = s.Of(s.Gap(6), s.Width(s.Fill), s.Justify(s.Start), theme.TextXS, muted, pointer, s.Hover(s.TextColor(s.Palette.Text)), s.Disabled(s.Cursor(s.CursorDefault)))
	searchError = s.Of(s.FontSize(11), s.TextColor(theme.DestructiveForeground))
)

// remoteHits are what the node answered a query with, or why not.
type remoteHits struct {
	query     string
	reasoning bool
	ids       []string
	loading   bool
	err       string
}

// searchBar is the search in the conversation: typing searches what is
// loaded, and in a while the node too for what the brief items cut;
// Enter and the arrows step through the hits, which scroll into view.
func (v *view) searchBar(open *ui.Signal[bool]) {
	query := ui.NewSignal("")
	trimmed := func() string { return strings.TrimSpace(query.Get()) }
	remote := ui.NewSignalFunc(remoteHits{}, nil)
	loadingEarlier, loadErr := ui.NewSignal(false), ui.NewSignal("")
	selected := ui.NewSignalFunc[*selectedHit](nil, nil)
	pending := ""

	wait, cancel := func() {}, func() {}
	ui.OnCleanup(func() { wait(); cancel() })
	ui.Watch(func() [3]any { return [3]any{open.Get(), trimmed(), v.set.ShowReasoning.Get()} }, func(k, _ [3]any) {
		wait()
		cancel()
		q, reasoning := k[1].(string), k[2].(bool)
		if !k[0].(bool) || q == "" {
			remote.Set(remoteHits{reasoning: reasoning})
			return
		}
		remote.Set(remoteHits{query: q, reasoning: reasoning, loading: true})
		wait = v.c.After(searchWait, func() {
			var ids []string
			cancel = v.scope.Do(func(ctx context.Context) error {
				res, err := v.act.Node(v.key.Node).Sessions.SearchItems(ctx, &nodev1.SearchItemsRequest{Session: "sessions/" + v.key.Session, Query: q, Reasoning: reasoning})
				ids = res.GetItemIds()
				return err
			}, func(err error) {
				if err != nil {
					remote.Set(remoteHits{query: q, reasoning: reasoning, err: toast.Message(err)})
					return
				}
				remote.Set(remoteHits{query: q, reasoning: reasoning, ids: ids})
			})
		})
	})
	current := func() remoteHits {
		r := remote.Get()
		if r.query != trimmed() || r.reasoning != v.set.ShowReasoning.Get() {
			return remoteHits{}
		}
		return r
	}
	ids := ui.NewMemoFunc(func() []string {
		var out []string
		for _, it := range v.t.Items.Get() {
			out = append(out, it.ID)
		}
		return out
	}, slices.Equal)
	m := ui.NewMemoFunc(func() merged {
		local := searchMatches(v.t.Items.Get(), query.Get(), v.set.ShowReasoning.Get())
		return mergeMatches(ids.Get(), local, current().ids, v.t.Earlier.Get())
	}, func(a, b merged) bool { return slices.Equal(a.all, b.all) && len(a.earlier) == len(b.earlier) })
	idx := func() int {
		if len(m.Get().matches) == 0 {
			return -1
		}
		return matchIndex(m.Get().all, selected.Get())
	}
	choose := func(id string) {
		selected.Set(&selectedHit{id, slices.Index(m.Peek().all, id)})
		v.jump(id, false)
	}
	// A new query chooses its first hit loaded.
	ui.Watch(func() [2]any { return [2]any{query.Get(), open.Get()} }, func(k, _ [2]any) {
		pending = ""
		loadErr.Set("")
		selected.Set(nil)
		if first := m.Peek().matches; len(first) > 0 {
			selected.Set(&selectedHit{first[0], slices.Index(m.Peek().all, first[0])})
			if k[1].(bool) {
				v.jump(first[0], false)
			}
		}
	})
	// Hits that come later, as the node's or the turns loaded for one,
	// choose the hit waited for, or the first.
	ui.WatchFunc(func() [3]any { return [3]any{m.Get(), open.Get(), selected.Get()} }, func(k, _ [3]any) {
		hits := k[0].(merged)
		if !k[1].(bool) {
			return
		}
		if pending != "" && slices.Contains(hits.matches, pending) {
			target := pending
			pending = ""
			choose(target)
			return
		}
		if k[2].(*selectedHit) == nil && len(hits.matches) > 0 {
			choose(hits.matches[0])
		}
	}, nil)
	// The load of the turns before settles as they come, or fail to.
	ui.WatchFunc(func() any { return [2]any{v.t.Earlier.Get(), v.m.Failure.Get()} }, func(k, _ any) {
		if !loadingEarlier.Peek() {
			return
		}
		loadingEarlier.Set(false)
		if err := k.([2]any)[1]; err != nil && v.t.Earlier.Peek() > 0 {
			pending = ""
			loadErr.Set(toast.Message(err.(error)))
		}
	}, nil)
	loadAndJump := func(id string) {
		if loadingEarlier.Peek() {
			return
		}
		pending = id
		loadErr.Set("")
		loadingEarlier.Set(true)
		v.act.LoadEarlier(v.key)
	}
	step := func(delta int) {
		if loadingEarlier.Peek() {
			return
		}
		next, ok := stepSearch(m.Peek(), ui.Untrack(idx), delta)
		if !ok {
			return
		}
		loadErr.Set("")
		if next.needsLoad {
			loadAndJump(next.id)
			return
		}
		selected.Set(&selectedHit{next.id, next.index})
		v.jump(next.id, false)
	}
	close := func() { open.Set(false) }

	ui.Show(open, func() {
		overlay.Use(overlay.Bar, close, v.focused)
		ui.Column().Style(searchBar).Role(ui.RoleGroup).Label("会话内搜索").Children(func() {
			ui.Row().Style(searchRow).Children(func() {
				icon.Of(icon.Search, 14).Style(muted, s.NoShrink(true))
				in := ui.TextInput(query).Placeholder("在当前会话中查找…").OnTextKey(func(ev ui.TextKey) bool {
					if ev.Key != ui.KeyEnter {
						return false
					}
					if ev.Mods&ui.Shift != 0 {
						step(-1)
					} else {
						step(1)
					}
					return true
				})
				in.SetTextSelection(0, len([]rune(query.Peek())))
				in.AutoFocus().Label("在当前会话中查找").Style(searchInput)
				ui.Show(func() bool { return current().loading || loadingEarlier.Get() }, func() { icon.Spinner(12, "加载中").Style(muted, s.NoShrink(true)) })
				ui.Text(func() string { return fmt.Sprintf("%d/%d", idx()+1, len(m.Get().all)) }).Style(searchCount).Hidden(func() bool { return query.Get() == "" })
				none := func() bool { return len(m.Get().all) == 0 || loadingEarlier.Get() }
				ui.Button("").Label("上一处").Style(iconXS).Disabled(none).OnClick(func() { step(-1) }).Children(func() { icon.Of(icon.ChevronUp, 14) })
				ui.Button("").Label("下一处").Style(iconXS).Disabled(none).OnClick(func() { step(1) }).Children(func() { icon.Of(icon.ChevronDown, 14) })
				ui.Button("").Label("关闭搜索").Style(iconXS).OnClick(close).Children(func() { icon.Of(icon.X, 14) })
			})
			ui.Show(func() bool { return len(m.Get().earlier) > 0 }, func() {
				ui.Column().Style(searchFoot).Children(func() {
					ui.ButtonBase().Style(earlierHits).Disabled(loadingEarlier).OnClick(func() {
						e := m.Peek().earlier
						loadAndJump(e[len(e)-1])
					}).Children(func() {
						ui.Show(loadingEarlier, func() {
							icon.Spinner(12, "加载中").Style(s.NoShrink(true))
							ui.Text("正在加载更早的轮次…").Style(oneLine)
						}, func() {
							ui.Text(func() string { return fmt.Sprintf("更早的轮次里还有 %d 处", len(m.Get().earlier)) }).Style(oneLine)
						})
					})
				})
			})
			ui.Show(func() bool { return current().err != "" }, func() {
				ui.Text(func() string { return "全文搜索失败：" + current().err }).Style(searchFoot, searchError)
			})
			ui.Show(func() bool { return loadErr.Get() != "" }, func() {
				ui.Text(func() string { return "加载更早的轮次失败：" + loadErr.Get() }).Style(searchFoot, searchError)
			})
		})
	})
	ui.Show(v.focused, func() { keys.Handle(keys.SessionSearch, func() { open.Set(!open.Peek()) }) })
}
