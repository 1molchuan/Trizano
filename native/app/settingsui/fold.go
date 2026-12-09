package settingsui

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// Cards: what belongs to one machine is folded in a card of its own, a head
// with the machine's name and a line of what it holds, and opens on a press,
// so that a page of many machines starts as a short list. Which cards are
// open is kept on this device. A page whose rows are in cards names how to
// reach one (page.reveal), so that a link to a row opens its card first.

// cardsKey is where this device keeps which cards are open or shut, a line
// "page/card=1" or "=0" each; a card absent follows its default.
const cardsKey = "trizano:settings-cards:v1"

var (
	// A card is a group: the rows' frame without its rows' lines. Its head is
	// a row (py-3, px-3, px-4 from sm) whose title and summary are pressed to
	// open it, and whose actions stand at its end; its body a rule below the
	// head and its own rows between rules.
	cardBox    = groupBox
	cardHead   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), rowBox)
	cardToggle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Auto),
		s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer))
	cardBody = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(groupRule.Color))
	// The line under a card's name: words that wrap, as a row's description.
	cardSummary = s.Of(wrapped, descText)
	// A part of a card's body has a title of its own: a row of the body, its
	// title text-xs font-medium muted, what it explains under it.
	partHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16), s.MinHeight(28), s.PaddingY(8))
	partTitle = s.Of(theme.TextXS, s.FontWeight(s.Medium), muted)
	// The cards of a page: gap-3.
	cardList = s.Gap(12)
)

// foldCard is a machine's, or any one thing's, card.
type foldCard struct {
	// key names it among the page's cards, where its open state is kept.
	key string
	// name is what the head's button, which opens and shuts the card, is named
	// after.
	name string
	// title makes the parts of the head's first line, summary those of the
	// line under it, nil for none; actions stand at the head's end, nil for
	// none.
	title, summary, actions func()
	// body makes the rows that show while it is open.
	body func()
	// count is how many cards the page lists: one alone is open, unless it
	// was shut by hand.
	count func() int
}

func (p *page) fold(c foldCard) {
	open := p.openState(c.key, func() bool { return c.count() == 1 })
	pad := pick(p.sm, padWide, padNarrow)
	ui.Column().Style(cardBox).Children(func() {
		ui.Row().Style(cardHead, pad).Children(func() {
			ui.Button("").Label(func() string { return pickText(open.Get(), "收起 ", "展开 ") + c.name }).Style(cardToggle).OnClick(func() { p.cards[c.key](!open.Peek()) }).Children(func() {
				icon.Of(icon.ChevronRight, 14).Style(muted, s.NoShrink(true), s.Rotate(func() float32 {
					if open.Get() {
						return 90
					}
					return 0
				}), ui.Animate(&ui.Transition{Pose: true}))
				ui.Column().Style(lead, s.Align(s.Start)).Children(func() {
					ui.Row().Style(titleRow, titleText).Children(c.title)
					if c.summary != nil {
						ui.Row().Style(cardSummary).Children(c.summary)
					}
				})
			})
			if c.actions != nil {
				ui.Row().Style(controlBox).Children(c.actions)
			}
		})
		ui.Show(open.Get, func() { ui.Column().Style(cardBody).Dividers(groupRule).Children(c.body) })
	})
}

// openState is whether a card is open, which a press or a link changes and
// this device keeps; until then it is byDefault.
func (p *page) openState(key string, byDefault func() bool) *ui.Signal[bool] {
	full := p.id + "/" + key
	saved, kept := loadCards(p)[full]
	open := ui.NewSignal(saved)
	ui.Watch(byDefault, func(v, _ bool) {
		if !kept {
			open.Set(v)
		}
	})
	p.cards[key] = func(v bool) {
		kept = true
		open.Set(v)
		all := loadCards(p)
		all[full] = v
		var lines []string
		for k, v := range all {
			lines = append(lines, k+"="+map[bool]string{true: "1", false: "0"}[v])
		}
		slices.Sort(lines)
		p.st.Local.Set(cardsKey, strings.Join(lines, "\n"))
	}
	return open
}

func loadCards(p *page) map[string]bool {
	raw, _ := p.st.Local.Get(cardsKey)
	out := map[string]bool{}
	for _, l := range strings.Split(raw, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			out[k] = v == "1"
		}
	}
	return out
}

// part is a titled part of a card's body: its title with what stands at the
// end of it (action, nil for none), and what it explains under it unless
// "". id names it for the links to it.
func (p *page) part(id, title, desc string, action func()) {
	el := ui.Column().Style(rowBox, pick(p.sm, padWide, padNarrow), s.When(p.flashes(id), flash)).Children(func() {
		ui.Row().Style(partHead).Children(func() {
			ui.Text(title).Style(partTitle)
			if action != nil {
				action()
			}
		})
		if desc != "" {
			ui.Text(desc).Style(descText)
		}
	})
	if id != "" {
		p.rows[id] = el
	}
}

// cards is the list of cards of a page (a block's head, then its cards),
// whose title is made as a block's is; id names it for the links to it.
func (p *page) cardsOf(id, title string, action func(), cards func()) {
	el := ui.Column().Style(s.When(p.flashes(id), flash)).Children(func() {
		if title != "" {
			ui.Row().Style(sectionHead, pick(p.sm, padWide, padNarrow)).Children(func() {
				ui.Text(title).Style(sectionTitle)
				if action != nil {
					action()
				}
			})
		}
		ui.Column().Style(cardList).Children(cards)
	})
	if id != "" {
		p.rows[id] = el
	}
}

// online are the machines online, in the sidebar's order.
func (p *page) online() []*state.Node {
	return slices.DeleteFunc(slices.Clone(p.m.Nodes.Get()), func(n *state.Node) bool {
		return n.Info.Get().GetState() != hubv1.NodeState_NODE_STATE_ONLINE
	})
}

// onlineNodes is online as a list that changes only as machines come and go.
func (p *page) onlineNodes() *ui.Memo[[]*state.Node] { return ui.NewMemoFunc(p.online, slices.Equal) }

// cardsOfNodes lists a card for each of the machines, which key their cards
// by id.
func (p *page) cardsOfNodes(list func() []*state.Node, row func(n *state.Node, count func() int)) {
	count := func() int { return len(list()) }
	ui.For(list, func(n *state.Node) *state.Node { return n }, func(n *state.Node) { row(n, count) })
}

// ownerOf finds the machine a row of the cards belongs to by the row's id,
// "<prefix><machine id>" followed by "-" and more or nothing, the longest id
// when machines' ids begin alike; nil for none.
func (p *page) ownerOf(id string, prefixes ...string) *state.Node {
	var found *state.Node
	for _, n := range p.m.Nodes.Peek() {
		for _, pre := range prefixes {
			if rest, ok := strings.CutPrefix(id, pre+n.ID); ok && (rest == "" || rest[0] == '-') && (found == nil || len(n.ID) > len(found.ID)) {
				found = n
			}
		}
	}
	return found
}

// openCard opens a card of the page by its key.
func (p *page) openCard(key string) { p.cards[key](true) }
