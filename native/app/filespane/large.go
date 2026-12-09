package filespane

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// The read-only viewer of a file too large to read whole (LargeTextView):
// it fetches 256 KiB byte chunks with HTTP Range, keeps at most 4 of them
// (~1 MiB) in memory, makes only the lines in view, without wrapping, and
// follows the end of the file while it is shown there.

const (
	// loadMargin is how many lines (~3-4 screens) from a loaded edge the
	// next or the previous chunk is fetched.
	loadMargin = 80
	// followEvery is how often the file's size is asked while its end is
	// shown, balancing the tail's latency against requests of a remote node.
	followEvery = 2 * time.Second
	// tailPad is how far (about two lines) from the bottom still counts as
	// the end for following.
	tailPad = 40
	// verticalPad is the room above the first line and under the last.
	verticalPad = 8
)

var (
	// The bar: shrink-0 flex-wrap gap-x-2.5 border-b bg-sidebar/50 px-3 py-1
	// text-xs muted.
	largeBar    = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(10), s.GapY(4), s.NoShrink(true), s.Padding(4, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(theme.Sidebar.Alpha(0.5)), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	largeNotice = s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	tnum        = s.FontFeatures("tnum")
	// The follow mark: size-1.5 rounded-full bg-primary, with its word.
	followMark = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.TextColor(s.Palette.Accent))
	// The buttons: h-6 rounded px-1.5 text-muted-foreground, bg-accent hovered.
	largeButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// The percent field: h-6 w-12 rounded border px-1.5, text-end text-xs.
	pctField = s.Of(s.Width(48), s.Height(24), s.MinHeight(0), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background), theme.TextXS, s.TextAlign(s.End), tnum,
		s.Focused(s.BorderColor(s.Palette.Focus)))
	// The error: shrink-0 border-b bg-destructive/10 px-3 py-1 text-xs.
	largeError = s.Of(s.NoShrink(true), s.Padding(4, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.Background(s.Palette.Danger.Alpha(0.1)), theme.TextXS, s.TextColor(theme.DestructiveForeground))
	// A numbered line: the number ps-3 pe-4 text-end, muted.
	lineNumber = s.Of(s.NoShrink(true), s.Padding(0, 16, 0, 12), s.TextAlign(s.End), s.TextColor(s.Palette.TextMuted), tnum)
	lineText   = s.Of(s.SingleLine(true), s.NoShrink(true))
)

// chunkWindow is the chunks read, contiguous, how long the file is, and the
// line number of its first line, 0 when it was not read from byte 0.
type chunkWindow struct {
	chunks    []byteChunk
	total     int
	firstLine int
}

func (w *chunkWindow) start() int {
	if len(w.chunks) == 0 {
		return 0
	}
	return w.chunks[0].offset
}

func (w *chunkWindow) end() int {
	if len(w.chunks) == 0 {
		return 0
	}
	return w.chunks[len(w.chunks)-1].end()
}

func (w *chunkWindow) atStart() bool { return w.start() == 0 }
func (w *chunkWindow) atEnd() bool   { return w.end() >= w.total }

// line is a line shown: its place in the list, which holds as the window
// slides, and its number.
type line struct {
	at     int
	number int
	text   string
}

// largeView is one viewer of a file.
type largeView struct {
	c   *ui.Context
	act state.Actions
	rpc state.Scope

	url, downloadURL, notice string
	download                 func()

	win    *ui.Signal[*chunkWindow]
	err    *ui.Signal[string]
	atTail *ui.Signal[bool]
	pct    *ui.Signal[string]
	// slice is the window's lines, and base the place of the first in the
	// list, moved as chunks come and go above.
	slice *ui.Memo[slicedWindow]
	base  int
	feed  *ui.ScrollState
	list  *ui.ListElement[line, int]
	// gen counts the jumps, so that only the last one's answers count; cancel
	// ends the request of the last, and fetching says a chunk is on its way.
	gen      int
	cancel   func()
	fetching bool
	// toScroll is where the list goes as the window it was asked for shows.
	toScroll func()
	stopTail func()
}

// rangeResult is what a Range read answered.
type rangeResult struct {
	offset     int
	bytes      []byte
	total      int
	outOfRange bool
}

var contentRange = regexp.MustCompile(`^bytes (\d+)-(\d+)/(\d+)$`)

// fresh is the address with a query no other request has: a browser answers
// a range it has no use for with the whole file when it holds another range of the
// same address, whatever the request says of its cache.
func fresh(url string) string {
	return fmt.Sprintf("%s&_=%d", url, requests.Add(1))
}

// requests counts the reads, which a clock of milliseconds could not tell apart.
var requests atomic.Int64

// fetchRange reads bytes start to end, both included, of what url addresses
// on the node, through the hub.
func fetchRange(ctx context.Context, act state.Actions, url string, start, end int) (rangeResult, error) {
	hub := act.Hub()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hub.URL+fresh(url), nil)
	if err != nil {
		return rangeResult{}, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("Cache-Control", "no-store")
	res, err := hub.HTTP.Do(req)
	if err != nil {
		return rangeResult{}, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusPartialContent:
		cr := res.Header.Get("Content-Range")
		m := contentRange.FindStringSubmatch(cr)
		if m == nil {
			return rangeResult{}, fmt.Errorf("无效的 Content-Range：%s", cr)
		}
		body, err := io.ReadAll(res.Body)
		offset, _ := strconv.Atoi(m[1])
		total, _ := strconv.Atoi(m[3])
		return rangeResult{offset: offset, bytes: body, total: total}, err
	case http.StatusRequestedRangeNotSatisfiable:
		total := 0
		if m := regexp.MustCompile(`^bytes \*/(\d+)$`).FindStringSubmatch(res.Header.Get("Content-Range")); m != nil {
			total, _ = strconv.Atoi(m[1])
		}
		return rangeResult{total: total, outOfRange: true}, nil
	}
	return rangeResult{}, fmt.Errorf("加载失败（HTTP %d）", res.StatusCode)
}

// fetchTotalSize asks how long the file is.
func fetchTotalSize(ctx context.Context, act state.Actions, url string) (int, error) {
	hub := act.Hub()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, hub.URL+fresh(url), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Cache-Control", "no-store")
	res, err := hub.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return 0, fmt.Errorf("加载失败（HTTP %d）", res.StatusCode)
	}
	n, _ := strconv.Atoi(res.Header.Get("Content-Length"))
	return n, nil
}

func chunkOf(r rangeResult) []byteChunk {
	if len(r.bytes) == 0 {
		return nil
	}
	return []byteChunk{{r.offset, r.bytes}}
}

// largeText shows the file addressed by url, read only (LargeTextView): its
// download is downloadURL, and notice is told in its bar.
func (pn *pane) largeText(url, downloadURL, notice, name string) {
	v := &largeView{c: pn.c, act: pn.p.Act, rpc: pn.p.Act.Scope(), url: url, downloadURL: downloadURL, notice: notice, download: func() { markdown.Download(pn.c, pn.p.Act, name, downloadURL) }, cancel: func() {},
		win: ui.NewSignalFunc[*chunkWindow](nil, nil), err: ui.NewSignal(""), atTail: ui.NewSignal(false), pct: ui.NewSignal(""), feed: ui.NewScrollState(),
		stopTail: func() {}}
	v.slice = ui.NewMemoFunc(func() slicedWindow {
		w := v.win.Get()
		if w == nil {
			return slicedWindow{}
		}
		return sliceChunksToLines(w.chunks, w.atStart(), w.atEnd())
	}, nil)
	ui.OnCleanup(func() { v.gen++; v.cancel(); v.stopTail() })
	v.loadFromStart()
	v.view(pn)
}

// lineHeight is the lines' height, the code font size's 1.5 in whole pixels.
func (pn *pane) lineHeight() float32 {
	return float32(int(float64(pn.set.CodeFontSize.Get())*1.5 + 0.5))
}

// startJump ends what is under way and starts a jump: the places to go on
// are those of the answers of this one.
func (v *largeView) startJump() int {
	v.cancel()
	v.fetching = false
	v.gen++
	return v.gen
}

// do runs a read off the main thread, whose answer counts while it is the
// jump's (gen); a failure shows over the lines.
func (v *largeView) do(gen int, fn func(ctx context.Context) error, then func()) {
	v.cancel = v.rpc.Do(fn, func(err error) {
		if gen != v.gen {
			return
		}
		if err != nil {
			v.err.Set(err.Error())
			return
		}
		then()
	})
}

// put shows a window, and what the list does as it comes.
func (v *largeView) put(w *chunkWindow, scroll func()) {
	v.toScroll = scroll
	v.win.Set(w)
}

func (v *largeView) loadFromStart() {
	gen := v.startJump()
	v.err.Set("")
	v.atTail.Set(false)
	var res rangeResult
	v.do(gen, func(ctx context.Context) (err error) {
		res, err = fetchRange(ctx, v.act, v.url, 0, chunkBytes-1)
		return err
	}, func() {
		v.base = 0
		v.put(&chunkWindow{chunks: chunkOf(res), total: res.total, firstLine: 1}, func() { v.list.ScrollTo(0, s.Start) })
	})
}

func (v *largeView) loadFromEnd() {
	gen := v.startJump()
	v.err.Set("")
	var (
		res  rangeResult
		size int
	)
	v.do(gen, func(ctx context.Context) (err error) {
		if size, err = fetchTotalSize(ctx, v.act, v.url); err != nil || size == 0 {
			return err
		}
		res, err = fetchRange(ctx, v.act, v.url, max(0, size-chunkBytes), size-1)
		return err
	}, func() {
		v.base = 0
		v.atTail.Set(true)
		first := 0
		if res.offset == 0 {
			first = 1
		}
		if size == 0 {
			v.put(&chunkWindow{firstLine: 1}, func() { v.list.ScrollTo(0, s.Start) })
			return
		}
		v.put(&chunkWindow{chunks: chunkOf(res), total: res.total, firstLine: first}, func() { v.list.ScrollToEnd() })
	})
}

func (v *largeView) jumpToPercent(pct float64) {
	pct = math.Max(0, math.Min(100, pct))
	cur := v.win.Peek()
	switch {
	case pct <= 0:
		v.loadFromStart()
		return
	case pct >= 100:
		v.loadFromEnd()
		return
	case cur == nil || cur.total == 0:
		return
	}
	gen := v.startJump()
	v.err.Set("")
	v.atTail.Set(false)
	target := int(pct / 100 * float64(cur.total))
	start := max(0, target-chunkBytes/2)
	var res rangeResult
	v.do(gen, func(ctx context.Context) (err error) {
		res, err = fetchRange(ctx, v.act, v.url, start, min(cur.total-1, start+chunkBytes-1))
		return err
	}, func() {
		chunks := chunkOf(res)
		atStart := res.offset == 0
		sl := sliceChunksToLines(chunks, atStart, res.offset+len(res.bytes) >= res.total)
		span := max(1, sl.endOffset-sl.startOffset)
		frac := math.Min(1, math.Max(0, float64(target-sl.startOffset)/float64(span)))
		idx := int(frac * float64(len(sl.lines)))
		first := 0
		if atStart {
			first = 1
		}
		v.base = 0
		v.put(&chunkWindow{chunks: chunks, total: res.total, firstLine: first}, func() { v.list.ScrollTo(min(idx, max(0, len(sl.lines)-1)), s.Start) })
	})
}

// slide takes a chunk that was read, at the end or at the start, evicting
// the chunk of the other side past the cap, and keeping the lines' places.
func (v *largeView) loadNext() {
	cur, sl := v.win.Peek(), v.slice.Peek()
	if cur == nil || v.fetching || len(cur.chunks) == 0 || cur.end() >= cur.total {
		return
	}
	v.fetching = true
	gen := v.gen
	var res rangeResult
	v.rpc.Do(func(ctx context.Context) (err error) {
		res, err = fetchRange(ctx, v.act, v.url, cur.end(), min(cur.total-1, cur.end()+chunkBytes-1))
		return err
	}, func(err error) {
		if gen != v.gen {
			return
		}
		v.fetching = false
		if err != nil {
			v.err.Set(err.Error())
			return
		}
		if res.outOfRange {
			return
		}
		combined := append(append([]byteChunk{}, cur.chunks...), byteChunk{res.offset, res.bytes})
		next, first := combined, cur.firstLine
		if len(combined) > maxChunks {
			next = combined[len(combined)-maxChunks:]
			ns := sliceChunksToLines(next, next[0].offset == 0, next[len(next)-1].end() >= res.total)
			removed := countNewlinesBetween(combined, sl.startOffset, ns.startOffset)
			v.base += removed
			first = 0
			if cur.firstLine != 0 && ns.alignedStart {
				first = cur.firstLine + removed
			}
		}
		v.win.Set(&chunkWindow{chunks: next, total: res.total, firstLine: first})
	})
}

func (v *largeView) loadPrev() {
	cur, sl := v.win.Peek(), v.slice.Peek()
	if cur == nil || v.fetching || len(cur.chunks) == 0 || cur.start() <= 0 {
		return
	}
	v.fetching = true
	gen := v.gen
	first := cur.chunks[0]
	var res rangeResult
	v.rpc.Do(func(ctx context.Context) (err error) {
		res, err = fetchRange(ctx, v.act, v.url, max(0, first.offset-chunkBytes), first.offset-1)
		return err
	}, func(err error) {
		if gen != v.gen {
			return
		}
		v.fetching = false
		if err != nil {
			v.err.Set(err.Error())
			return
		}
		if res.outOfRange {
			return
		}
		combined := append([]byteChunk{{res.offset, res.bytes}}, cur.chunks...)
		next := combined[:min(len(combined), maxChunks)]
		atStart := next[0].offset == 0
		ns := sliceChunksToLines(next, atStart, next[len(next)-1].end() >= res.total)
		added := countNewlinesBetween(next, ns.startOffset, sl.startOffset)
		v.base -= added
		numbered := 0
		switch {
		case atStart:
			numbered = 1
		case cur.firstLine != 0 && ns.alignedStart:
			numbered = max(1, cur.firstLine-added)
		}
		v.win.Set(&chunkWindow{chunks: next, total: res.total, firstLine: numbered})
	})
}

// follow polls the file's size while its end is shown, and appends what it
// grew by (tail -f).
func (v *largeView) follow() {
	v.stopTail()
	var tick func()
	tick = func() {
		stop := v.c.After(followEvery, func() {
			if !screen.Hidden(v.c).Peek() {
				v.poll()
			}
			tick()
		})
		v.stopTail = stop
	}
	tick()
}

func (v *largeView) poll() {
	cur, sl := v.win.Peek(), v.slice.Peek()
	if cur == nil || v.fetching {
		return
	}
	v.fetching = true
	gen := v.gen
	var (
		size int
		res  rangeResult
		mode int
	)
	const (
		same = iota
		truncated
		jumped
		appended
	)
	v.rpc.Do(func(ctx context.Context) (err error) {
		if size, err = fetchTotalSize(ctx, v.act, v.url); err != nil || size == cur.total {
			return err
		}
		switch {
		case size < cur.total:
			mode = truncated
			if size > 0 {
				res, err = fetchRange(ctx, v.act, v.url, max(0, size-chunkBytes), size-1)
			}
		case size-cur.total > chunkBytes:
			mode = jumped
			res, err = fetchRange(ctx, v.act, v.url, size-chunkBytes, size-1)
		default:
			mode = appended
			res, err = fetchRange(ctx, v.act, v.url, cur.total, size-1)
		}
		return err
	}, func(err error) {
		if gen != v.gen {
			return
		}
		v.fetching = false
		if err != nil {
			v.err.Set(err.Error())
			return
		}
		toEnd := func() { v.list.ScrollToEnd() }
		switch {
		case size == cur.total || mode == appended && res.outOfRange:
		case mode == truncated:
			first := 0
			if res.offset == 0 {
				first = 1
			}
			v.base = 0
			v.put(&chunkWindow{chunks: chunkOf(res), total: res.total, firstLine: first}, toEnd)
		case mode == jumped:
			v.base = 0
			v.put(&chunkWindow{chunks: chunkOf(res), total: res.total}, toEnd)
		default:
			last := cur.chunks[len(cur.chunks)-1]
			var next []byteChunk
			first := cur.firstLine
			if len(last.bytes)+len(res.bytes) <= chunkBytes {
				// Small appends merge into the last chunk, so that steady logging does not evict whole chunks.
				next = append(append([]byteChunk{}, cur.chunks[:len(cur.chunks)-1]...), byteChunk{last.offset, append(append([]byte{}, last.bytes...), res.bytes...)})
			} else {
				combined := append(append([]byteChunk{}, cur.chunks...), byteChunk{res.offset, res.bytes})
				next = combined
				if len(combined) > maxChunks {
					next = combined[len(combined)-maxChunks:]
					ns := sliceChunksToLines(next, next[0].offset == 0, true)
					removed := countNewlinesBetween(combined, sl.startOffset, ns.startOffset)
					v.base += removed
					first = 0
					if cur.firstLine != 0 && ns.alignedStart {
						first = cur.firstLine + removed
					}
				}
			}
			v.put(&chunkWindow{chunks: next, total: res.total, firstLine: first}, toEnd)
		}
	})
}

// view makes the viewer: its bar, the error over its lines, and the lines.
func (v *largeView) view(pn *pane) {
	numbered := func() bool { w := v.win.Get(); return w != nil && w.firstLine != 0 }
	// Where the file is, about, by the bytes the lines in view start at.
	percent := ui.NewMemo(func() int {
		w, sl := v.win.Get(), v.slice.Get()
		if w == nil || w.total == 0 {
			return 0
		}
		maxY := v.feed.MaxY()
		frac := 0.0
		switch {
		case maxY > 0:
			frac = math.Min(1, math.Max(0, float64(v.feed.Y()/maxY)))
		case w.atEnd():
			frac = 1
		}
		return int(math.Round((float64(sl.startOffset) + frac*float64(sl.endOffset-sl.startOffset)) / float64(w.total) * 100))
	})
	items := ui.NewMemoFunc(func() []line {
		sl, w := v.slice.Get(), v.win.Get()
		out := make([]line, len(sl.lines))
		for i, t := range sl.lines {
			n := 0
			if w != nil && w.firstLine != 0 {
				n = w.firstLine + i
			}
			out[i] = line{at: v.base + i, number: n, text: t}
		}
		return out
	}, nil)
	following := func() bool { return v.atTail.Get() && v.win.Get() != nil && v.win.Get().atEnd() }

	ui.Show(func() bool { return v.err.Get() != "" && v.win.Get() == nil }, func() {
		panes.Empty(icon.FileQuestionMark, v.err.Peek(), "重试", v.loadFromStart)
	}, func() {
		ui.Show(func() bool { return v.win.Get() != nil }, func() {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background)).Children(func() {
				v.bar(percent, following)
				ui.Show(func() bool { return v.err.Get() != "" }, func() { ui.Text(v.err.Get).Style(largeError) })
				v.lines(pn, items, numbered, percent)
			})
		}, func() {
			ui.Column().Style(skeletonBox).Children(func() {
				for _, w := range []float32{60, 80, 40} {
					ui.Box().Style(bone, s.Width(s.Percent(w)))
				}
			})
		})
	})
	// Following the end polls while the end is shown.
	ui.Watch(following, func(on, _ bool) {
		if on {
			v.follow()
		} else {
			v.stopTail()
		}
	})
}

var (
	skeletonBox = s.Of(s.Gap(10), s.Padding(16))
	bone        = s.Of(s.Height(16), s.Radius(theme.RadiusSM), s.Background(theme.Muted))
)

// bar is the row of what is shown of the file and the ways to move in it.
func (v *largeView) bar(percent *ui.Memo[int], following func() bool) {
	ui.Row().Style(largeBar).Children(func() {
		if v.notice != "" {
			ui.Text(v.notice).Style(largeNotice)
		}
		ui.Text(func() string { return format.Bytes(int64(v.win.Get().total)) }).Style(tnum)
		ui.Text(func() string { return fmt.Sprintf("约 %d%%", percent.Get()) }).Style(tnum)
		ui.Show(following, func() {
			ui.Row().Style(followMark).Children(func() {
				ui.Box().Style(theme.Dot, s.Background(s.Palette.Accent))
				ui.Text("跟随中")
			})
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
			ui.ButtonBase().Style(largeButton).Label("开头").OnClick(v.loadFromStart).Children(func() {
				icon.Of(icon.ArrowUpToLine, 12)
				ui.Text("开头")
			})
			ui.ButtonBase().Style(largeButton).Label("结尾").OnClick(v.loadFromEnd).Children(func() {
				icon.Of(icon.ArrowDownToLine, 12)
				ui.Text("结尾")
			})
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				submit := func() {
					if n, err := strconv.ParseFloat(strings.TrimSpace(v.pct.Peek()), 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
						v.jumpToPercent(n)
						v.pct.Set("")
					}
				}
				ui.TextInput(v.pct).Placeholder(func() string { return strconv.Itoa(percent.Get()) }).OnSubmit(submit).Label("跳转到百分比").Style(pctField)
				ui.Text("%")
				ui.ButtonBase().Style(largeButton).Label("跳转").OnClick(submit).Children(func() { ui.Text("跳转") })
			})
			if v.downloadURL != "" {
				ui.ButtonBase().Style(largeButton).Label("下载").OnClick(v.download).Children(func() {
					icon.Of(icon.Download, 12)
					ui.Text("下载")
				})
			}
		})
	})
}

// lines are the file's lines: virtualized, one line high each, the widest
// one's width sets how far they scroll sideways.
func (v *largeView) lines(pn *pane, items *ui.Memo[[]line], numbered func() bool, percent *ui.Memo[int]) {
	lh := func() float32 { return pn.lineHeight() }
	size := func() float32 { return float32(pn.set.CodeFontSize.Get()) }
	// The gutter is wide enough for the largest number, at least four digits,
	// plus ps-3 pe-4.
	gutter := func() float32 {
		if !numbered() {
			return 0
		}
		n := 0
		for _, l := range items.Get() {
			n = max(n, l.number)
		}
		return float32(max(4, len(strconv.Itoa(n))))*size()*0.6 + 28
	}
	width := func() float32 {
		widest := 0
		for _, l := range items.Get() {
			widest = max(widest, len([]rune(l.text)))
		}
		return float32(widest)*size()*0.6 + gutter() + 32
	}
	v.list = ui.List(items, func(l line) int { return l.at }, func(l line, _ ui.ListRow) {
		ui.Row().Style(s.Height(lh), theme.Mono, s.FontSize(size), s.FixedLineHeight(lh)).Children(func() {
			if l.number != 0 {
				ui.Text(strconv.Itoa(l.number)).Style(lineNumber, s.Width(gutter))
			}
			ui.Text(l.text).Style(lineText, s.Padding(0, 16, 0, func() float32 {
				if l.number != 0 {
					return 0
				}
				return 12
			}())).DragAxis(s.Horizontal).Selectable()
		})
	}).RowHeight(0).RowWidth(func() float64 { return float64(width()) }).Label("文件内容").Style(s.Grow(1), s.MinHeight(0), s.Padding(verticalPad, 0))
	v.list.Element.TrackScroll(v.feed)
	// A window that came is scrolled as it was asked.
	ui.Watch(v.win.Get, func(*chunkWindow, *chunkWindow) {
		if f := v.toScroll; f != nil {
			v.toScroll = nil
			v.c.Post(f)
		}
	})
	// Scrolling near an edge reads the chunk beyond it; reaching the end
	// follows it, leaving it stops.
	last := float32(0)
	ui.Watch(func() [2]float32 { return [2]float32{v.feed.Y(), v.feed.MaxY()} }, func(p, _ [2]float32) {
		y, maxY := p[0], p[1]
		dy := y - last
		last = y
		w := v.win.Peek()
		if w == nil {
			return
		}
		toEnd := maxY - y
		v.atTail.Set(w.atEnd() && toEnd <= tailPad)
		margin := float32(loadMargin) * lh()
		switch {
		case dy > 0 && !w.atEnd() && toEnd <= margin:
			v.loadNext()
		case dy < 0 && !w.atStart() && y <= margin:
			v.loadPrev()
		}
	})
	// A first chunk that does not fill the view is followed by more, up to the cap.
	ui.Watch(func() bool {
		w := v.win.Get()
		return w != nil && len(w.chunks) < maxChunks && !w.atEnd() && v.feed.MaxY() <= 0
	}, func(more, _ bool) {
		if more {
			v.loadNext()
		}
	})
}
