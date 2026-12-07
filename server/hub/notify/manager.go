package notify

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub/nodes"
	"github.com/1molchuan/trizano/server/hub/store"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/notify/plugin"
)

const (
	channelCollection  = "notifyChannels"
	bindCodeTTL        = 5 * time.Minute
	routeMaxAge        = 7 * 24 * time.Hour
	routePruneInterval = 24 * time.Hour
	channelQueueSize   = 64
	bindReplyGrace     = 2 * time.Second
	pluginStartTimeout = 15 * time.Second
	restartMinBackoff  = time.Second
	restartMaxBackoff  = 30 * time.Second
	restartResetAfter  = 30 * time.Second
)

// Config configures where Manager loads and downloads notification plugins.
type Config struct {
	DataDir         string
	PluginDir       string
	ReleaseRepo     string
	ReleaseDownload string
}

// Delivery is one notice ready to be fanned out to matching channels.
type Delivery struct {
	NodeID   string
	Session  string
	Item     string
	Notice   plugin.Notice
	Answers  []PromptAnswer
	MaxDelay time.Duration
}

type channelRun struct {
	proc       *plugin.Process
	caps       plugin.Caps
	startedAt  time.Time
	queue      chan func(context.Context)
	ctx        context.Context
	cancel     context.CancelFunc
	recvCancel context.CancelFunc
	bindCancel context.CancelFunc
	bindDone   chan struct{}
	stopped    atomic.Bool
}

type managedChannel struct {
	row            store.NotifyChannelRow
	events         []hubv1.NoticeKind
	values         map[string]string
	secrets        map[string]string
	binding        *hubv1.NotifyBinding
	state          hubv1.NotifyChannelState
	lastErr        string
	bindCode       string
	bindExpire     time.Time
	bindTimer      *time.Timer
	bindQR         []byte
	bindQRURL      string
	bindNeedsCode  bool
	bindQRGen      uint64
	window         *hubv1.NotifyWindow
	run            *channelRun
	gen            uint64
	restartCancel  context.CancelFunc
	restartBackoff time.Duration
}

// Manager owns configured notification channels, their plugin processes,
// binding state, the route table and NotifyService RPCs.
type Manager struct {
	cfg        Config
	ctx        context.Context
	cancel     context.CancelFunc
	store      *store.Store
	nodes      *nodes.Registry
	publish    func(*hubv1.Event)
	httpClient *http.Client

	mu         sync.Mutex
	channels   map[string]*managedChannel
	order      []string
	thirdParty map[string]store.NotifyPluginRow
	thirdOrder []string
	infoCache  map[string]plugin.Info
	wg         sync.WaitGroup
}

var _ hubv1connect.NotifyServiceHandler = (*Manager)(nil)

// NewManager loads persisted plugins and channels, starts enabled ones and
// runs periodic route cleanup until Close is called or ctx ends.
func NewManager(ctx context.Context, cfg Config, st *store.Store, reg *nodes.Registry, publish func(*hubv1.Event)) (*Manager, error) {
	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{
		cfg:        cfg,
		ctx:        ctx,
		cancel:     cancel,
		store:      st,
		nodes:      reg,
		publish:    publish,
		httpClient: &http.Client{},
		channels:   make(map[string]*managedChannel),
		thirdParty: make(map[string]store.NotifyPluginRow),
		infoCache:  make(map[string]plugin.Info),
	}
	if err := st.PruneNotifyRoutes(time.Now().Add(-routeMaxAge)); err != nil {
		slog.Warn("prune notify routes", "err", err)
	}
	plugins, err := st.NotifyPlugins()
	if err != nil {
		cancel()
		return nil, err
	}
	for _, p := range plugins {
		m.thirdParty[p.Name] = p
		m.thirdOrder = append(m.thirdOrder, p.Name)
	}
	rows, err := st.NotifyChannels()
	if err != nil {
		cancel()
		return nil, err
	}
	for _, r := range rows {
		mc, err := decodeRow(r)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("decode notify channel %s: %w", r.ID, err)
		}
		m.channels[r.ID] = mc
		m.order = append(m.order, r.ID)
	}
	for _, id := range m.order {
		mc := m.channels[id]
		if !mc.row.Enabled {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
			continue
		}
		m.startChannelSync(mc)
	}
	m.ensureAndPrunePlugins()
	m.wg.Go(func() {
		ticker := time.NewTicker(routePruneInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := m.store.PruneNotifyRoutes(time.Now().Add(-routeMaxAge)); err != nil {
					slog.Warn("prune notify routes", "err", err)
				}
			case <-m.ctx.Done():
				return
			}
		}
	})
	return m, nil
}

// Close stops all channel plugin processes, goroutines and timers.
func (m *Manager) Close() {
	m.cancel()
	m.mu.Lock()
	var runs []*channelRun
	for _, mc := range m.channels {
		if mc.bindTimer != nil {
			mc.bindTimer.Stop()
			mc.bindTimer = nil
		}
		if run := m.detachRunLocked(mc); run != nil {
			runs = append(runs, run)
		}
	}
	m.mu.Unlock()
	for _, run := range runs {
		run.proc.Close()
	}
	m.wg.Wait()
}

// InputDelays returns the sorted unique INPUT delays of channels currently
// eligible to send INPUT notices.
func (m *Manager) InputDelays() []time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	var delays []time.Duration
	for _, id := range m.order {
		mc := m.channels[id]
		if !canSendKindLocked(mc, hubv1.NoticeKind_NOTICE_KIND_INPUT) {
			continue
		}
		d := time.Duration(mc.row.InputDelayS) * time.Second
		if !slices.Contains(delays, d) {
			delays = append(delays, d)
		}
	}
	slices.Sort(delays)
	return delays
}

// HasSubscribers reports whether any eligible channel subscribes to kind.
func (m *Manager) HasSubscribers(kind hubv1.NoticeKind) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.order {
		if canSendKindLocked(m.channels[id], kind) {
			return true
		}
	}
	return false
}

func canDeliverLocked(mc *managedChannel) bool {
	if !mc.row.Enabled || mc.run == nil {
		return false
	}
	if (mc.run.caps.Receive || mc.run.caps.BindQR) && mc.binding == nil {
		return false
	}
	return true
}

func canSendKindLocked(mc *managedChannel, kind hubv1.NoticeKind) bool {
	if !canDeliverLocked(mc) {
		return false
	}
	return slices.Contains(mc.events, kind)
}

// Deliver fans out d to every eligible channel whose delay has elapsed and
// that has not already sent this prompt.
func (m *Manager) Deliver(d Delivery) {
	noticeJSON, err := json.Marshal(d.Notice)
	if err != nil {
		slog.Warn("marshal notice", "err", err)
		return
	}
	answersJSON, err := json.Marshal(d.Answers)
	if err != nil {
		slog.Warn("marshal prompt answers", "err", err)
		return
	}
	kind := protoKind(d.Notice.Kind)

	m.mu.Lock()
	defer m.mu.Unlock()

	sentTo := make(map[string]bool)
	if d.Item != "" {
		existing, err := m.store.NotifyRoutesByPrompt(d.NodeID, d.Session, d.Item)
		if err != nil {
			slog.Warn("query notify routes", "err", err)
			return
		}
		for _, r := range existing {
			sentTo[r.ChannelID] = true
		}
	}

	var targets []*managedChannel
	for _, id := range m.order {
		mc := m.channels[id]
		if !canSendKindLocked(mc, kind) {
			continue
		}
		if kind == hubv1.NoticeKind_NOTICE_KIND_INPUT {
			if time.Duration(mc.row.InputDelayS)*time.Second > d.MaxDelay {
				continue
			}
			if sentTo[id] {
				continue
			}
		}
		sentTo[id] = true
		targets = append(targets, mc)
	}
	for _, mc := range targets {
		m.enqueueChannelLocked(mc, d, noticeJSON, answersJSON, sentTo)
	}
}

func (m *Manager) enqueueChannelLocked(mc *managedChannel, d Delivery, noticeJSON, answersJSON []byte, sentTo map[string]bool) {
	id := mc.row.ID
	routeID, err := m.store.AddNotifyRoute(store.NotifyRouteRow{
		ChannelID: id,
		NodeID:    d.NodeID,
		Session:   d.Session,
		Item:      d.Item,
		Notice:    noticeJSON,
		Answers:   answersJSON,
	})
	if err != nil {
		slog.Warn("insert notify route", "channel", id, "err", err)
		return
	}
	run := mc.run
	to := mc.binding.GetChatId()
	fallbackID := mc.row.FallbackChannel
	op := func(ctx context.Context) {
		ref, err := run.proc.Send(ctx, to, d.Notice, routeID)
		if err != nil {
			if delErr := m.store.DeleteNotifyRoute(routeID); delErr != nil {
				slog.Warn("delete notify route", "route", routeID, "err", delErr)
			}
			if errors.Is(err, plugin.ErrWindowClosed) {
				m.deliverFallback(fallbackID, d, noticeJSON, answersJSON, sentTo)
				return
			}
			m.recordSendError(id, run, err)
			return
		}
		if ref.Message != "" {
			if err := m.store.SetNotifyRouteMessage(routeID, ref.Chat, ref.Message); err != nil {
				slog.Warn("set notify route message", "route", routeID, "err", err)
			}
		}
		m.clearSendError(id, run)
	}
	select {
	case run.queue <- op:
	default:
		slog.Warn("notify channel queue full", "channel", id, "err", m.store.DeleteNotifyRoute(routeID))
	}
}

func (m *Manager) deliverFallback(fallbackID string, d Delivery, noticeJSON, answersJSON []byte, sentTo map[string]bool) {
	if fallbackID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if sentTo[fallbackID] {
		return
	}
	fb := m.channels[fallbackID]
	if fb == nil || !canDeliverLocked(fb) {
		return
	}
	sentTo[fallbackID] = true
	m.enqueueChannelLocked(fb, d, noticeJSON, answersJSON, sentTo)
}

// PromptHandled rewrites every sent INPUT notice of (nodeID, session) on
// channels with edit capability to remove buttons and mark it handled.
func (m *Manager) PromptHandled(nodeID, session string) {
	routes, err := m.store.NotifyRoutesForSessionPrompts(nodeID, session)
	if err != nil {
		slog.Warn("query session prompt routes", "node", nodeID, "session", session, "err", err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range routes {
		mc := m.channels[r.ChannelID]
		if mc == nil || mc.run == nil || !mc.run.caps.Edit {
			continue
		}
		run := mc.run
		routeID := r.ID
		op := func(ctx context.Context) {
			cur, err := m.store.NotifyRoute(routeID)
			if err != nil || cur.MsgID == "" {
				return
			}
			var orig plugin.Notice
			if err := json.Unmarshal(cur.Notice, &orig); err != nil || orig.Handled != "" {
				return
			}
			orig.Buttons = nil
			orig.Handled = "已处理"
			if err := run.proc.Edit(ctx, plugin.Ref{Chat: cur.ChatID, Message: cur.MsgID}, orig); err != nil {
				slog.Warn("edit handled notice", "route", routeID, "err", err)
				return
			}
			raw, err := json.Marshal(orig)
			if err == nil {
				err = m.store.SetNotifyRouteNotice(routeID, raw)
			}
			if err != nil {
				slog.Warn("store handled notice", "route", routeID, "err", err)
			}
		}
		select {
		case run.queue <- op:
		default:
			slog.Warn("notify channel queue full for edit", "channel", r.ChannelID)
		}
	}
}

func (m *Manager) recordSendError(id string, run *channelRun, err error) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.run != run {
		m.mu.Unlock()
		return
	}
	msg := err.Error()
	if mc.lastErr == msg {
		m.mu.Unlock()
		return
	}
	mc.lastErr = msg
	snap := m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)
}

func (m *Manager) clearSendError(id string, run *channelRun) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.run != run || mc.lastErr == "" || mc.state != hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY {
		m.mu.Unlock()
		return
	}
	mc.lastErr = ""
	snap := m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)
}

// --- Channel RPCs ---

func (m *Manager) ListChannels(context.Context, *hubv1.ListChannelsRequest) (*hubv1.ListChannelsResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return &hubv1.ListChannelsResponse{Channels: m.listLocked()}, nil
}

func (m *Manager) validateFallback(ctx context.Context, selfID, fallbackName string) (string, error) {
	if fallbackName == "" {
		return "", nil
	}
	fbID, ok := ids.ID(channelCollection, fallbackName)
	if !ok {
		return "", connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的兜底渠道名", fallbackName)
	}
	if fbID == selfID {
		return "", connect.NewError(connect.CodeInvalidArgument, "兜底渠道不能是自己")
	}
	m.mu.Lock()
	fb := m.channels[fbID]
	if fb == nil {
		m.mu.Unlock()
		return "", connect.Errorf(connect.CodeInvalidArgument, "找不到兜底渠道 %q", fallbackName)
	}
	fbPlugin := fb.row.Plugin
	m.mu.Unlock()

	_, info, err := m.resolvePlugin(ctx, fbPlugin)
	if err != nil {
		return "", err
	}
	if info.Caps.Window {
		return "", connect.NewError(connect.CodeInvalidArgument, "兜底渠道不能是有回复窗口限制的渠道")
	}
	return fbID, nil
}

func (m *Manager) prepareChannel(ctx context.Context, id string, req *hubv1.NotifyChannel, prevSecrets map[string]string, prevState []byte) (*managedChannel, *plugin.Process, *channelHost, error) {
	if req == nil || strings.TrimSpace(req.Plugin) == "" {
		return nil, nil, nil, connect.NewError(connect.CodeInvalidArgument, "缺少渠道插件")
	}
	if req.InputDelaySeconds < 0 {
		return nil, nil, nil, connect.NewError(connect.CodeInvalidArgument, "等待秒数不能为负")
	}
	path, info, err := m.resolvePlugin(ctx, req.Plugin)
	if err != nil {
		return nil, nil, nil, err
	}
	fbID, err := m.validateFallback(ctx, id, req.FallbackChannel)
	if err != nil {
		return nil, nil, nil, err
	}
	values, secrets, err := splitValues(info, req.Values, prevSecrets)
	if err != nil {
		return nil, nil, nil, err
	}
	eventsJSON, err := json.Marshal(req.Events)
	if err != nil {
		return nil, nil, nil, err
	}
	valuesJSON, err := json.Marshal(values)
	if err != nil {
		return nil, nil, nil, err
	}
	secretsJSON, err := json.Marshal(secrets)
	if err != nil {
		return nil, nil, nil, err
	}

	proc, host, err := m.startProcess(ctx, id, req.Plugin, path, mergeValues(values, secrets), prevState)
	if err != nil {
		return nil, nil, nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	bot, err := proc.Check(ctx)
	if err != nil {
		proc.Close()
		return nil, nil, nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	mc := &managedChannel{
		row: store.NotifyChannelRow{
			ID:              id,
			Title:           strings.TrimSpace(req.Title),
			Plugin:          req.Plugin,
			Enabled:         req.Enabled,
			AllowInbound:    req.AllowInbound,
			InputDelayS:     req.InputDelaySeconds,
			Events:          string(eventsJSON),
			Config:          valuesJSON,
			Secrets:         secretsJSON,
			State:           prevState,
			FallbackChannel: fbID,
			Bot:             bot,
		},
		events:  slices.Clone(req.Events),
		values:  values,
		secrets: secrets,
	}
	return mc, proc, host, nil
}

func (m *Manager) CreateChannel(ctx context.Context, req *hubv1.CreateChannelRequest) (*hubv1.CreateChannelResponse, error) {
	id := ids.New()
	mc, proc, host, err := m.prepareChannel(ctx, id, req.Channel, nil, nil)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if mc.row.FallbackChannel != "" && m.channels[mc.row.FallbackChannel] == nil {
		m.mu.Unlock()
		proc.Close()
		return nil, connect.NewError(connect.CodeInvalidArgument, "找不到兜底渠道")
	}
	if err := m.store.CreateNotifyChannel(mc.row); err != nil {
		m.mu.Unlock()
		proc.Close()
		return nil, err
	}
	m.channels[mc.row.ID] = mc
	m.order = append(m.order, mc.row.ID)
	var unused *plugin.Process
	if mc.row.Enabled {
		m.attachRunLocked(mc, proc, host)
	} else {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		unused = proc
	}
	out := mc.proto()
	snap := m.listLocked()
	m.mu.Unlock()

	if unused != nil {
		m.closeProcAsync(unused)
	}
	m.emitChannels(snap)
	return &hubv1.CreateChannelResponse{Channel: out}, nil
}

func (m *Manager) UpdateChannel(ctx context.Context, req *hubv1.UpdateChannelRequest) (*hubv1.UpdateChannelResponse, error) {
	id, ok := ids.ID(channelCollection, req.Channel.GetName())
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的渠道名", req.Channel.GetName())
	}
	m.mu.Lock()
	existing := m.channels[id]
	if existing == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Channel.Name)
	}
	oldPlugin := existing.row.Plugin
	oldSecrets := maps.Clone(existing.secrets)
	oldState := bytes.Clone(existing.row.State)
	m.mu.Unlock()

	if req.Channel.Plugin != oldPlugin {
		return nil, connect.NewError(connect.CodeInvalidArgument, "不能更改渠道插件")
	}

	next, proc, host, err := m.prepareChannel(ctx, id, req.Channel, oldSecrets, oldState)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		proc.Close()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Channel.Name)
	}
	if next.row.FallbackChannel != "" && m.channels[next.row.FallbackChannel] == nil {
		m.mu.Unlock()
		proc.Close()
		return nil, connect.NewError(connect.CodeInvalidArgument, "找不到兜底渠道")
	}
	if err := m.store.UpdateNotifyChannel(next.row); err != nil {
		m.mu.Unlock()
		proc.Close()
		return nil, err
	}
	oldRun := m.detachRunLocked(mc)
	// Keep binding and state updated meanwhile.
	next.row.Binding = mc.row.Binding
	next.row.State = mc.row.State
	mc.row, mc.events, mc.values, mc.secrets = next.row, next.events, next.values, next.secrets
	mc.lastErr = ""
	mc.restartBackoff = 0
	var unused *plugin.Process
	if mc.row.Enabled || mc.hasActiveBindLocked() {
		m.attachRunLocked(mc, proc, host)
	} else {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		unused = proc
	}
	out := mc.proto()
	snap := m.listLocked()
	m.mu.Unlock()

	if oldRun != nil {
		m.closeProcAsync(oldRun.proc)
	}
	if unused != nil {
		m.closeProcAsync(unused)
	}
	m.emitChannels(snap)
	return &hubv1.UpdateChannelResponse{Channel: out}, nil
}

func (m *Manager) DeleteChannel(_ context.Context, req *hubv1.DeleteChannelRequest) (*hubv1.DeleteChannelResponse, error) {
	id, ok := ids.ID(channelCollection, req.Name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的渠道名", req.Name)
	}
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
	}
	if err := m.store.ClearNotifyChannelFallback(id); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	if _, err := m.store.DeleteNotifyChannel(id); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	if mc.bindTimer != nil {
		mc.bindTimer.Stop()
		mc.bindTimer = nil
	}
	oldRun := m.detachRunLocked(mc)
	delete(m.channels, id)
	m.order = slices.DeleteFunc(m.order, func(o string) bool { return o == id })
	for _, other := range m.channels {
		if other.row.FallbackChannel == id {
			other.row.FallbackChannel = ""
		}
	}
	snap := m.listLocked()
	m.mu.Unlock()

	if oldRun != nil {
		m.closeProcAsync(oldRun.proc)
	}
	m.emitChannels(snap)
	return &hubv1.DeleteChannelResponse{}, nil
}

func (m *Manager) TestChannel(ctx context.Context, req *hubv1.TestChannelRequest) (*hubv1.TestChannelResponse, error) {
	id, ok := ids.ID(channelCollection, req.Name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的渠道名", req.Name)
	}
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
	}
	if mc.run == nil {
		msg := "请先启用渠道"
		if mc.row.Enabled {
			msg = cmp.Or(mc.lastErr, "渠道尚未就绪")
		}
		m.mu.Unlock()
		return nil, connect.NewError(connect.CodeFailedPrecondition, msg)
	}
	if (mc.run.caps.Receive || mc.run.caps.BindQR) && mc.binding == nil {
		m.mu.Unlock()
		return nil, connect.NewError(connect.CodeFailedPrecondition, "请先绑定机器人")
	}
	proc := mc.run.proc
	to := mc.binding.GetChatId()
	m.mu.Unlock()

	_, err := proc.Send(ctx, to, plugin.Notice{
		Kind:  plugin.KindCompleted,
		Title: "Trizano 测试通知",
		Body:  "如果你看到这条消息，说明通知渠道配置正常。",
	}, 0)
	if err != nil {
		return nil, err
	}
	return &hubv1.TestChannelResponse{}, nil
}

func (m *Manager) StartBinding(ctx context.Context, req *hubv1.StartBindingRequest) (*hubv1.StartBindingResponse, error) {
	id, ok := ids.ID(channelCollection, req.Name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的渠道名", req.Name)
	}
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
	}
	pluginName := mc.row.Plugin
	m.mu.Unlock()

	path, info, err := m.resolvePlugin(ctx, pluginName)
	if err != nil {
		return nil, err
	}
	if !info.Caps.Receive && !info.Caps.BindQR {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "这个渠道不需要绑定")
	}

	run, err := m.ensureProcessForBinding(ctx, id, pluginName, path)
	if err != nil {
		return nil, err
	}

	expire := time.Now().Add(bindCodeTTL)
	if info.Caps.BindQR {
		m.mu.Lock()
		mc = m.channels[id]
		if mc == nil || mc.run != run {
			m.mu.Unlock()
			return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
		}
		var prevDone chan struct{}
		if run.bindCancel != nil {
			run.bindCancel()
			prevDone = run.bindDone
		}
		m.mu.Unlock()
		if prevDone != nil {
			select {
			case <-prevDone:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		m.mu.Lock()
		mc = m.channels[id]
		if mc == nil || mc.run != run {
			m.mu.Unlock()
			return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
		}
		mc.bindQR = nil
		mc.bindQRURL = ""
		mc.bindNeedsCode = false
		mc.bindExpire = expire
		mc.bindQRGen++
		bgen := mc.bindQRGen
		bindCtx, bindCancel := context.WithTimeout(run.ctx, bindCodeTTL)
		done := make(chan struct{})
		run.bindCancel = bindCancel
		run.bindDone = done
		if !mc.row.Enabled {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING
			mc.lastErr = ""
		}
		snap := m.listLocked()
		m.mu.Unlock()

		m.wg.Go(func() {
			defer close(done)
			err := run.proc.BindQR(bindCtx)
			bindCancel()
			m.finishBindQR(id, run, bgen, err, bindCtx.Err())
		})
		m.emitChannels(snap)
		return &hubv1.StartBindingResponse{ExpireTime: timestamppb.New(expire)}, nil
	}

	code, err := randomSixDigits()
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	mc = m.channels[id]
	if mc == nil || mc.run != run {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
	}
	if mc.bindTimer != nil {
		mc.bindTimer.Stop()
	}
	mc.bindCode = code
	mc.bindExpire = expire
	mc.bindTimer = time.AfterFunc(bindCodeTTL, func() {
		m.expireBindCode(id, code)
	})
	if run.recvCancel == nil {
		m.startReceiveLocked(mc, run)
	}
	snap := m.listLocked()
	m.mu.Unlock()

	m.emitChannels(snap)
	return &hubv1.StartBindingResponse{
		Code:       code,
		ExpireTime: timestamppb.New(expire),
	}, nil
}

func (m *Manager) SubmitBindingCode(ctx context.Context, req *hubv1.SubmitBindingCodeRequest) (*hubv1.SubmitBindingCodeResponse, error) {
	id, ok := ids.ID(channelCollection, req.Name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的渠道名", req.Name)
	}
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
	}
	if mc.run == nil || !mc.run.caps.BindQR || mc.run.bindCancel == nil {
		m.mu.Unlock()
		return nil, connect.NewError(connect.CodeFailedPrecondition, "当前没有进行中的扫码绑定")
	}
	proc := mc.run.proc
	m.mu.Unlock()

	if err := proc.SubmitCode(ctx, req.Code); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	return &hubv1.SubmitBindingCodeResponse{}, nil
}

func (m *Manager) finishBindQR(id string, run *channelRun, bgen uint64, err, ctxErr error) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.bindQRGen != bgen {
		m.mu.Unlock()
		return
	}
	mc.bindQR = nil
	mc.bindQRURL = ""
	mc.bindNeedsCode = false
	mc.bindExpire = time.Time{}
	if mc.run == run {
		run.bindCancel = nil
	}
	var toClose *channelRun
	if err != nil && ctxErr == nil && !run.stopped.Load() {
		mc.lastErr = err.Error()
		if !mc.row.Enabled {
			toClose = m.detachRunLocked(mc)
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		}
	} else if !mc.row.Enabled && !mc.hasActiveBindLocked() {
		toClose = m.detachRunLocked(mc)
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
	}
	snap := m.listLocked()
	m.mu.Unlock()

	if toClose != nil {
		m.closeProcAsync(toClose.proc)
	}
	m.emitChannels(snap)
}

func (m *Manager) expireBindCode(id, code string) {
	if m.ctx.Err() != nil {
		return
	}
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.bindCode != code {
		m.mu.Unlock()
		return
	}
	mc.bindCode = ""
	mc.bindExpire = time.Time{}
	mc.bindTimer = nil
	var toClose *channelRun
	if mc.run != nil && !mc.needsReceiveLocked(mc.run.caps) {
		if mc.run.recvCancel != nil {
			mc.run.recvCancel()
			mc.run.recvCancel = nil
		}
		if mc.row.Enabled {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY
		} else {
			toClose = m.detachRunLocked(mc)
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		}
	}
	snap := m.listLocked()
	m.mu.Unlock()

	if toClose != nil {
		m.closeProcAsync(toClose.proc)
	}
	m.emitChannels(snap)
}

// --- Process lifecycle ---

func (mc *managedChannel) hasActiveBindCodeLocked() bool {
	return mc.bindCode != "" && time.Now().Before(mc.bindExpire)
}

func (mc *managedChannel) hasActiveBindQRLocked() bool {
	return mc.run != nil && mc.run.bindCancel != nil && time.Now().Before(mc.bindExpire)
}

func (mc *managedChannel) hasActiveBindLocked() bool {
	return mc.hasActiveBindCodeLocked() || mc.hasActiveBindQRLocked()
}

func (mc *managedChannel) needsReceiveLocked(caps plugin.Caps) bool {
	if !caps.Receive {
		return false
	}
	if mc.hasActiveBindCodeLocked() {
		return true
	}
	return mc.row.Enabled && mc.binding != nil && (mc.row.AllowInbound || caps.Window)
}

func (m *Manager) startProcess(ctx context.Context, channelID, pluginName, path string, values map[string]string, state []byte) (*plugin.Process, *channelHost, error) {
	host := &channelHost{m: m, id: channelID}
	startCtx, cancel := context.WithTimeout(ctx, pluginStartTimeout)
	defer cancel()
	proc, err := plugin.Start(startCtx, path, host, func(line string) {
		slog.Info("notify plugin", "plugin", pluginName, "channel", channelID, "msg", line)
	})
	if err != nil {
		return nil, nil, err
	}
	var rawState json.RawMessage
	if len(state) > 0 {
		rawState = json.RawMessage(state)
	}
	if err := proc.Open(startCtx, values, rawState); err != nil {
		proc.Close()
		return nil, nil, err
	}
	m.mu.Lock()
	m.infoCache[pluginName] = proc.Info
	m.mu.Unlock()
	return proc, host, nil
}

func (m *Manager) startChannelSync(mc *managedChannel) {
	m.mu.Lock()
	path, ok := m.pluginPathLocked(mc.row.Plugin)
	merged := mergeValues(mc.values, mc.secrets)
	state := bytes.Clone(mc.row.State)
	m.mu.Unlock()
	if !ok {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		mc.lastErr = fmt.Sprintf("插件 %q 未安装", mc.row.Plugin)
		return
	}
	proc, host, err := m.startProcess(m.ctx, mc.row.ID, mc.row.Plugin, path, merged, state)
	if err != nil {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		mc.lastErr = err.Error()
		return
	}
	m.mu.Lock()
	m.attachRunLocked(mc, proc, host)
	m.mu.Unlock()
}

func (m *Manager) startChannelAsync(id string) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || !mc.row.Enabled || mc.run != nil {
		m.mu.Unlock()
		return
	}
	path, ok := m.pluginPathLocked(mc.row.Plugin)
	if !ok {
		m.mu.Unlock()
		return
	}
	gen := mc.gen
	pluginName := mc.row.Plugin
	merged := mergeValues(mc.values, mc.secrets)
	state := bytes.Clone(mc.row.State)
	m.mu.Unlock()

	proc, host, err := m.startProcess(m.ctx, id, pluginName, path, merged, state)
	m.mu.Lock()
	mc = m.channels[id]
	if mc == nil || mc.gen != gen || !mc.row.Enabled || mc.run != nil {
		m.mu.Unlock()
		if proc != nil {
			m.closeProcAsync(proc)
		}
		return
	}
	if err != nil {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		mc.lastErr = err.Error()
	} else {
		m.attachRunLocked(mc, proc, host)
	}
	snap := m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)
}

func (m *Manager) ensureProcessForBinding(ctx context.Context, id, pluginName, path string) (*channelRun, error) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道")
	}
	if mc.run != nil {
		run := mc.run
		m.mu.Unlock()
		return run, nil
	}
	merged := mergeValues(mc.values, mc.secrets)
	state := bytes.Clone(mc.row.State)
	m.mu.Unlock()

	proc, host, err := m.startProcess(ctx, id, pluginName, path, merged, state)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	m.mu.Lock()
	mc = m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		m.closeProcAsync(proc)
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道")
	}
	if mc.run != nil {
		run := mc.run
		m.mu.Unlock()
		m.closeProcAsync(proc)
		return run, nil
	}
	m.attachRunLocked(mc, proc, host)
	run := mc.run
	m.mu.Unlock()
	return run, nil
}

func (m *Manager) detachRunLocked(mc *managedChannel) *channelRun {
	mc.gen++
	if mc.restartCancel != nil {
		mc.restartCancel()
		mc.restartCancel = nil
	}
	run := mc.run
	if run == nil {
		return nil
	}
	run.stopped.Store(true)
	run.cancel()
	if run.recvCancel != nil {
		run.recvCancel()
		run.recvCancel = nil
	}
	if run.bindCancel != nil {
		run.bindCancel()
		run.bindCancel = nil
	}
	mc.run = nil
	return run
}

func (m *Manager) closeProcAsync(proc *plugin.Process) {
	m.wg.Go(func() { proc.Close() })
}

func (m *Manager) attachRunLocked(mc *managedChannel, proc *plugin.Process, host *channelHost) {
	ctx, cancel := context.WithCancel(m.ctx)
	run := &channelRun{
		proc:      proc,
		caps:      proc.Info.Caps,
		startedAt: time.Now(),
		queue:     make(chan func(context.Context), channelQueueSize),
		ctx:       ctx,
		cancel:    cancel,
	}
	host.run = run
	mc.run = run

	m.wg.Go(func() {
		for {
			select {
			case op := <-run.queue:
				op(ctx)
			case <-ctx.Done():
				return
			}
		}
	})

	if mc.needsReceiveLocked(run.caps) {
		m.startReceiveLocked(mc, run)
	} else if mc.row.Enabled {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY
		mc.lastErr = ""
	} else {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		mc.lastErr = ""
	}

	id := mc.row.ID
	m.wg.Go(func() { m.watchExit(id, run) })
}

func (m *Manager) startReceiveLocked(mc *managedChannel, run *channelRun) {
	recvCtx, recvCancel := context.WithCancel(run.ctx)
	run.recvCancel = recvCancel
	mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING
	mc.lastErr = ""
	id := mc.row.ID
	m.wg.Go(func() {
		err := run.proc.Receive(recvCtx)
		if recvCtx.Err() != nil || run.stopped.Load() {
			return
		}
		select {
		case <-run.proc.Exited():
			// watchExit owns unexpected process exits.
			return
		default:
		}
		m.mu.Lock()
		cur := m.channels[id]
		if cur == nil || cur.run != run {
			m.mu.Unlock()
			return
		}
		run.recvCancel = nil
		cur.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		if err != nil {
			cur.lastErr = err.Error()
		}
		snap := m.listLocked()
		m.mu.Unlock()
		m.emitChannels(snap)
	})
}

func (m *Manager) watchExit(id string, run *channelRun) {
	select {
	case <-run.proc.Exited():
	case <-m.ctx.Done():
		return
	}
	if run.stopped.Load() || m.ctx.Err() != nil {
		return
	}
	exitErr := run.proc.Err()
	run.cancel()

	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.run != run {
		m.mu.Unlock()
		return
	}
	mc.run = nil
	if !mc.row.Enabled && !mc.hasActiveBindLocked() {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		mc.lastErr = ""
		snap := m.listLocked()
		m.mu.Unlock()
		m.emitChannels(snap)
		return
	}
	if time.Since(run.startedAt) >= restartResetAfter {
		mc.restartBackoff = 0
	}
	if mc.restartBackoff == 0 {
		mc.restartBackoff = restartMinBackoff
	} else {
		mc.restartBackoff = min(mc.restartBackoff*2, restartMaxBackoff)
	}
	delay := mc.restartBackoff
	gen := mc.gen
	mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING
	if exitErr != nil {
		mc.lastErr = exitErr.Error()
	}
	rCtx, rCancel := context.WithCancel(m.ctx)
	mc.restartCancel = rCancel
	snap := m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)

	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-rCtx.Done():
		return
	}

	m.mu.Lock()
	mc = m.channels[id]
	if mc == nil || mc.gen != gen {
		m.mu.Unlock()
		return
	}
	pluginName := mc.row.Plugin
	path, ok := m.pluginPathLocked(pluginName)
	merged := mergeValues(mc.values, mc.secrets)
	state := bytes.Clone(mc.row.State)
	m.mu.Unlock()

	var (
		proc *plugin.Process
		host *channelHost
		err  error
	)
	if !ok {
		err = fmt.Errorf("插件 %q 未安装", pluginName)
	} else {
		proc, host, err = m.startProcess(rCtx, id, pluginName, path, merged, state)
	}

	m.mu.Lock()
	mc = m.channels[id]
	if mc == nil || mc.gen != gen {
		m.mu.Unlock()
		if proc != nil {
			m.closeProcAsync(proc)
		}
		return
	}
	mc.restartCancel = nil
	if err != nil {
		// Start, initialize or Open failed: stay in ERROR until config changes.
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		mc.lastErr = err.Error()
	} else {
		m.attachRunLocked(mc, proc, host)
	}
	snap = m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)
}

func (m *Manager) restartAfterBound(id string, gen uint64) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.gen != gen {
		m.mu.Unlock()
		return
	}
	oldRun := m.detachRunLocked(mc)
	gen = mc.gen
	enabled := mc.row.Enabled
	pluginName := mc.row.Plugin
	path, ok := m.pluginPathLocked(pluginName)
	merged := mergeValues(mc.values, mc.secrets)
	state := bytes.Clone(mc.row.State)
	if !enabled {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		mc.lastErr = ""
		snap := m.listLocked()
		m.mu.Unlock()
		if oldRun != nil {
			oldRun.proc.Close()
		}
		m.emitChannels(snap)
		return
	}
	m.mu.Unlock()

	if oldRun != nil {
		oldRun.proc.Close()
	}

	var (
		proc *plugin.Process
		host *channelHost
		err  error
	)
	if !ok {
		err = fmt.Errorf("插件 %q 未安装", pluginName)
	} else {
		proc, host, err = m.startProcess(m.ctx, id, pluginName, path, merged, state)
	}

	m.mu.Lock()
	mc = m.channels[id]
	if mc == nil || mc.gen != gen {
		m.mu.Unlock()
		if proc != nil {
			m.closeProcAsync(proc)
		}
		return
	}
	if err != nil {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		mc.lastErr = err.Error()
	} else {
		m.attachRunLocked(mc, proc, host)
	}
	snap := m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)
}

// --- plugin.Host implementation ---

type channelHost struct {
	m   *Manager
	id  string
	run *channelRun
}

var _ plugin.Host = (*channelHost)(nil)

func (h *channelHost) State(st plugin.State, err error) {
	state := hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING
	if st == plugin.Ready {
		state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY
	}
	h.m.mu.Lock()
	mc := h.m.channels[h.id]
	if mc == nil || mc.run != h.run {
		h.m.mu.Unlock()
		return
	}
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	if mc.state == state && mc.lastErr == errMsg {
		h.m.mu.Unlock()
		return
	}
	mc.state = state
	mc.lastErr = errMsg
	snap := h.m.listLocked()
	h.m.mu.Unlock()
	h.m.emitChannels(snap)
}

func (h *channelHost) Text(ctx context.Context, from plugin.From, quoted, text string) string {
	trimmed := strings.TrimSpace(text)
	if fields := strings.Fields(trimmed); len(fields) > 0 && (fields[0] == "/bind" || strings.HasPrefix(fields[0], "/bind@")) {
		return h.handleBind(from, fields)
	}
	if !h.allowInbound(from) {
		return ""
	}
	if quoted == "" {
		return "请引用回复一条通知消息来回答问题或继续对话。"
	}
	route, err := h.m.store.NotifyRouteByMessage(h.id, from.Chat, quoted)
	if errors.Is(err, sql.ErrNoRows) {
		return "找不到这条消息对应的会话，请引用回复最近的通知消息。"
	}
	if err != nil {
		return err.Error()
	}
	if len(route.Answers) > 0 {
		var answers []PromptAnswer
		if json.Unmarshal(route.Answers, &answers) == nil && len(answers) > 0 {
			if n, err := strconv.Atoi(trimmed); err == nil && n >= 1 && n <= len(answers) {
				return h.answerRoute(ctx, route, answers[n-1])
			}
		}
	}
	client, err := h.m.nodes.Client(route.NodeID)
	if err != nil {
		return connectMessage(err)
	}
	sessions := nodev1connect.NewSessionServiceClient(client)
	if route.Item != "" {
		if view, err := sessions.GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: route.Session, LastTurns: 1}); err == nil {
			for _, it := range view.Items {
				if it.Id != route.Item {
					continue
				}
				p := it.GetPrompt()
				if p != nil &&
					p.State == nodev1.PromptState_PROMPT_STATE_PENDING &&
					p.Kind == nodev1.PromptKind_PROMPT_KIND_QUESTION &&
					len(p.Questions) == 1 {
					_, err := sessions.AnswerPrompt(ctx, &nodev1.AnswerPromptRequest{
						Session: route.Session,
						Item:    route.Item,
						Option:  AllowOptionID(p),
						Text:    trimmed,
						Answers: []*nodev1.QuestionAnswer{{Answer: []string{trimmed}}},
					})
					if err != nil {
						return connectMessage(err)
					}
					return ""
				}
				break
			}
		}
	}
	_, err = sessions.SendMessage(ctx, &nodev1.SendMessageRequest{
		Session: route.Session,
		Text:    trimmed,
		Mode:    nodev1.SendMode_SEND_MODE_QUEUE,
	})
	if err != nil {
		return connectMessage(err)
	}
	return "已发送"
}

func (h *channelHost) Press(ctx context.Context, from plugin.From, routeID int64, idx int) string {
	if !h.allowInbound(from) {
		return ""
	}
	route, err := h.m.store.NotifyRoute(routeID)
	if errors.Is(err, sql.ErrNoRows) || route.ChannelID != h.id {
		return "找不到对应的请求，可能已过期。"
	}
	if err != nil {
		return err.Error()
	}
	var answers []PromptAnswer
	if err := json.Unmarshal(route.Answers, &answers); err != nil || idx < 0 || idx >= len(answers) {
		return "无效的选项。"
	}
	return h.answerRoute(ctx, route, answers[idx])
}

func (h *channelHost) answerRoute(ctx context.Context, route store.NotifyRouteRow, ans PromptAnswer) string {
	client, err := h.m.nodes.Client(route.NodeID)
	if err != nil {
		return connectMessage(err)
	}
	req := &nodev1.AnswerPromptRequest{
		Session: route.Session,
		Item:    route.Item,
		Option:  ans.Option,
	}
	for _, a := range ans.Answers {
		req.Answers = append(req.Answers, &nodev1.QuestionAnswer{Answer: a})
	}
	if _, err := nodev1connect.NewSessionServiceClient(client).AnswerPrompt(ctx, req); err != nil {
		return connectMessage(err)
	}
	return ""
}

func (h *channelHost) SaveState(_ context.Context, state json.RawMessage) error {
	h.m.mu.Lock()
	defer h.m.mu.Unlock()
	mc := h.m.channels[h.id]
	if mc == nil || mc.run != h.run {
		return nil
	}
	raw := bytes.Clone(state)
	if err := h.m.store.UpdateNotifyChannelState(h.id, raw); err != nil {
		return err
	}
	mc.row.State = raw
	return nil
}

func (h *channelHost) Window(w plugin.Window) {
	nw := &hubv1.NotifyWindow{
		Sent:   int32(w.Sent),
		Limit:  int32(w.Limit),
		Missed: int32(w.Missed),
	}
	if !w.Expire.IsZero() {
		nw.ExpireTime = timestamppb.New(w.Expire)
	}
	h.m.mu.Lock()
	mc := h.m.channels[h.id]
	if mc == nil || mc.run != h.run {
		h.m.mu.Unlock()
		return
	}
	mc.window = nw
	snap := h.m.listLocked()
	h.m.mu.Unlock()
	h.m.emitChannels(snap)
}

func (h *channelHost) BindProgress(p plugin.BindProgress) {
	h.m.mu.Lock()
	mc := h.m.channels[h.id]
	if mc == nil || mc.run != h.run {
		h.m.mu.Unlock()
		return
	}
	if len(p.QR) > 0 {
		mc.bindQR = bytes.Clone(p.QR)
	}
	if p.URL != "" {
		mc.bindQRURL = p.URL
	}
	mc.bindNeedsCode = p.NeedsCode
	snap := h.m.listLocked()
	h.m.mu.Unlock()
	h.m.emitChannels(snap)
}

func (h *channelHost) Bound(_ context.Context, secrets map[string]string, b plugin.Binding) error {
	binding := &hubv1.NotifyBinding{
		ChatId:      b.Chat,
		UserId:      b.User,
		DisplayName: b.Name,
		BindTime:    timestamppb.Now(),
	}
	bindingRaw, err := protojson.Marshal(binding)
	if err != nil {
		return err
	}

	h.m.mu.Lock()
	mc := h.m.channels[h.id]
	if mc == nil || mc.run != h.run {
		h.m.mu.Unlock()
		return nil
	}
	merged := maps.Clone(mc.secrets)
	if merged == nil {
		merged = make(map[string]string)
	}
	maps.Copy(merged, secrets)
	secretsJSON, err := json.Marshal(merged)
	if err != nil {
		h.m.mu.Unlock()
		return err
	}
	if err := h.m.store.UpdateNotifyChannelBound(h.id, secretsJSON, bindingRaw); err != nil {
		h.m.mu.Unlock()
		return err
	}
	mc.secrets = merged
	mc.row.Secrets = secretsJSON
	mc.binding = binding
	mc.row.Binding = bindingRaw
	mc.bindQR = nil
	mc.bindQRURL = ""
	mc.bindNeedsCode = false
	mc.bindExpire = time.Time{}
	mc.bindQRGen++
	mc.gen++
	gen := mc.gen
	snap := h.m.listLocked()
	h.m.mu.Unlock()

	h.m.emitChannels(snap)
	h.m.wg.Go(func() { h.m.restartAfterBound(h.id, gen) })
	return nil
}

func (h *channelHost) allowInbound(from plugin.From) bool {
	h.m.mu.Lock()
	defer h.m.mu.Unlock()
	mc := h.m.channels[h.id]
	if mc == nil || !mc.row.Enabled || !mc.row.AllowInbound || mc.binding == nil {
		return false
	}
	return mc.binding.ChatId == from.Chat && mc.binding.UserId == from.User
}

func (h *channelHost) handleBind(from plugin.From, fields []string) string {
	h.m.mu.Lock()
	mc := h.m.channels[h.id]
	if mc == nil {
		h.m.mu.Unlock()
		return ""
	}
	if !mc.hasActiveBindCodeLocked() {
		boundOther := mc.binding != nil && (mc.binding.ChatId != from.Chat || mc.binding.UserId != from.User)
		h.m.mu.Unlock()
		if boundOther {
			return ""
		}
		return "没有进行中的绑定，或绑定码已过期，请在设置页重新获取。"
	}
	if len(fields) != 2 || subtle.ConstantTimeCompare([]byte(fields[1]), []byte(mc.bindCode)) != 1 {
		h.m.mu.Unlock()
		return "绑定码不正确或已过期。"
	}
	binding := &hubv1.NotifyBinding{
		ChatId:      from.Chat,
		UserId:      from.User,
		DisplayName: from.Name,
		BindTime:    timestamppb.Now(),
	}
	raw, err := protojson.Marshal(binding)
	if err != nil {
		h.m.mu.Unlock()
		return err.Error()
	}
	if err := h.m.store.UpdateNotifyChannelBinding(mc.row.ID, raw); err != nil {
		h.m.mu.Unlock()
		return err.Error()
	}
	mc.binding = binding
	mc.row.Binding = raw
	mc.bindCode = ""
	mc.bindExpire = time.Time{}
	if mc.bindTimer != nil {
		mc.bindTimer.Stop()
		mc.bindTimer = nil
	}
	if mc.run != nil && !mc.needsReceiveLocked(mc.run.caps) {
		run := mc.run
		recvCancel := run.recvCancel
		run.recvCancel = nil
		if mc.row.Enabled {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY
		} else {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		}
		// Give the plugin a moment to send the "已绑定" reply before cancelling Receive.
		time.AfterFunc(bindReplyGrace, func() {
			if recvCancel != nil {
				recvCancel()
			}
			h.m.mu.Lock()
			cur := h.m.channels[h.id]
			var toClose *channelRun
			if cur != nil && cur.run == run && !cur.row.Enabled && !cur.hasActiveBindLocked() {
				toClose = h.m.detachRunLocked(cur)
			}
			h.m.mu.Unlock()
			if toClose != nil {
				h.m.closeProcAsync(toClose.proc)
			}
		})
	}
	snap := h.m.listLocked()
	h.m.mu.Unlock()

	h.m.emitChannels(snap)
	return "已绑定"
}

// --- Helpers ---

func (m *Manager) listLocked() []*hubv1.NotifyChannel {
	out := make([]*hubv1.NotifyChannel, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.channels[id].proto())
	}
	return out
}

func (m *Manager) emitChannels(channels []*hubv1.NotifyChannel) {
	m.publish(&hubv1.Event{
		Kind: &hubv1.Event_NotifyChannels{
			NotifyChannels: &hubv1.NotifyChannelsChanged{Channels: channels},
		},
	})
}

func (mc *managedChannel) proto() *hubv1.NotifyChannel {
	var secretsSet []string
	for k, v := range mc.secrets {
		if v != "" {
			secretsSet = append(secretsSet, k)
		}
	}
	slices.Sort(secretsSet)
	var fallback string
	if mc.row.FallbackChannel != "" {
		fallback = ids.Name(channelCollection, mc.row.FallbackChannel)
	}
	ch := &hubv1.NotifyChannel{
		Name:              ids.Name(channelCollection, mc.row.ID),
		Title:             mc.row.Title,
		Enabled:           mc.row.Enabled,
		Events:            slices.Clone(mc.events),
		InputDelaySeconds: mc.row.InputDelayS,
		AllowInbound:      mc.row.AllowInbound,
		Bot:               mc.row.Bot,
		Plugin:            mc.row.Plugin,
		Values:            maps.Clone(mc.values),
		SecretsSet:        secretsSet,
		FallbackChannel:   fallback,
	}
	if mc.binding != nil {
		ch.Binding = proto.Clone(mc.binding).(*hubv1.NotifyBinding)
	}
	st := &hubv1.NotifyChannelStatus{
		State:         mc.state,
		Error:         mc.lastErr,
		BindQrPng:     bytes.Clone(mc.bindQR),
		BindQrUrl:     mc.bindQRURL,
		BindNeedsCode: mc.bindNeedsCode,
	}
	if mc.hasActiveBindLocked() {
		st.BindCode = mc.bindCode
		st.BindExpireTime = timestamppb.New(mc.bindExpire)
	}
	if mc.window != nil {
		st.Window = proto.Clone(mc.window).(*hubv1.NotifyWindow)
	}
	ch.Status = st
	return ch
}

func decodeRow(r store.NotifyChannelRow) (*managedChannel, error) {
	mc := &managedChannel{
		row:     r,
		values:  make(map[string]string),
		secrets: make(map[string]string),
	}
	if err := json.Unmarshal([]byte(r.Events), &mc.events); err != nil {
		return nil, err
	}
	if len(r.Config) > 0 {
		if err := json.Unmarshal(r.Config, &mc.values); err != nil {
			return nil, err
		}
	}
	if len(r.Secrets) > 0 {
		if err := json.Unmarshal(r.Secrets, &mc.secrets); err != nil {
			return nil, err
		}
	}
	if len(r.Binding) > 0 {
		b := &hubv1.NotifyBinding{}
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(r.Binding, b); err != nil {
			return nil, err
		}
		mc.binding = b
	}
	return mc, nil
}

func splitValues(info plugin.Info, incoming, prevSecrets map[string]string) (values, secrets map[string]string, err error) {
	secretKeys := make(map[string]bool)
	for _, f := range info.Fields {
		if f.Type == plugin.FieldSecret {
			secretKeys[f.Key] = true
		}
	}
	values = make(map[string]string)
	secrets = maps.Clone(prevSecrets)
	if secrets == nil {
		secrets = make(map[string]string)
	}
	for k, v := range incoming {
		if secretKeys[k] {
			if v != "" {
				secrets[k] = v
			}
		} else {
			values[k] = v
		}
	}
	for _, f := range info.Fields {
		if !f.Required {
			continue
		}
		if f.ShowIfKey != "" && !slices.Contains(f.ShowIfValues, values[f.ShowIfKey]) {
			continue
		}
		if f.Type == plugin.FieldSecret {
			if secrets[f.Key] == "" {
				return nil, nil, connect.Errorf(connect.CodeInvalidArgument, "请填写 %s", f.Label)
			}
		} else if strings.TrimSpace(values[f.Key]) == "" {
			return nil, nil, connect.Errorf(connect.CodeInvalidArgument, "请填写 %s", f.Label)
		}
	}
	return values, secrets, nil
}

func mergeValues(values, secrets map[string]string) map[string]string {
	out := make(map[string]string, len(values)+len(secrets))
	maps.Copy(out, values)
	maps.Copy(out, secrets)
	return out
}

func connectMessage(err error) string {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

func randomSixDigits() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
