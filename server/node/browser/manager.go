package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/files"
)

//go:embed annotate.js
var annotateScript string

const (
	defaultWidth            = 1280
	defaultHeight           = 800
	defaultDPR              = float32(1)
	maxFramesInFlight       = 2
	maxScreenshotSide       = 1024.0
	emptyChromeIdleDuration = 60 * time.Second
	noViewerIdleDuration    = 10 * time.Minute
	inputCoalesceInterval   = 16 * time.Millisecond
)

// Manager owns the node's headless Chromium instance and all browser tabs.
type Manager struct {
	profileDir  string
	attachments *files.Attachments
	publish     func(*nodev1.Event)

	chromeMu sync.Mutex // serializes Chromium launch and shutdown

	mu           sync.Mutex
	closed       bool
	proc         *chromeProcess
	cdp          *cdpClient
	tabs         map[string]*tab // by tab resource name ("tabs/{id}")
	order        []string
	bySession    map[string]*tab // by CDP sessionId
	byTarget     map[string]*tab // by CDP targetId
	totalViewers int
	emptyTimer   *time.Timer
	idleTimer    *time.Timer
}

// NewManager creates a browser manager whose Chromium profile lives at profileDir.
func NewManager(profileDir string, attachments *files.Attachments, publish func(*nodev1.Event)) *Manager {
	return &Manager{
		profileDir:  profileDir,
		attachments: attachments,
		publish:     publish,
		tabs:        make(map[string]*tab),
		bySession:   make(map[string]*tab),
		byTarget:    make(map[string]*tab),
	}
}

// PIDs returns the PIDs of managed Chromium processes so PortService can exclude them.
func (m *Manager) PIDs() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc == nil {
		return nil
	}
	return []int{m.proc.pid}
}

// Close shuts down Chromium and closes all viewer streams.
func (m *Manager) Close() {
	m.chromeMu.Lock()
	defer m.chromeMu.Unlock()

	m.mu.Lock()
	m.closed = true
	m.stopTimersLocked()
	var viewers []*Viewer
	for _, t := range m.tabs {
		viewers = append(viewers, t.closeAllViewers()...)
	}
	proc, cdp := m.proc, m.cdp
	m.proc, m.cdp = nil, nil
	m.bySession = make(map[string]*tab)
	m.byTarget = make(map[string]*tab)
	m.mu.Unlock()

	for _, v := range viewers {
		v.close()
	}
	if cdp != nil {
		cdp.Close()
	}
	if proc != nil {
		proc.Close()
	}
}

// List returns all current tabs in creation order.
func (m *Manager) List() []*nodev1.BrowserTab {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*nodev1.BrowserTab, 0, len(m.order))
	for _, name := range m.order {
		if t, ok := m.tabs[name]; ok {
			out = append(out, t.proto())
		}
	}
	return out
}

// CreateTab launches Chromium on demand, opens a tab at url, and returns it.
func (m *Manager) CreateTab(ctx context.Context, req *nodev1.CreateTabRequest) (*nodev1.BrowserTab, error) {
	cdp, err := m.ensureChrome(ctx)
	if err != nil {
		return nil, err
	}

	targetURL := strings.TrimSpace(req.Url)
	if targetURL == "" {
		targetURL = "about:blank"
	}
	width := req.Width
	if width == 0 {
		width = defaultWidth
	}
	height := req.Height
	if height == 0 {
		height = defaultHeight
	}

	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := cdp.Call(ctx, "", "Target.createTarget", map[string]any{"url": targetURL}, &created); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}

	t := &tab{
		mgr:       m,
		name:      ids.Name("tabs", ids.New()),
		workspace: req.Workspace,
		url:       targetURL,
		width:     width,
		height:    height,
		dpr:       defaultDPR,
		viewers:   make(map[uint64]*Viewer),
	}
	if err := m.bindTarget(ctx, cdp, t, created.TargetID, false); err != nil {
		_ = cdp.Call(context.Background(), "", "Target.closeTarget", map[string]any{"targetId": created.TargetID}, nil)
		return nil, err
	}

	m.mu.Lock()
	m.tabs[t.name] = t
	m.order = append(m.order, t.name)
	m.stopEmptyTimerLocked()
	if m.totalViewers == 0 {
		m.resetIdleTimerLocked()
	}
	m.mu.Unlock()

	pb := t.proto()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_BrowserTab{BrowserTab: &nodev1.BrowserTabChanged{Tab: pb}}})
	return pb, nil
}

// CloseTab closes a tab and schedules Chromium shutdown when no tabs remain.
func (m *Manager) CloseTab(ctx context.Context, name string) error {
	if _, ok := ids.ID("tabs", name); !ok {
		return connect.Errorf(connect.CodeInvalidArgument, "无效的标签名：%q", name)
	}
	m.mu.Lock()
	t, ok := m.tabs[name]
	if !ok {
		m.mu.Unlock()
		return connect.Errorf(connect.CodeNotFound, "标签不存在：%s", name)
	}
	delete(m.tabs, name)
	for i, n := range m.order {
		if n == name {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	t.mu.Lock()
	targetID := t.targetID
	sessionID := t.sessionID
	t.targetID = ""
	t.sessionID = ""
	t.mu.Unlock()
	if sessionID != "" {
		delete(m.bySession, sessionID)
	}
	if targetID != "" {
		delete(m.byTarget, targetID)
	}
	cdp := m.cdp
	viewers := t.closeAllViewers()
	if len(m.tabs) == 0 && m.proc != nil {
		m.stopIdleTimerLocked()
		m.resetEmptyTimerLocked()
	}
	m.mu.Unlock()

	t.stopCoalescer()
	for _, v := range viewers {
		v.close()
	}
	if cdp != nil && targetID != "" {
		_ = cdp.Call(ctx, "", "Target.closeTarget", map[string]any{"targetId": targetID}, nil)
	}
	m.publish(&nodev1.Event{Kind: &nodev1.Event_BrowserTabRemoved{BrowserTabRemoved: &nodev1.BrowserTabRemoved{Name: name}}})
	return nil
}

// Attach connects a viewer to a tab, waking Chromium if hibernated.
func (m *Manager) Attach(ctx context.Context, name string) (*Viewer, error) {
	t, err := m.getTab(name)
	if err != nil {
		return nil, err
	}
	if err := m.ensureTabAwake(ctx, t); err != nil {
		return nil, err
	}

	v := newViewer(t)
	firstOnTab := t.addViewer(v)

	m.mu.Lock()
	m.totalViewers++
	m.stopIdleTimerLocked()
	m.mu.Unlock()

	v.enqueue(&nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_State{State: t.proto()}})
	if firstOnTab {
		if err := t.startScreencast(ctx); err != nil {
			v.Close()
			return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
	} else {
		t.mu.Lock()
		last := t.lastFrame
		t.mu.Unlock()
		if last != nil {
			v.offerFrame(last)
		}
	}
	return v, nil
}

// CaptureAnnotation evaluates hit() or region() on the tab and optionally captures
// a cropped PNG screenshot stored as a node attachment.
func (m *Manager) CaptureAnnotation(ctx context.Context, req *nodev1.CaptureAnnotationRequest) (*nodev1.CaptureAnnotationResponse, error) {
	if req.Rect == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "缺少批注坐标")
	}
	t, err := m.getTab(req.Tab)
	if err != nil {
		return nil, err
	}
	if err := m.ensureTabAwake(ctx, t); err != nil {
		return nil, err
	}
	return t.captureAnnotation(ctx, req.Rect, req.WithScreenshot)
}

func (m *Manager) getTab(name string) (*tab, error) {
	if _, ok := ids.ID("tabs", name); !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "无效的标签名：%q", name)
	}
	m.mu.Lock()
	t, ok := m.tabs[name]
	m.mu.Unlock()
	if !ok {
		return nil, connect.Errorf(connect.CodeNotFound, "标签不存在：%s", name)
	}
	return t, nil
}

func (m *Manager) ensureChrome(ctx context.Context) (*cdpClient, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, connect.NewError(connect.CodeUnavailable, "节点浏览器已关闭")
	}
	if m.cdp != nil {
		cdp := m.cdp
		m.mu.Unlock()
		return cdp, nil
	}
	m.mu.Unlock()

	m.chromeMu.Lock()
	defer m.chromeMu.Unlock()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, connect.NewError(connect.CodeUnavailable, "节点浏览器已关闭")
	}
	if m.cdp != nil {
		cdp := m.cdp
		m.mu.Unlock()
		return cdp, nil
	}
	m.mu.Unlock()

	bin, err := detectBinary()
	if err != nil {
		return nil, err
	}
	proc, err := launchChrome(ctx, bin, m.profileDir)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "启动浏览器失败：%v", err)
	}
	cdp, err := dialCDP(ctx, proc.wsURL, m.onCDPEvent, func(_ error) {
		m.onCDPClosed(proc)
	})
	if err != nil {
		proc.Close()
		return nil, connect.Errorf(connect.CodeInternal, "连接浏览器 CDP 失败：%v", err)
	}
	if err := cdp.Call(ctx, "", "Target.setDiscoverTargets", map[string]any{"discover": true}, nil); err != nil {
		cdp.Close()
		proc.Close()
		return nil, connect.Errorf(connect.CodeInternal, "初始化浏览器 CDP 失败：%v", err)
	}

	m.mu.Lock()
	m.proc = proc
	m.cdp = cdp
	m.mu.Unlock()
	return cdp, nil
}

func (m *Manager) onCDPClosed(proc *chromeProcess) {
	m.mu.Lock()
	if m.proc != proc {
		m.mu.Unlock()
		return
	}
	m.proc = nil
	m.cdp = nil
	m.bySession = make(map[string]*tab)
	m.byTarget = make(map[string]*tab)
	var viewers []*Viewer
	for _, t := range m.tabs {
		t.mu.Lock()
		t.targetID = ""
		t.sessionID = ""
		t.screencasting = false
		t.mu.Unlock()
		viewers = append(viewers, t.closeAllViewers()...)
	}
	m.mu.Unlock()
	for _, v := range viewers {
		v.close()
	}
}

func (m *Manager) ensureTabAwake(ctx context.Context, t *tab) error {
	t.mu.Lock()
	awake := t.sessionID != ""
	savedURL := t.url
	t.mu.Unlock()
	if awake {
		m.mu.Lock()
		hasCDP := m.cdp != nil
		m.mu.Unlock()
		if hasCDP {
			return nil
		}
	}

	cdp, err := m.ensureChrome(ctx)
	if err != nil {
		return err
	}

	t.mu.Lock()
	if t.sessionID != "" {
		t.mu.Unlock()
		return nil
	}
	if savedURL == "" {
		savedURL = "about:blank"
	}
	t.mu.Unlock()

	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := cdp.Call(ctx, "", "Target.createTarget", map[string]any{"url": savedURL}, &created); err != nil {
		return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	return m.bindTarget(ctx, cdp, t, created.TargetID, false)
}

func (m *Manager) bindTarget(ctx context.Context, cdp *cdpClient, t *tab, targetID string, adopted bool) error {
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := cdp.Call(ctx, "", "Target.attachToTarget", map[string]any{
		"targetId": targetID,
		"flatten":  true,
	}, &attached); err != nil {
		return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}

	t.mu.Lock()
	t.targetID = targetID
	t.sessionID = attached.SessionID
	w, h, dpr, mobile := t.width, t.height, t.dpr, t.mobile
	t.mu.Unlock()

	m.mu.Lock()
	m.bySession[attached.SessionID] = t
	m.byTarget[targetID] = t
	m.mu.Unlock()

	if err := cdp.Call(ctx, attached.SessionID, "Page.enable", nil, nil); err != nil {
		return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	if err := cdp.Call(ctx, attached.SessionID, "Page.addScriptToEvaluateOnNewDocument", map[string]any{
		"source": annotateScript,
	}, nil); err != nil {
		return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	_ = cdp.Call(ctx, attached.SessionID, "Runtime.evaluate", map[string]any{
		"expression": annotateScript,
	}, nil)
	if err := t.applyMetrics(ctx, cdp, attached.SessionID, w, h, dpr, mobile); err != nil {
		return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	if !adopted {
		go t.refreshNavHistory()
	}
	return nil
}

func (m *Manager) onViewerDetached() {
	m.mu.Lock()
	if m.totalViewers > 0 {
		m.totalViewers--
	}
	if m.totalViewers == 0 && len(m.tabs) > 0 && m.proc != nil {
		m.resetIdleTimerLocked()
	}
	m.mu.Unlock()
}

func (m *Manager) stopEmptyTimerLocked() {
	if m.emptyTimer != nil {
		m.emptyTimer.Stop()
		m.emptyTimer = nil
	}
}

func (m *Manager) stopIdleTimerLocked() {
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
}

func (m *Manager) stopTimersLocked() {
	m.stopEmptyTimerLocked()
	m.stopIdleTimerLocked()
}

func (m *Manager) resetEmptyTimerLocked() {
	m.stopEmptyTimerLocked()
	m.emptyTimer = time.AfterFunc(emptyChromeIdleDuration, func() {
		m.shutdownChromeIf(func() bool { return len(m.tabs) == 0 })
	})
}

func (m *Manager) resetIdleTimerLocked() {
	m.stopIdleTimerLocked()
	m.idleTimer = time.AfterFunc(noViewerIdleDuration, func() {
		m.shutdownChromeIf(func() bool { return m.totalViewers == 0 })
	})
}

func (m *Manager) shutdownChromeIf(cond func() bool) {
	m.chromeMu.Lock()
	defer m.chromeMu.Unlock()

	m.mu.Lock()
	if m.closed || m.proc == nil || !cond() {
		m.mu.Unlock()
		return
	}
	proc, cdp := m.proc, m.cdp
	m.proc, m.cdp = nil, nil
	m.bySession = make(map[string]*tab)
	m.byTarget = make(map[string]*tab)
	for _, t := range m.tabs {
		t.mu.Lock()
		t.targetID = ""
		t.sessionID = ""
		t.screencasting = false
		t.mu.Unlock()
	}
	m.stopTimersLocked()
	m.mu.Unlock()

	if cdp != nil {
		cdp.Close()
	}
	if proc != nil {
		proc.Close()
	}
}

func (m *Manager) onCDPEvent(sessionID, method string, params json.RawMessage) {
	if sessionID == "" {
		switch method {
		case "Target.targetCreated":
			m.handleTargetCreated(params)
		case "Target.targetInfoChanged":
			m.handleTargetInfoChanged(params)
		case "Target.targetDestroyed":
			m.handleTargetDestroyed(params)
		}
		return
	}

	m.mu.Lock()
	t := m.bySession[sessionID]
	cdp := m.cdp
	m.mu.Unlock()
	if t == nil || cdp == nil {
		return
	}

	switch method {
	case "Page.screencastFrame":
		t.handleScreencastFrame(cdp, sessionID, params)
	case "Page.frameNavigated":
		t.handleFrameNavigated(params)
	case "Page.navigatedWithinDocument":
		t.handleNavigatedWithinDocument(params)
	case "Page.frameStartedLoading":
		t.setLoading(true)
	case "Page.frameStoppedLoading":
		t.setLoading(false)
		go t.refreshNavHistory()
	case "Page.javascriptDialogOpening":
		go t.handleDialog(cdp, sessionID, params)
	}
}

type targetInfoPayload struct {
	TargetInfo struct {
		TargetID string `json:"targetId"`
		Type     string `json:"type"`
		Title    string `json:"title"`
		URL      string `json:"url"`
		OpenerID string `json:"openerId"`
	} `json:"targetInfo"`
}

func (m *Manager) handleTargetCreated(params json.RawMessage) {
	var p targetInfoPayload
	if json.Unmarshal(params, &p) != nil {
		return
	}
	info := p.TargetInfo
	if info.Type != "page" || info.OpenerID == "" {
		return
	}
	m.mu.Lock()
	if _, exists := m.byTarget[info.TargetID]; exists {
		m.mu.Unlock()
		return
	}
	opener := m.byTarget[info.OpenerID]
	cdp := m.cdp
	m.mu.Unlock()
	if opener == nil || cdp == nil {
		return
	}

	go m.adoptPopupTarget(cdp, opener, info.TargetID, info.URL, info.Title)
}

func (m *Manager) adoptPopupTarget(cdp *cdpClient, opener *tab, targetID, rawURL, rawTitle string) {
	opener.mu.Lock()
	ws := opener.workspace
	w, h, dpr := opener.width, opener.height, opener.dpr
	opener.mu.Unlock()

	t := &tab{
		mgr:       m,
		name:      ids.Name("tabs", ids.New()),
		workspace: ws,
		url:       sanitizeUTF8(rawURL),
		title:     sanitizeUTF8(rawTitle),
		width:     w,
		height:    h,
		dpr:       dpr,
		viewers:   make(map[uint64]*Viewer),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := m.bindTarget(ctx, cdp, t, targetID, true); err != nil {
		return
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.tabs[t.name] = t
	m.order = append(m.order, t.name)
	m.stopEmptyTimerLocked()
	m.mu.Unlock()

	pb := t.proto()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_BrowserTab{BrowserTab: &nodev1.BrowserTabChanged{Tab: pb}}})
	opener.broadcast(&nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_OpenUrl{OpenUrl: t.name}})
	go t.refreshNavHistory()
}

func (m *Manager) handleTargetInfoChanged(params json.RawMessage) {
	var p targetInfoPayload
	if json.Unmarshal(params, &p) != nil {
		return
	}
	info := p.TargetInfo
	m.mu.Lock()
	t := m.byTarget[info.TargetID]
	m.mu.Unlock()
	if t == nil {
		return
	}
	changed := false
	t.mu.Lock()
	if info.URL != "" && t.url != info.URL {
		t.url = sanitizeUTF8(info.URL)
		changed = true
	}
	if info.Title != "" && t.title != info.Title {
		t.title = sanitizeUTF8(info.Title)
		changed = true
	}
	t.mu.Unlock()
	if changed {
		t.broadcastState()
	}
}

func (m *Manager) handleTargetDestroyed(params json.RawMessage) {
	var p struct {
		TargetID string `json:"targetId"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	m.mu.Lock()
	t := m.byTarget[p.TargetID]
	if t == nil {
		m.mu.Unlock()
		return
	}
	name := t.name
	m.mu.Unlock()
	_ = m.CloseTab(context.Background(), name)
}

func sanitizeUTF8(s string) string {
	return strings.ToValidUTF8(s, "\uFFFD")
}

func clampScreenshotClip(r *nodev1.BrowserRect, vw, vh uint32, dpr float32, pad float64) (x, y, w, h, scale float64) {
	maxW := float64(vw)
	maxH := float64(vh)
	x1 := math.Max(0, float64(r.X)-pad)
	y1 := math.Max(0, float64(r.Y)-pad)
	x2 := math.Min(maxW, float64(r.X+r.Width)+pad)
	y2 := math.Min(maxH, float64(r.Y+r.Height)+pad)
	w = math.Max(1, x2-x1)
	h = math.Max(1, y2-y1)
	x = math.Min(x1, math.Max(0, maxW-w))
	y = math.Min(y1, math.Max(0, maxH-h))

	scale = math.Min(math.Max(float64(dpr), 1), 2)
	longest := math.Max(w, h)
	if longest*scale > maxScreenshotSide {
		scale = maxScreenshotSide / longest
	}
	if scale <= 0 {
		scale = 1
	}
	return x, y, w, h, scale
}

func decodeBase64(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(s)
}

func cloneTab(pb *nodev1.BrowserTab) *nodev1.BrowserTab {
	return proto.Clone(pb).(*nodev1.BrowserTab)
}

func formatDialogNotice(dialogType, message string) string {
	msg := sanitizeUTF8(strings.TrimSpace(message))
	switch dialogType {
	case "alert":
		if msg != "" {
			return fmt.Sprintf("页面提示（已自动确认）：%s", msg)
		}
		return "页面弹出提示框，已自动确认"
	case "beforeunload":
		return "页面请求离开确认，已自动取消"
	default:
		if msg != "" {
			return fmt.Sprintf("页面确认框（已自动取消）：%s", msg)
		}
		return "页面弹出确认框，已自动取消"
	}
}
