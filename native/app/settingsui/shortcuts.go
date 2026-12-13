package settingsui

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
)

// The shortcuts (the web's KeybindingSettings, which only lists them): the
// actions of package keys' table in their groups, which start folded and
// open as the search finds something in them, each with its keys, which a
// press records anew. What the user changed is a device setting
// (settings.Keybindings), which the table follows.

// inBrowser says the page is in a browser, which keeps some keys to itself:
// a var for the tests to take one.
var inBrowser = runtime.GOOS == "js"

var (
	// Above the groups: the search, and the switch of the changed ones; gap-3,
	// wrapping when narrow. The search is a field holding its icon, the words
	// or the keys searched, and the toggle of searching by keys.
	keysTools  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Wrap(true))
	keysSearch = s.Of(theme.Field, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(220), s.Padding(0, 4, 0, 10))
	keysInput  = s.Of(s.Grow(1), s.MinWidth(0), s.PlaceholderColor(s.Palette.TextMuted.Alpha(0.72)))
	keysCatch  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0), s.Height(s.Fill))
	keysToggle = s.Of(theme.Ghost, theme.ButtonIconXS, muted)
	keysOn     = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	onlyBox    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true), theme.TextSM)
	// A group's count beside its name: text-xs muted.
	groupCount = s.Of(theme.TextXS, muted)
	// An action's row: min-h-10 py-1.5 gap-3, text-sm; its keys at its end.
	actionRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.MinHeight(40), s.PaddingY(6), theme.TextSM)
	actionName = s.Of(s.Grow(1), s.Shrink(1), s.MinWidth(0))
	// The keys, a button: min-h-7 rounded-md p-0.5 px-1, gap-1.5, on
	// bg-accent hovered; "未设置" text-xs muted; keys another action takes
	// first at half opacity.
	keysButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinHeight(28), s.Padding(2, 4), s.Radius(theme.RadiusMD), s.BorderWidth(0),
		s.Background(s.Transparent), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	unsetKeys = s.Of(theme.TextXS, muted)
	// The strokes of a chord: gap-2 between their caps.
	chordGap = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	lostKeys = s.Opacity(0.5)
	// The recorder: a field ringed as focused, h-7, at least w-44, text-xs.
	recorderBox = s.Of(theme.Field, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(28), s.MinWidth(176), s.Padding(0, 8), s.NoShrink(true), theme.TextXS,
		s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Focus.Alpha(0.24)}))
	// What a conflict asks, and what a browser may keep, under the row:
	// rounded-lg on the warning's surface, px-3 py-2 gap-2, text-xs.
	keysNote = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.Padding(8, 12), s.Margin(0, 0, 8, 0), s.Radius(theme.RadiusLG),
		s.Background(theme.WarningSurface), s.TextColor(theme.WarningForeground), theme.TextXS)
	warnMark = s.Of(s.TextColor(s.Palette.Warning), s.NoShrink(true))
)

// shortcuts is the page: what it searches, and the action whose keys are
// being recorded.
type shortcuts struct {
	p     *page
	query *ui.Signal[string]
	// byKeys says the search takes the keys pressed, stroke the one last
	// pressed, as keys.Record writes it.
	byKeys *ui.Signal[bool]
	stroke *ui.Signal[string]
	only   *ui.Signal[bool]
	// editing is the action recorded, "" for none; strokes what was pressed
	// for it, asking the actions the keys are in conflict with, which a
	// question asks about.
	editing *ui.Signal[keys.Command]
	strokes *ui.Signal[[]string]
	asking  *ui.Signal[[]*keys.Action]
}

func keybindings(p *page) {
	k := &shortcuts{p: p, query: ui.NewSignal(""), byKeys: ui.NewSignal(false), stroke: ui.NewSignal(""), only: ui.NewSignal(false),
		editing: ui.NewSignal(keys.Command("")), strokes: ui.NewSignalFunc[[]string](nil, slices.Equal), asking: ui.NewSignalFunc[[]*keys.Action](nil, slices.Equal)}
	pad := pick(p.sm, padWide, padNarrow)
	var groups []string
	members := map[string][]keys.Command{}
	for _, a := range ui.Untrack(keys.Current).Actions {
		if _, ok := members[a.Group]; !ok {
			groups = append(groups, a.Group)
		}
		members[a.Group] = append(members[a.Group], a.ID)
	}
	// The groups of the IDE's menus go after the others, in the menus' order.
	menus := map[string]int{}
	for i, m := range keys.IdeMenus {
		menus[m.Label] = i + 1
	}
	slices.SortStableFunc(groups, func(a, b string) int { return menus[a] - menus[b] })
	p.rows["keybindings"] = ui.Column().Style(s.Gap(12), s.When(p.flashes("keybindings"), flash)).Children(func() {
		ui.Row().Style(sectionHead, s.Margin(0), pad).Children(func() {
			ui.Text("快捷键").Style(sectionTitle)
			button(theme.Ghost, "全部恢复默认", icon.RotateCcw).Style(p.xs()).Disabled(func() bool { return len(keys.Current().User()) == 0 }).OnClick(k.restoreAll)
		})
		ui.Row().Style(keysTools, pad).Children(func() {
			k.search()
			ui.Row().Style(onlyBox).Children(func() {
				toggle(p.shell, k.only, "只看改过的")
				ui.Text("只看改过的")
			})
		})
		ui.Column().Style(cardList).Children(func() {
			for _, g := range groups {
				k.group(g, members[g])
			}
		})
		ui.Show(func() bool {
			t := keys.Current()
			return !slices.ContainsFunc(t.Actions, func(a *keys.Action) bool { return k.matches(t, a.ID) })
		}, func() {
			ui.Column().Style(emptyBox).Children(func() { ui.Text("没有找到快捷键").Style(emptyText) })
		})
	})
}

// search is the field searching by the words of an action or of its keys,
// or by the keys pressed in it while its toggle is on.
func (k *shortcuts) search() {
	ui.Row().Style(keysSearch).Children(func() {
		icon.Of(icon.Search, 14).Style(muted, s.NoShrink(true))
		ui.Show(k.byKeys.Get, func() {
			ui.Box().Style(keysCatch).Focusable().FocusRing(false).AutoFocus().Label("按下要搜索的按键").OnKey(func(ev ui.KeyEvent) bool {
				switch {
				case ev.Mods == 0 && ev.Key == ui.KeyEscape:
					k.byKeys.Set(false)
					k.stroke.Set("")
				case ev.Mods == 0 && ev.Key == ui.KeyTab:
					return false
				case keys.Record(ev) != "":
					k.stroke.Set(keys.Record(ev))
				}
				return true
			}).Children(func() {
				ui.DynamicOn(k.stroke.Get, func(st string) {
					if st == "" {
						ui.Text("按下要搜索的按键…").Style(muted)
						return
					}
					palette.Kbd(st)
				})
			})
		}, func() {
			ui.TextInputBase(k.query).Placeholder("按名称或按键搜索").Label("搜索快捷键").Style(keysInput)
		})
		ui.Button("").Label("按键搜索").Tooltip("按下按键来搜索").Checked(k.byKeys.Get).Style(keysToggle, s.When(k.byKeys.Get, keysOn)).OnClick(func() {
			k.byKeys.Set(!k.byKeys.Peek())
			k.stroke.Set("")
		}).Children(func() { icon.Of(icon.Keyboard, 14) })
	})
}

// filtering reports whether the search, or the switch of the changed ones,
// chooses what shows.
func (k *shortcuts) filtering() bool {
	return strings.TrimSpace(k.query.Get()) != "" || k.stroke.Get() != "" || k.only.Get()
}

// matches reports whether an action shows: changed, while only those show;
// with the key searched; and with the words searched in its name or keys.
func (k *shortcuts) matches(t *keys.Table, id keys.Command) bool {
	if k.only.Get() && !t.Changed(id) {
		return false
	}
	if st := k.stroke.Get(); st != "" && !slices.ContainsFunc(t.Keys(id), func(x *keys.Key) bool { return x.Has(st) }) {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(k.query.Get()))
	return q == "" || strings.Contains(strings.ToLower(t.Action(id).Title), q) || slices.ContainsFunc(t.Keys(id), func(x *keys.Key) bool {
		return strings.Contains(strings.ToLower(keys.Label(x.Keys)), q) || strings.Contains(x.Keys, q)
	})
}

// group is a group's card, folded until opened or searched in, while it
// holds what the search finds.
func (k *shortcuts) group(name string, ids []keys.Command) {
	p := k.p
	open := ui.NewSignal(false)
	shown := func() bool { return open.Get() || k.filtering() }
	hits := func() int {
		t := keys.Current()
		n := 0
		for _, id := range ids {
			if k.matches(t, id) {
				n++
			}
		}
		return n
	}
	pad := pick(p.sm, padWide, padNarrow)
	ui.Show(func() bool { return hits() > 0 }, func() {
		ui.Column().Style(cardBox).Children(func() {
			ui.Row().Style(cardHead, pad).Children(func() {
				ui.Button("").Label(func() string { return pickText(shown(), "收起 ", "展开 ") + name }).Style(cardToggle).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
					icon.Of(icon.ChevronRight, 14).Style(muted, s.NoShrink(true), s.Rotate(func() float32 {
						if shown() {
							return 90
						}
						return 0
					}), ui.Animate(&ui.Transition{Pose: true}))
					ui.Text(name).Style(titleText)
					ui.Text(func() string {
						t := keys.Current()
						changed := 0
						for _, id := range ids {
							if t.Changed(id) {
								changed++
							}
						}
						if k.filtering() || changed == 0 {
							return fmt.Sprintf("%d 项", hits())
						}
						return fmt.Sprintf("%d 项 · 改过 %d 项", len(ids), changed)
					}).Style(groupCount)
				})
			})
			ui.Show(shown, func() {
				ui.Column().Style(cardBody).Dividers(groupRule).Children(func() {
					for _, id := range ids {
						ui.Show(func() bool { return k.matches(keys.Current(), id) }, func() { k.row(id) })
					}
				})
			})
		})
	})
}

// row is an action: its name, its keys or the recorder, restoring its
// defaults while changed, and a mark of its conflicts; under it what the
// keys recorded ask.
func (k *shortcuts) row(id keys.Command) {
	p := k.p
	title := ui.Untrack(keys.Current).Action(id).Title
	editing := func() bool { return k.editing.Get() == id }
	ui.Column().Style(pick(p.sm, padWide, padNarrow)).Children(func() {
		ui.Row().Style(actionRow).Children(func() {
			ui.Text(title).Style(actionName)
			ui.Show(editing, func() { k.recorder(id) }, func() { k.keysOf(id, title) })
			ui.Show(func() bool { return keys.Current().Changed(id) }, func() {
				ui.Button("").Label("恢复默认："+title).Tooltip("恢复默认").Style(theme.Ghost, resetLook).OnClick(func() {
					k.p.set.Keybindings.Set(keys.Current().Restore(id))
				}).Children(func() { icon.Of(icon.Undo2, 12) })
			})
			conflicts := func() string {
				var names []string
				for _, o := range keys.Current().Conflicts(id) {
					names = append(names, "“"+o.Title+"”")
				}
				if len(names) == 0 {
					return ""
				}
				return "与" + strings.Join(names, "、") + "冲突"
			}
			ui.Show(func() bool { return conflicts() != "" }, func() {
				ui.Box().Style(warnMark).Label(conflicts).Tooltip(func() string {
					for _, x := range keys.Current().Keys(id) {
						if x.Lost != nil {
							return conflicts() + "，按下时由“" + x.Lost.Title + "”生效"
						}
					}
					return conflicts() + "，按下时由本项生效"
				}).Children(func() { icon.Of(icon.TriangleAlert, 14) })
			})
		})
		ui.Show(func() bool { return editing() && len(k.asking.Get()) > 0 }, func() { k.ask(id) })
		ui.Show(func() bool { return editing() && inBrowser && keys.BrowserTakes(strings.Join(k.strokes.Get(), " ")) }, func() {
			ui.Row().Style(keysNote).Children(func() {
				icon.Of(icon.TriangleAlert, 14).Style(s.NoShrink(true))
				ui.Text("浏览器可能会拦下这个键")
			})
		})
	})
}

// keysOf is the button of an action's keys, which records new ones.
func (k *shortcuts) keysOf(id keys.Command, title string) {
	// What shows: each key, "-" before one lost to another action.
	shown := func() string {
		var out []string
		for _, x := range keys.Current().Keys(id) {
			out = append(out, map[bool]string{true: "-", false: ""}[x.Lost != nil]+x.Keys)
		}
		return strings.Join(out, "\n")
	}
	ui.Button("").Label("修改“" + title + "”的快捷键").Style(keysButton).OnClick(func() {
		k.editing.Set(id)
		k.strokes.Set(nil)
		k.asking.Set(nil)
	}).Children(func() {
		ui.DynamicOn(shown, func(all string) {
			if all == "" {
				ui.Text("未设置").Style(unsetKeys)
				return
			}
			for i, x := range strings.Split(all, "\n") {
				if i > 0 {
					ui.Text("或").Style(unsetKeys)
				}
				ks, lost := strings.CutPrefix(x, "-")
				ui.Row().Style(s.When(func() bool { return lost }, lostKeys)).Children(func() { caps(ks) })
			}
		})
	})
}

// recorder takes the keys pressed for an action: Escape stops, Backspace
// or Delete takes its keys away, Enter sets what was pressed, a chord of two
// strokes for an action of the editor.
func (k *shortcuts) recorder(id keys.Command) {
	ui.Box().Style(recorderBox).Focusable().FocusRing(false).AutoFocus().Label("录制快捷键").OnFocus(func(in bool) {
		if !in && len(k.asking.Peek()) == 0 {
			k.stop()
		}
	}).OnKey(func(ev ui.KeyEvent) bool {
		switch {
		case ev.Mods == 0 && ev.Key == ui.KeyEscape:
			k.stop()
		case ev.Mods == 0 && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete):
			k.set(id, "")
		case ev.Mods == 0 && ev.Key == ui.KeyEnter:
			if st := k.strokes.Peek(); len(st) > 0 {
				k.confirm(id, strings.Join(st, " "))
			}
		case ev.Mods == 0 && ev.Key == ui.KeyTab:
			return false
		case keys.Record(ev) != "":
			next := []string{keys.Record(ev)}
			if st := k.strokes.Peek(); len(st) == 1 && keys.Current().Action(id).Chords() {
				next = append(slices.Clone(st), next...)
			}
			k.strokes.Set(next)
			k.asking.Set(nil)
		}
		return true
	}).Children(func() {
		ui.DynamicOn(func() string { return strings.Join(k.strokes.Get(), " ") }, func(ks string) {
			if ks == "" {
				ui.Text("按下新的快捷键…").Style(muted)
				return
			}
			caps(ks)
			ui.Text("回车确认").Style(muted)
		})
	})
}

// caps are keys as caps, the strokes of a chord apart.
func caps(ks string) {
	ui.Row().Style(chordGap).Label(keys.Label(ks)).Children(func() {
		for _, st := range strings.Fields(ks) {
			palette.Kbd(st)
		}
	})
}

// confirm sets the keys recorded, or asks first when they are in conflict.
func (k *shortcuts) confirm(id keys.Command, ks string) {
	if c := keys.Current().ConflictsWith(id, ks); len(c) > 0 {
		k.asking.Set(c)
		return
	}
	k.set(id, ks)
}

// ask is the question of a conflict: to use the keys anyway, the other
// actions losing them, or not.
func (k *shortcuts) ask(id keys.Command) {
	names := func() string {
		var out []string
		for _, a := range k.asking.Get() {
			out = append(out, "“"+a.Title+"”")
		}
		return strings.Join(out, "、")
	}
	ui.Row().Style(keysNote).Role(ui.RoleAlert).Children(func() {
		icon.Of(icon.TriangleAlert, 14).Style(s.NoShrink(true))
		ui.Text(func() string { return "与" + names() + "冲突" }).Style(s.FontWeight(s.Medium))
		ui.Text(func() string { return "仍然使用的话，" + names() + "会失去这个键。" }).Style(s.Grow(1), s.MinWidth(0))
		ui.Button("仍然使用").Style(theme.Outline, theme.ButtonXS).OnClick(func() { k.set(id, strings.Join(k.strokes.Peek(), " ")) })
		ui.Button("取消").Style(theme.Ghost, theme.ButtonXS).OnClick(k.stop)
	})
}

// set gives an action keys, none for "", and stops recording.
func (k *shortcuts) set(id keys.Command, ks string) {
	k.p.set.Keybindings.Set(keys.Current().Set(id, ks))
	k.stop()
}

func (k *shortcuts) stop() {
	k.editing.Set("")
	k.strokes.Set(nil)
	k.asking.Set(nil)
}

// restoreAll puts every shortcut back to its default, once confirmed.
func (k *shortcuts) restoreAll() {
	n := 0
	t := keys.Current()
	for _, a := range t.Actions {
		if t.Changed(a.ID) {
			n++
		}
	}
	toast.Confirm(k.p.c, toast.Request{
		Title: "全部快捷键恢复默认？", Description: fmt.Sprintf("改过的 %d 个快捷键都会回到默认的按键。", n), Action: "恢复默认", Destructive: true,
	}, func(yes bool) {
		if yes {
			k.p.set.Keybindings.Set(nil)
		}
	})
}
