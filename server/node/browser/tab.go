package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

var viewerSeq atomic.Uint64

type tab struct {
	mgr       *Manager
	name      string
	workspace string

	mu             sync.Mutex
	targetID       string
	sessionID      string
	url            string
	title          string
	width          uint32
	height         uint32
	dpr            float32
	viewportLocked bool
	mobile         bool
	canGoBack      bool
	canGoForward   bool
	loading        bool
	screencasting  bool
	frameSeq       uint32
	lastFrame      *nodev1.BrowserFrame
	activeViewerID uint64
	viewers        map[uint64]*Viewer

	inputMu      sync.Mutex
	pendingMove  *nodev1.BrowserMouseInput
	pendingWheel *nodev1.BrowserMouseInput
	flushTimer   *time.Timer
}

func (t *tab) proto() *nodev1.BrowserTab {
	t.mu.Lock()
	defer t.mu.Unlock()
	return &nodev1.BrowserTab{
		Name:           t.name,
		Workspace:      t.workspace,
		Url:            t.url,
		Title:          t.title,
		Width:          t.width,
		Height:         t.height,
		ViewportLocked: t.viewportLocked,
		CanGoBack:      t.canGoBack,
		CanGoForward:   t.canGoForward,
		Loading:        t.loading,
		Dpr:            t.dpr,
	}
}

func (t *tab) cdpSession() (*cdpClient, string, error) {
	t.mgr.mu.Lock()
	cdp := t.mgr.cdp
	t.mgr.mu.Unlock()
	t.mu.Lock()
	sid := t.sessionID
	t.mu.Unlock()
	if cdp == nil || sid == "" {
		return nil, "", connect.NewError(connect.CodeUnavailable, "浏览器会话未连接")
	}
	return cdp, sid, nil
}

func (t *tab) addViewer(v *Viewer) bool {
	t.mu.Lock()
	first := len(t.viewers) == 0
	t.viewers[v.id] = v
	if t.activeViewerID == 0 {
		t.activeViewerID = v.id
	}
	t.mu.Unlock()
	return first
}

func (t *tab) removeViewer(v *Viewer) {
	t.mu.Lock()
	if _, ok := t.viewers[v.id]; !ok {
		t.mu.Unlock()
		return
	}
	delete(t.viewers, v.id)
	if t.activeViewerID == v.id {
		t.activeViewerID = 0
		for id := range t.viewers {
			t.activeViewerID = id
			break
		}
	}
	empty := len(t.viewers) == 0
	wasCast := t.screencasting
	if empty {
		t.screencasting = false
	}
	t.mu.Unlock()

	if empty && wasCast {
		if cdp, sid, err := t.cdpSession(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = cdp.Call(ctx, sid, "Page.stopScreencast", nil, nil)
			cancel()
		}
	}
	t.mgr.onViewerDetached()
}

func (t *tab) closeAllViewers() []*Viewer {
	t.mu.Lock()
	out := make([]*Viewer, 0, len(t.viewers))
	for _, v := range t.viewers {
		out = append(out, v)
	}
	t.viewers = make(map[uint64]*Viewer)
	t.activeViewerID = 0
	t.screencasting = false
	t.mu.Unlock()
	return out
}

func (t *tab) broadcast(res *nodev1.AttachTabResponse) {
	t.mu.Lock()
	viewers := make([]*Viewer, 0, len(t.viewers))
	for _, v := range t.viewers {
		viewers = append(viewers, v)
	}
	t.mu.Unlock()
	for _, v := range viewers {
		v.enqueue(res)
	}
}

func (t *tab) broadcastState() {
	pb := t.proto()
	t.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_BrowserTab{BrowserTab: &nodev1.BrowserTabChanged{Tab: cloneTab(pb)}}})
	t.broadcast(&nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_State{State: pb}})
}

func (t *tab) startScreencast(ctx context.Context) error {
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return err
	}
	t.mu.Lock()
	if t.screencasting {
		t.mu.Unlock()
		return nil
	}
	t.screencasting = true
	t.mu.Unlock()

	if err := cdp.Call(ctx, sid, "Page.startScreencast", map[string]any{
		"format":        "jpeg",
		"quality":       80,
		"everyNthFrame": 1,
	}, nil); err != nil {
		t.mu.Lock()
		t.screencasting = false
		t.mu.Unlock()
		return err
	}
	return nil
}

func (t *tab) applyMetrics(ctx context.Context, cdp *cdpClient, sid string, w, h uint32, dpr float32, mobile bool) error {
	if dpr <= 0 {
		dpr = 1
	}
	if dpr > 3 {
		dpr = 3
	}
	return cdp.Call(ctx, sid, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             w,
		"height":            h,
		"deviceScaleFactor": float64(dpr),
		"mobile":            mobile,
	}, nil)
}

func (t *tab) setViewport(ctx context.Context, viewerID uint64, vp *nodev1.BrowserViewport) error {
	if vp.Width == 0 || vp.Height == 0 {
		return nil
	}
	w := min(max(vp.Width, 200), 3840)
	h := min(max(vp.Height, 200), 3840)
	dpr := vp.Dpr
	if dpr <= 0 {
		dpr = 1
	}

	t.mu.Lock()
	// When locked, only explicit lock/unlock changes or matching preset updates take effect.
	// When auto (unlocked), only the active viewer drives viewport resizing unless unlocking.
	if t.viewportLocked && !vp.Locked {
		// Unlocking switches to auto and assigns ownership to this viewer.
		t.viewportLocked = false
		t.activeViewerID = viewerID
	} else if vp.Locked {
		t.viewportLocked = true
	} else if t.activeViewerID != 0 && t.activeViewerID != viewerID {
		t.mu.Unlock()
		return nil
	}

	if t.width == w && t.height == h && t.dpr == dpr && t.mobile == vp.Mobile && t.viewportLocked == vp.Locked {
		t.mu.Unlock()
		return nil
	}
	t.width = w
	t.height = h
	t.dpr = dpr
	t.mobile = vp.Mobile
	t.mu.Unlock()

	cdp, sid, err := t.cdpSession()
	if err != nil {
		return err
	}
	if err := t.applyMetrics(ctx, cdp, sid, w, h, dpr, vp.Mobile); err != nil {
		return err
	}
	t.broadcastState()
	return nil
}

func (t *tab) claimInput(viewerID uint64) {
	t.mu.Lock()
	if !t.viewportLocked {
		t.activeViewerID = viewerID
	}
	t.mu.Unlock()
}

func (t *tab) navigate(ctx context.Context, viewerID uint64, nav *nodev1.BrowserNavAction) error {
	t.claimInput(viewerID)
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return err
	}
	switch nav.Kind {
	case nodev1.BrowserNavKind_BROWSER_NAV_KIND_GOTO:
		url := strings.TrimSpace(nav.Url)
		if url == "" {
			return nil
		}
		return cdp.Call(ctx, sid, "Page.navigate", map[string]any{"url": url}, nil)
	case nodev1.BrowserNavKind_BROWSER_NAV_KIND_RELOAD:
		return cdp.Call(ctx, sid, "Page.reload", nil, nil)
	case nodev1.BrowserNavKind_BROWSER_NAV_KIND_BACK, nodev1.BrowserNavKind_BROWSER_NAV_KIND_FORWARD:
		var hist navHistory
		if err := cdp.Call(ctx, sid, "Page.getNavigationHistory", nil, &hist); err != nil {
			return err
		}
		idx := hist.CurrentIndex - 1
		if nav.Kind == nodev1.BrowserNavKind_BROWSER_NAV_KIND_FORWARD {
			idx = hist.CurrentIndex + 1
		}
		if idx < 0 || idx >= len(hist.Entries) {
			return nil
		}
		return cdp.Call(ctx, sid, "Page.navigateToHistoryEntry", map[string]any{"entryId": hist.Entries[idx].ID}, nil)
	}
	return nil
}

func (t *tab) dispatchMouse(ctx context.Context, viewerID uint64, in *nodev1.BrowserMouseInput) error {
	t.claimInput(viewerID)
	switch in.Kind {
	case nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_MOVE:
		t.inputMu.Lock()
		t.pendingMove = in
		t.scheduleFlushLocked()
		t.inputMu.Unlock()
		return nil
	case nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_WHEEL:
		t.inputMu.Lock()
		if t.pendingWheel == nil {
			t.pendingWheel = &nodev1.BrowserMouseInput{
				Kind:      nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_WHEEL,
				X:         in.X,
				Y:         in.Y,
				Dx:        in.Dx,
				Dy:        in.Dy,
				Modifiers: in.Modifiers,
			}
		} else {
			t.pendingWheel.X = in.X
			t.pendingWheel.Y = in.Y
			t.pendingWheel.Dx += in.Dx
			t.pendingWheel.Dy += in.Dy
			t.pendingWheel.Modifiers = in.Modifiers
		}
		t.scheduleFlushLocked()
		t.inputMu.Unlock()
		return nil
	default:
		t.flushCoalesced(ctx)
		return t.sendMouseImmediate(ctx, in)
	}
}

func (t *tab) scheduleFlushLocked() {
	if t.flushTimer != nil {
		return
	}
	t.flushTimer = time.AfterFunc(inputCoalesceInterval, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		t.flushCoalesced(ctx)
	})
}

func (t *tab) stopCoalescer() {
	t.inputMu.Lock()
	if t.flushTimer != nil {
		t.flushTimer.Stop()
		t.flushTimer = nil
	}
	t.pendingMove = nil
	t.pendingWheel = nil
	t.inputMu.Unlock()
}

func (t *tab) flushCoalesced(ctx context.Context) {
	t.inputMu.Lock()
	move := t.pendingMove
	wheel := t.pendingWheel
	t.pendingMove = nil
	t.pendingWheel = nil
	if t.flushTimer != nil {
		t.flushTimer.Stop()
		t.flushTimer = nil
	}
	t.inputMu.Unlock()

	if move != nil {
		_ = t.sendMouseImmediate(ctx, move)
	}
	if wheel != nil {
		_ = t.sendMouseImmediate(ctx, wheel)
	}
}

func (t *tab) sendMouseImmediate(ctx context.Context, in *nodev1.BrowserMouseInput) error {
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return err
	}
	params := map[string]any{
		"x":         float64(in.X),
		"y":         float64(in.Y),
		"modifiers": in.Modifiers,
	}
	switch in.Kind {
	case nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_MOVE:
		params["type"] = "mouseMoved"
		params["button"] = "none"
	case nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_DOWN:
		params["type"] = "mousePressed"
		params["button"] = mouseButtonName(in.Button)
		params["buttons"] = mouseButtonMask(in.Button)
		clicks := in.Clicks
		if clicks == 0 {
			clicks = 1
		}
		params["clickCount"] = clicks
	case nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_UP:
		params["type"] = "mouseReleased"
		params["button"] = mouseButtonName(in.Button)
		clicks := in.Clicks
		if clicks == 0 {
			clicks = 1
		}
		params["clickCount"] = clicks
	case nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_WHEEL:
		params["type"] = "mouseWheel"
		params["deltaX"] = float64(in.Dx)
		params["deltaY"] = float64(in.Dy)
	default:
		return nil
	}
	return cdp.Call(ctx, sid, "Input.dispatchMouseEvent", params, nil)
}

func mouseButtonName(btn uint32) string {
	switch btn {
	case 1:
		return "middle"
	case 2:
		return "right"
	default:
		return "left"
	}
}

func mouseButtonMask(btn uint32) uint32 {
	switch btn {
	case 1:
		return 4
	case 2:
		return 2
	default:
		return 1
	}
}

func (t *tab) dispatchKey(ctx context.Context, viewerID uint64, in *nodev1.BrowserKeyInput) error {
	t.claimInput(viewerID)
	t.flushCoalesced(ctx)
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return err
	}
	typ := "rawKeyDown"
	if in.Kind == nodev1.BrowserKeyKind_BROWSER_KEY_KIND_UP {
		typ = "keyUp"
	}
	params := map[string]any{
		"type":                  typ,
		"key":                   in.Key,
		"code":                  in.Code,
		"modifiers":             in.Modifiers,
		"windowsVirtualKeyCode": in.KeyCode,
		"nativeVirtualKeyCode":  in.KeyCode,
	}
	if in.Kind == nodev1.BrowserKeyKind_BROWSER_KEY_KIND_DOWN && in.Key == "Enter" {
		params["type"] = "keyDown"
		params["text"] = "\r"
		params["unmodifiedText"] = "\r"
	}
	return cdp.Call(ctx, sid, "Input.dispatchKeyEvent", params, nil)
}

func (t *tab) insertText(ctx context.Context, viewerID uint64, text string) error {
	if text == "" {
		return nil
	}
	t.claimInput(viewerID)
	t.flushCoalesced(ctx)
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return err
	}
	return cdp.Call(ctx, sid, "Input.insertText", map[string]any{"text": text}, nil)
}

type jsHitResult struct {
	Rect      jsRect `json:"rect"`
	Tag       string `json:"tag"`
	Text      string `json:"text"`
	Selector  string `json:"selector"`
	Component string `json:"component"`
	Source    string `json:"source"`
}

type jsRect struct {
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

type jsRegionResult struct {
	Rect             jsRect `json:"rect"`
	AncestorSelector string `json:"ancestorSelector"`
	Items            []struct {
		Tag       string `json:"tag"`
		Text      string `json:"text"`
		Selector  string `json:"selector"`
		Component string `json:"component"`
		Source    string `json:"source"`
	} `json:"items"`
}

func (t *tab) ensureAnnotateScript(ctx context.Context, cdp *cdpClient, sid string) error {
	return cdp.Call(ctx, sid, "Runtime.evaluate", map[string]any{
		"expression": annotateScript,
	}, nil)
}

func (t *tab) evalJSON(ctx context.Context, cdp *cdpClient, sid, expr string, out any) error {
	var res struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := cdp.Call(ctx, sid, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	}, &res); err != nil {
		return err
	}
	if res.ExceptionDetails != nil {
		return fmt.Errorf("page evaluation failed: %s", res.ExceptionDetails.Text)
	}
	if len(res.Result.Value) == 0 || string(res.Result.Value) == "null" {
		return nil
	}
	return json.Unmarshal(res.Result.Value, out)
}

func (t *tab) hitTest(ctx context.Context, x, y float32) (*nodev1.BrowserHitResult, error) {
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return nil, err
	}
	if err := t.ensureAnnotateScript(ctx, cdp, sid); err != nil {
		return nil, err
	}
	var hit jsHitResult
	expr := fmt.Sprintf("window.__molchuanAnnotate.hit(%v, %v)", x, y)
	if err := t.evalJSON(ctx, cdp, sid, expr, &hit); err != nil {
		return nil, err
	}
	if hit.Tag == "" {
		return &nodev1.BrowserHitResult{}, nil
	}
	label := "<" + hit.Tag + ">"
	if hit.Component != "" {
		label = fmt.Sprintf("<%s> (%s)", hit.Tag, hit.Component)
	}
	return &nodev1.BrowserHitResult{
		Rect:      &nodev1.BrowserRect{X: hit.Rect.X, Y: hit.Rect.Y, Width: hit.Rect.Width, Height: hit.Rect.Height},
		Label:     sanitizeUTF8(label),
		Tag:       sanitizeUTF8(hit.Tag),
		Selector:  sanitizeUTF8(hit.Selector),
		Component: sanitizeUTF8(hit.Component),
		Source:    sanitizeUTF8(hit.Source),
	}, nil
}

func (t *tab) captureAnnotation(ctx context.Context, rect *nodev1.BrowserRect, withScreenshot bool) (*nodev1.CaptureAnnotationResponse, error) {
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return nil, err
	}
	if err := t.ensureAnnotateScript(ctx, cdp, sid); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}

	t.mu.Lock()
	url := t.url
	vw, vh, dpr := t.width, t.height, t.dpr
	t.mu.Unlock()

	isRegion := rect.Width > 0 && rect.Height > 0
	out := &nodev1.CaptureAnnotationResponse{
		Url:            url,
		ViewportWidth:  vw,
		ViewportHeight: vh,
		Dpr:            dpr,
		IsRegion:       isRegion,
	}

	var clipRect *nodev1.BrowserRect
	var pad float64
	if !isRegion {
		var hit jsHitResult
		expr := fmt.Sprintf("window.__molchuanAnnotate.hit(%v, %v)", rect.X, rect.Y)
		if err := t.evalJSON(ctx, cdp, sid, expr, &hit); err != nil {
			return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
		if hit.Tag == "" {
			return nil, connect.NewError(connect.CodeNotFound, "该位置没有可批注的页面元素")
		}
		out.Bounds = &nodev1.BrowserRect{X: hit.Rect.X, Y: hit.Rect.Y, Width: hit.Rect.Width, Height: hit.Rect.Height}
		out.Tag = sanitizeUTF8(hit.Tag)
		out.Text = sanitizeUTF8(hit.Text)
		out.Selector = sanitizeUTF8(hit.Selector)
		out.Component = sanitizeUTF8(hit.Component)
		out.Source = sanitizeUTF8(hit.Source)
		clipRect = out.Bounds
		pad = 8
	} else {
		var reg jsRegionResult
		expr := fmt.Sprintf("window.__molchuanAnnotate.region({x:%v,y:%v,width:%v,height:%v})", rect.X, rect.Y, rect.Width, rect.Height)
		if err := t.evalJSON(ctx, cdp, sid, expr, &reg); err != nil {
			return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
		out.Bounds = &nodev1.BrowserRect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}
		out.AncestorSelector = sanitizeUTF8(reg.AncestorSelector)
		for _, item := range reg.Items {
			out.Items = append(out.Items, &nodev1.AnnotationRegionItem{
				Tag:       sanitizeUTF8(item.Tag),
				Text:      sanitizeUTF8(item.Text),
				Selector:  sanitizeUTF8(item.Selector),
				Component: sanitizeUTF8(item.Component),
				Source:    sanitizeUTF8(item.Source),
			})
		}
		clipRect = out.Bounds
		pad = 0
	}

	if withScreenshot && clipRect != nil {
		cx, cy, cw, ch, scale := clampScreenshotClip(clipRect, vw, vh, dpr, pad)
		var shot struct {
			Data string `json:"data"`
		}
		if err := cdp.Call(ctx, sid, "Page.captureScreenshot", map[string]any{
			"format": "png",
			"clip": map[string]any{
				"x":      cx,
				"y":      cy,
				"width":  cw,
				"height": ch,
				"scale":  scale,
			},
		}, &shot); err != nil {
			return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
		raw, err := decodeBase64(shot.Data)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
		att, err := t.mgr.attachments.Save("annotation.png", raw)
		if err != nil {
			return nil, err
		}
		out.AttachmentId = att.ID
		out.AttachmentName = att.Name
		out.AttachmentSize = att.Size
		out.AttachmentMimeType = att.MimeType
	}

	return out, nil
}

func (t *tab) handleScreencastFrame(cdp *cdpClient, sid string, params json.RawMessage) {
	var p struct {
		Data      string `json:"data"`
		SessionID int64  `json:"sessionId"`
		Metadata  struct {
			DeviceWidth  float64 `json:"deviceWidth"`
			DeviceHeight float64 `json:"deviceHeight"`
		} `json:"metadata"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	// Ack Chromium promptly so screencast production does not stall.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = cdp.Call(ctx, sid, "Page.screencastFrameAck", map[string]any{"sessionId": p.SessionID}, nil)
	}()

	raw, err := decodeBase64(p.Data)
	if err != nil || len(raw) == 0 {
		return
	}

	t.mu.Lock()
	t.frameSeq++
	seq := t.frameSeq
	w := t.width
	h := t.height
	if p.Metadata.DeviceWidth > 0 {
		w = uint32(math.Round(p.Metadata.DeviceWidth))
	}
	if p.Metadata.DeviceHeight > 0 {
		h = uint32(math.Round(p.Metadata.DeviceHeight))
	}
	viewers := make([]*Viewer, 0, len(t.viewers))
	for _, v := range t.viewers {
		viewers = append(viewers, v)
	}
	t.mu.Unlock()

	frame := &nodev1.BrowserFrame{
		Seq:    seq,
		Format: nodev1.BrowserFrameFormat_BROWSER_FRAME_FORMAT_JPEG,
		Width:  w,
		Height: h,
		Data:   raw,
	}
	t.mu.Lock()
	t.lastFrame = frame
	t.mu.Unlock()
	for _, v := range viewers {
		v.offerFrame(frame)
	}
}

func (t *tab) handleFrameNavigated(params json.RawMessage) {
	var p struct {
		Frame struct {
			ParentID string `json:"parentId"`
			URL      string `json:"url"`
		} `json:"frame"`
	}
	if json.Unmarshal(params, &p) != nil || p.Frame.ParentID != "" {
		return
	}
	t.mu.Lock()
	changed := p.Frame.URL != "" && t.url != p.Frame.URL
	if changed {
		t.url = sanitizeUTF8(p.Frame.URL)
	}
	t.mu.Unlock()
	if changed {
		t.broadcastState()
		go t.refreshNavHistory()
	}
}

func (t *tab) handleNavigatedWithinDocument(params json.RawMessage) {
	var p struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(params, &p) != nil || p.URL == "" {
		return
	}
	t.mu.Lock()
	changed := t.url != p.URL
	if changed {
		t.url = sanitizeUTF8(p.URL)
	}
	t.mu.Unlock()
	if changed {
		t.broadcastState()
		go t.refreshNavHistory()
	}
}

func (t *tab) setLoading(loading bool) {
	t.mu.Lock()
	if t.loading == loading {
		t.mu.Unlock()
		return
	}
	t.loading = loading
	t.mu.Unlock()
	t.broadcastState()
}

type navHistory struct {
	CurrentIndex int `json:"currentIndex"`
	Entries      []struct {
		ID    int    `json:"id"`
		URL   string `json:"url"`
		Title string `json:"title"`
	} `json:"entries"`
}

func (t *tab) refreshNavHistory() {
	cdp, sid, err := t.cdpSession()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var hist navHistory
	if err := cdp.Call(ctx, sid, "Page.getNavigationHistory", nil, &hist); err != nil {
		return
	}
	canBack := hist.CurrentIndex > 0
	canForward := hist.CurrentIndex >= 0 && hist.CurrentIndex < len(hist.Entries)-1
	var curURL, curTitle string
	if hist.CurrentIndex >= 0 && hist.CurrentIndex < len(hist.Entries) {
		curURL = hist.Entries[hist.CurrentIndex].URL
		curTitle = hist.Entries[hist.CurrentIndex].Title
	}

	t.mu.Lock()
	changed := t.canGoBack != canBack || t.canGoForward != canForward
	t.canGoBack = canBack
	t.canGoForward = canForward
	if curURL != "" && t.url != curURL {
		t.url = sanitizeUTF8(curURL)
		changed = true
	}
	if curTitle != "" && t.title != curTitle {
		t.title = sanitizeUTF8(curTitle)
		changed = true
	}
	t.mu.Unlock()
	if changed {
		t.broadcastState()
	}
}

func (t *tab) handleDialog(cdp *cdpClient, sid string, params json.RawMessage) {
	var p struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	accept := p.Type == "alert"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = cdp.Call(ctx, sid, "Page.handleJavaScriptDialog", map[string]any{"accept": accept}, nil)
	t.broadcast(&nodev1.AttachTabResponse{
		Kind: &nodev1.AttachTabResponse_Notice{Notice: formatDialogNotice(p.Type, p.Message)},
	})
}

// Viewer represents one client attached to a browser tab, enforcing a maximum
// of 2 frames in flight while dropping intermediate frames.
type Viewer struct {
	id  uint64
	tab *tab

	mu           sync.Mutex
	closed       bool
	inFlight     int
	pendingFrame *nodev1.BrowserFrame
	queue        []*nodev1.AttachTabResponse
	notify       chan struct{}
}

func newViewer(t *tab) *Viewer {
	return &Viewer{
		id:     viewerSeq.Add(1),
		tab:    t,
		notify: make(chan struct{}, 1),
	}
}

func (v *Viewer) signalLocked() {
	select {
	case v.notify <- struct{}{}:
	default:
	}
}

func (v *Viewer) enqueue(res *nodev1.AttachTabResponse) {
	v.mu.Lock()
	if !v.closed {
		v.queue = append(v.queue, res)
		v.signalLocked()
	}
	v.mu.Unlock()
}

func (v *Viewer) offerFrame(frame *nodev1.BrowserFrame) {
	v.mu.Lock()
	if !v.closed {
		// Always replace pendingFrame so intermediate frames are dropped.
		v.pendingFrame = frame
		if v.inFlight < maxFramesInFlight {
			v.signalLocked()
		}
	}
	v.mu.Unlock()
}

// Next blocks until the next outbound response is ready or the viewer/ctx ends.
func (v *Viewer) Next(ctx context.Context) (*nodev1.AttachTabResponse, bool) {
	for {
		v.mu.Lock()
		if len(v.queue) > 0 {
			res := v.queue[0]
			v.queue = v.queue[1:]
			v.mu.Unlock()
			return res, true
		}
		if v.pendingFrame != nil && v.inFlight < maxFramesInFlight {
			frame := v.pendingFrame
			v.pendingFrame = nil
			v.inFlight++
			v.mu.Unlock()
			return &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_Frame{Frame: frame}}, true
		}
		if v.closed {
			v.mu.Unlock()
			return nil, false
		}
		v.mu.Unlock()

		select {
		case <-v.notify:
		case <-ctx.Done():
			return nil, false
		}
	}
}

// Handle processes one inbound AttachTabRequest from the client.
func (v *Viewer) Handle(ctx context.Context, req *nodev1.AttachTabRequest) error {
	switch kind := req.Kind.(type) {
	case *nodev1.AttachTabRequest_FrameAck:
		v.mu.Lock()
		if v.inFlight > 0 {
			v.inFlight--
		}
		if v.pendingFrame != nil && v.inFlight < maxFramesInFlight {
			v.signalLocked()
		}
		v.mu.Unlock()
		return nil
	case *nodev1.AttachTabRequest_Viewport:
		return v.tab.setViewport(ctx, v.id, kind.Viewport)
	case *nodev1.AttachTabRequest_Nav:
		return v.tab.navigate(ctx, v.id, kind.Nav)
	case *nodev1.AttachTabRequest_Mouse:
		return v.tab.dispatchMouse(ctx, v.id, kind.Mouse)
	case *nodev1.AttachTabRequest_Key:
		return v.tab.dispatchKey(ctx, v.id, kind.Key)
	case *nodev1.AttachTabRequest_InsertText:
		return v.tab.insertText(ctx, v.id, kind.InsertText)
	case *nodev1.AttachTabRequest_HitTest:
		hit, err := v.tab.hitTest(ctx, kind.HitTest.X, kind.HitTest.Y)
		if err != nil {
			return err
		}
		v.enqueue(&nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_Hit{Hit: hit}})
		return nil
	}
	return nil
}

// Close detaches the viewer from its tab.
func (v *Viewer) Close() {
	v.tab.removeViewer(v)
	v.close()
}

func (v *Viewer) close() {
	v.mu.Lock()
	if !v.closed {
		v.closed = true
		v.signalLocked()
	}
	v.mu.Unlock()
}
