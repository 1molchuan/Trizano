package notify

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"slices"
	"strings"
	"sync"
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
)

const (
	channelCollection  = "notifyChannels"
	kindTelegram       = "telegram"
	kindLark           = "lark"
	kindWebhook        = "webhook"
	bindCodeTTL        = 5 * time.Minute
	routeMaxAge        = 7 * 24 * time.Hour
	routePruneInterval = 24 * time.Hour
	channelQueueSize   = 64
	bindReplyGrace     = 2 * time.Second
)

// Delivery is one notice ready to be fanned out to matching channels.
type Delivery struct {
	NodeID   string
	Session  string
	Item     string
	Notice   Notice
	Answers  []PromptAnswer
	MaxDelay time.Duration
}

type channelSecrets struct {
	BotToken   string `json:"bot_token,omitempty"`
	AppSecret  string `json:"app_secret,omitempty"`
	URL        string `json:"url,omitempty"`
	SignSecret string `json:"sign_secret,omitempty"`
}

type senderRun struct {
	ch     Channel
	isBot  bool
	queue  chan func(context.Context)
	cancel context.CancelFunc
}

type receiverRun struct {
	cancel context.CancelFunc
}

type managedChannel struct {
	row        store.NotifyChannelRow
	events     []hubv1.NoticeKind
	secrets    channelSecrets
	binding    *hubv1.NotifyBinding
	state      hubv1.NotifyChannelState
	lastErr    string
	bindCode   string
	bindExpire time.Time
	bindTimer  *time.Timer
	sender     *senderRun
	receiver   *receiverRun
}

// Manager owns configured notification channels, their worker and receiver
// goroutines, binding codes, the route table and NotifyService RPCs.
type Manager struct {
	ctx     context.Context
	cancel  context.CancelFunc
	store   *store.Store
	nodes   *nodes.Registry
	publish func(*hubv1.Event)

	mu       sync.Mutex
	channels map[string]*managedChannel
	order    []string
	wg       sync.WaitGroup
}

var _ hubv1connect.NotifyServiceHandler = (*Manager)(nil)

// NewManager loads persisted channels, starts enabled ones and runs periodic
// route cleanup until Close is called or ctx ends.
func NewManager(ctx context.Context, st *store.Store, reg *nodes.Registry, publish func(*hubv1.Event)) (*Manager, error) {
	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{
		ctx:      ctx,
		cancel:   cancel,
		store:    st,
		nodes:    reg,
		publish:  publish,
		channels: make(map[string]*managedChannel),
	}
	if err := st.PruneNotifyRoutes(time.Now().Add(-routeMaxAge)); err != nil {
		slog.Warn("prune notify routes", "err", err)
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
		m.startLocked(mc)
	}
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

// Close stops all channel workers, receivers and timers.
func (m *Manager) Close() {
	m.cancel()
	m.mu.Lock()
	for _, mc := range m.channels {
		if mc.bindTimer != nil {
			mc.bindTimer.Stop()
			mc.bindTimer = nil
		}
		if mc.sender != nil {
			mc.sender.cancel()
		}
		if mc.receiver != nil {
			mc.receiver.cancel()
		}
	}
	m.mu.Unlock()
	m.wg.Wait()
}

func newChannel(ch *hubv1.NotifyChannel) (Channel, error) {
	switch ch.Config.(type) {
	case *hubv1.NotifyChannel_Webhook:
		return newWebhook(ch)
	case *hubv1.NotifyChannel_Telegram:
		return nil, connect.NewError(connect.CodeUnimplemented, "尚未实现")
	case *hubv1.NotifyChannel_Lark:
		return nil, connect.NewError(connect.CodeUnimplemented, "尚未实现")
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "缺少渠道配置")
	}
}

// InputDelays returns the sorted unique INPUT delays of channels currently
// eligible to send INPUT notices.
func (m *Manager) InputDelays() []time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	var delays []time.Duration
	for _, id := range m.order {
		mc := m.channels[id]
		if !canSendKind(mc, hubv1.NoticeKind_NOTICE_KIND_INPUT) {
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
		if canSendKind(m.channels[id], kind) {
			return true
		}
	}
	return false
}

func canSendKind(mc *managedChannel, kind hubv1.NoticeKind) bool {
	if !mc.row.Enabled || mc.sender == nil {
		return false
	}
	if mc.sender.isBot && mc.binding == nil {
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

	m.mu.Lock()
	defer m.mu.Unlock()

	var alreadySent map[string]bool
	if d.Item != "" {
		existing, err := m.store.NotifyRoutesByPrompt(d.NodeID, d.Session, d.Item)
		if err != nil {
			slog.Warn("query notify routes", "err", err)
			return
		}
		alreadySent = make(map[string]bool, len(existing))
		for _, r := range existing {
			alreadySent[r.ChannelID] = true
		}
	}

	for _, id := range m.order {
		mc := m.channels[id]
		if !canSendKind(mc, d.Notice.Kind) {
			continue
		}
		if d.Notice.Kind == hubv1.NoticeKind_NOTICE_KIND_INPUT {
			if time.Duration(mc.row.InputDelayS)*time.Second > d.MaxDelay {
				continue
			}
			if alreadySent[id] {
				continue
			}
		}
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
			continue
		}
		sender := mc.sender
		chID := id
		op := func(ctx context.Context) {
			ref, err := sender.ch.Send(ctx, d.Notice, routeID)
			if err != nil {
				_ = m.store.DeleteNotifyRoute(routeID)
				m.recordSendError(chID, sender, err)
				return
			}
			if ref.Message != "" {
				if err := m.store.SetNotifyRouteMessage(routeID, ref.Chat, ref.Message); err != nil {
					slog.Warn("set notify route message", "route", routeID, "err", err)
				}
			}
			m.clearSendError(chID, sender)
		}
		select {
		case sender.queue <- op:
		default:
			_ = m.store.DeleteNotifyRoute(routeID)
			slog.Warn("notify channel queue full", "channel", id)
		}
	}
}

// PromptHandled rewrites every sent INPUT notice of (nodeID, session) on
// channels implementing Editor to remove buttons and mark it handled.
func (m *Manager) PromptHandled(nodeID, session string) {
	routes, err := m.store.NotifyRoutesForSessionPrompts(nodeID, session)
	if err != nil {
		slog.Warn("query session prompt routes", "node", nodeID, "session", session, "err", err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range routes {
		var n Notice
		if json.Unmarshal(r.Notice, &n) == nil && n.Handled != "" {
			continue
		}
		mc := m.channels[r.ChannelID]
		if mc == nil || mc.sender == nil {
			continue
		}
		editor, ok := mc.sender.ch.(Editor)
		if !ok {
			continue
		}
		routeID := r.ID
		op := func(ctx context.Context) {
			cur, err := m.store.NotifyRoute(routeID)
			if err != nil || cur.MsgID == "" {
				return
			}
			var orig Notice
			if err := json.Unmarshal(cur.Notice, &orig); err != nil || orig.Handled != "" {
				return
			}
			orig.Buttons = nil
			orig.Handled = "已处理"
			if err := editor.Edit(ctx, Ref{Chat: cur.ChatID, Message: cur.MsgID}, orig); err != nil {
				slog.Warn("edit handled notice", "route", routeID, "err", err)
				return
			}
			if raw, err := json.Marshal(orig); err == nil {
				_ = m.store.SetNotifyRouteNotice(routeID, raw)
			}
		}
		select {
		case mc.sender.queue <- op:
		default:
			slog.Warn("notify channel queue full for edit", "channel", r.ChannelID)
		}
	}
}

func (m *Manager) recordSendError(id string, sender *senderRun, err error) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.sender != sender {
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

func (m *Manager) clearSendError(id string, sender *senderRun) {
	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil || mc.sender != sender || mc.lastErr == "" || mc.state != hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY {
		m.mu.Unlock()
		return
	}
	mc.lastErr = ""
	snap := m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)
}

// --- NotifyService RPCs ---

func (m *Manager) ListChannels(context.Context, *hubv1.ListChannelsRequest) (*hubv1.ListChannelsResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return &hubv1.ListChannelsResponse{Channels: m.listLocked()}, nil
}

func (m *Manager) CreateChannel(ctx context.Context, req *hubv1.CreateChannelRequest) (*hubv1.CreateChannelResponse, error) {
	if req.Channel == nil || req.Channel.Config == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "缺少渠道配置")
	}
	if req.Channel.InputDelaySeconds < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "等待秒数不能为负")
	}
	kind, cfgBytes, secrets, err := splitConfig(req.Channel, channelSecrets{})
	if err != nil {
		return nil, err
	}
	eventsJSON, err := json.Marshal(req.Channel.Events)
	if err != nil {
		return nil, err
	}
	secretsJSON, err := json.Marshal(secrets)
	if err != nil {
		return nil, err
	}
	id := ids.New()
	mc := &managedChannel{
		row: store.NotifyChannelRow{
			ID:           id,
			Title:        strings.TrimSpace(req.Channel.Title),
			Kind:         kind,
			Enabled:      req.Channel.Enabled,
			AllowInbound: req.Channel.AllowInbound,
			InputDelayS:  req.Channel.InputDelaySeconds,
			Events:       string(eventsJSON),
			Config:       cfgBytes,
			Secrets:      secretsJSON,
		},
		events:  slices.Clone(req.Channel.Events),
		secrets: secrets,
	}
	ch, err := newChannel(mc.proto(true))
	if err != nil {
		return nil, wrapCreateErr(err)
	}
	bot, err := ch.Check(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	mc.row.Bot = bot

	m.mu.Lock()
	if err := m.store.CreateNotifyChannel(mc.row); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	m.channels[id] = mc
	m.order = append(m.order, id)
	m.startLocked(mc)
	out := mc.proto(false)
	snap := m.listLocked()
	m.mu.Unlock()

	m.emitChannels(snap)
	return &hubv1.CreateChannelResponse{Channel: out}, nil
}

func (m *Manager) UpdateChannel(ctx context.Context, req *hubv1.UpdateChannelRequest) (*hubv1.UpdateChannelResponse, error) {
	if req.Channel == nil || req.Channel.Config == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "缺少渠道配置")
	}
	if req.Channel.InputDelaySeconds < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "等待秒数不能为负")
	}
	id, ok := ids.ID(channelCollection, req.Channel.Name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的渠道名", req.Channel.Name)
	}

	m.mu.Lock()
	existing := m.channels[id]
	if existing == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Channel.Name)
	}
	oldKind := existing.row.Kind
	oldSecrets := existing.secrets
	oldBinding := proto.Clone(existing.binding).(*hubv1.NotifyBinding)
	m.mu.Unlock()

	kind, cfgBytes, secrets, err := splitConfig(req.Channel, oldSecrets)
	if err != nil {
		return nil, err
	}
	if kind != oldKind {
		return nil, connect.NewError(connect.CodeInvalidArgument, "不能更改渠道类型")
	}
	eventsJSON, err := json.Marshal(req.Channel.Events)
	if err != nil {
		return nil, err
	}
	secretsJSON, err := json.Marshal(secrets)
	if err != nil {
		return nil, err
	}
	candidate := &managedChannel{
		row: store.NotifyChannelRow{
			ID:           id,
			Title:        strings.TrimSpace(req.Channel.Title),
			Kind:         kind,
			Enabled:      req.Channel.Enabled,
			AllowInbound: req.Channel.AllowInbound,
			InputDelayS:  req.Channel.InputDelaySeconds,
			Events:       string(eventsJSON),
			Config:       cfgBytes,
			Secrets:      secretsJSON,
		},
		events:  slices.Clone(req.Channel.Events),
		secrets: secrets,
		binding: oldBinding,
	}
	ch, err := newChannel(candidate.proto(true))
	if err != nil {
		return nil, wrapCreateErr(err)
	}
	bot, err := ch.Check(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	candidate.row.Bot = bot

	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Channel.Name)
	}
	if err := m.store.UpdateNotifyChannel(candidate.row); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	m.stopRunnersLocked(mc)
	mc.row.Title = candidate.row.Title
	mc.row.Enabled = candidate.row.Enabled
	mc.row.AllowInbound = candidate.row.AllowInbound
	mc.row.InputDelayS = candidate.row.InputDelayS
	mc.row.Events = candidate.row.Events
	mc.row.Config = candidate.row.Config
	mc.row.Secrets = candidate.row.Secrets
	mc.row.Bot = candidate.row.Bot
	mc.events = candidate.events
	mc.secrets = candidate.secrets
	mc.lastErr = ""
	m.startLocked(mc)
	out := mc.proto(false)
	snap := m.listLocked()
	m.mu.Unlock()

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
	if _, err := m.store.DeleteNotifyChannel(id); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	if mc.bindTimer != nil {
		mc.bindTimer.Stop()
		mc.bindTimer = nil
	}
	m.stopRunnersLocked(mc)
	delete(m.channels, id)
	m.order = slices.DeleteFunc(m.order, func(o string) bool { return o == id })
	snap := m.listLocked()
	m.mu.Unlock()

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
	full := mc.proto(true)
	m.mu.Unlock()

	ch, err := newChannel(full)
	if err != nil {
		return nil, err
	}
	if _, isBot := ch.(Receiver); isBot && full.Binding == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "请先绑定机器人")
	}
	_, err = ch.Send(ctx, Notice{
		Kind:  hubv1.NoticeKind_NOTICE_KIND_COMPLETED,
		Title: "Trizano 测试通知",
		Body:  "如果你看到这条消息，说明通知渠道配置正常。",
	}, 0)
	if err != nil {
		return nil, err
	}
	return &hubv1.TestChannelResponse{}, nil
}

func (m *Manager) StartBinding(_ context.Context, req *hubv1.StartBindingRequest) (*hubv1.StartBindingResponse, error) {
	id, ok := ids.ID(channelCollection, req.Name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是有效的渠道名", req.Name)
	}
	code, err := randomSixDigits()
	if err != nil {
		return nil, err
	}
	expire := time.Now().Add(bindCodeTTL)

	m.mu.Lock()
	mc := m.channels[id]
	if mc == nil {
		m.mu.Unlock()
		return nil, connect.Errorf(connect.CodeNotFound, "找不到渠道 %q", req.Name)
	}
	if mc.row.Kind == kindWebhook {
		m.mu.Unlock()
		return nil, connect.NewError(connect.CodeFailedPrecondition, "Webhook 渠道不需要绑定")
	}
	if mc.receiver == nil {
		ch, err := newChannel(mc.proto(true))
		if err != nil {
			m.mu.Unlock()
			return nil, err
		}
		if recv, ok := ch.(Receiver); ok {
			m.startReceiverLocked(mc, recv)
		}
	}
	if mc.bindTimer != nil {
		mc.bindTimer.Stop()
	}
	mc.bindCode = code
	mc.bindExpire = expire
	mc.bindTimer = time.AfterFunc(bindCodeTTL, func() {
		m.expireBindCode(id, code)
	})
	snap := m.listLocked()
	m.mu.Unlock()

	m.emitChannels(snap)
	return &hubv1.StartBindingResponse{
		Code:       code,
		ExpireTime: timestamppb.New(expire),
	}, nil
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
	if !mc.needsReceiveLocked() && mc.receiver != nil {
		mc.receiver.cancel()
		mc.receiver = nil
		if mc.row.Enabled {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY
		} else {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		}
	}
	snap := m.listLocked()
	m.mu.Unlock()
	m.emitChannels(snap)
}

// --- Channel runners ---

func (mc *managedChannel) hasActiveBindLocked() bool {
	return mc.bindCode != "" && time.Now().Before(mc.bindExpire)
}

func (mc *managedChannel) needsReceiveLocked() bool {
	return mc.hasActiveBindLocked() || (mc.row.Enabled && mc.binding != nil && mc.row.AllowInbound)
}

func (m *Manager) stopRunnersLocked(mc *managedChannel) {
	if mc.sender != nil {
		mc.sender.cancel()
		mc.sender = nil
	}
	if mc.receiver != nil {
		mc.receiver.cancel()
		mc.receiver = nil
	}
}

func (m *Manager) startLocked(mc *managedChannel) {
	needRecv := mc.needsReceiveLocked()
	if !mc.row.Enabled && !needRecv {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		mc.lastErr = ""
		return
	}
	ch, err := newChannel(mc.proto(true))
	if err != nil {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		mc.lastErr = err.Error()
		return
	}
	recv, isBot := ch.(Receiver)
	if mc.row.Enabled {
		m.startSenderLocked(mc, ch, isBot)
	}
	if isBot && needRecv {
		m.startReceiverLocked(mc, recv)
	} else if mc.row.Enabled {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY
	} else {
		mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
	}
}

func (m *Manager) startSenderLocked(mc *managedChannel, ch Channel, isBot bool) {
	ctx, cancel := context.WithCancel(m.ctx)
	run := &senderRun{
		ch:     ch,
		isBot:  isBot,
		queue:  make(chan func(context.Context), channelQueueSize),
		cancel: cancel,
	}
	mc.sender = run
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
}

func (m *Manager) startReceiverLocked(mc *managedChannel, recv Receiver) {
	ctx, cancel := context.WithCancel(m.ctx)
	run := &receiverRun{cancel: cancel}
	mc.receiver = run
	mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING
	mc.lastErr = ""
	in := &channelInbox{m: m, id: mc.row.ID, run: run}
	m.wg.Go(func() {
		err := recv.Receive(ctx, in)
		if ctx.Err() != nil {
			return
		}
		m.mu.Lock()
		cur := m.channels[mc.row.ID]
		if cur == nil || cur.receiver != run {
			m.mu.Unlock()
			return
		}
		cur.receiver = nil
		cur.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
		if err != nil {
			cur.lastErr = err.Error()
		}
		snap := m.listLocked()
		m.mu.Unlock()
		m.emitChannels(snap)
	})
}

// --- Inbox implementation ---

type channelInbox struct {
	m   *Manager
	id  string
	run *receiverRun
}

func (in *channelInbox) State(state hubv1.NotifyChannelState, err error) {
	in.m.mu.Lock()
	mc := in.m.channels[in.id]
	if mc == nil || mc.receiver != in.run {
		in.m.mu.Unlock()
		return
	}
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	if mc.state == state && mc.lastErr == errMsg {
		in.m.mu.Unlock()
		return
	}
	mc.state = state
	mc.lastErr = errMsg
	snap := in.m.listLocked()
	in.m.mu.Unlock()
	in.m.emitChannels(snap)
}

func (in *channelInbox) Text(ctx context.Context, from From, quoted, text string) string {
	trimmed := strings.TrimSpace(text)
	if fields := strings.Fields(trimmed); len(fields) > 0 && (fields[0] == "/bind" || strings.HasPrefix(fields[0], "/bind@")) {
		return in.handleBind(from, fields)
	}
	if !in.allowInbound(from) {
		return ""
	}
	if quoted == "" {
		return "请引用回复一条通知消息来回答问题或继续对话。"
	}
	route, err := in.m.store.NotifyRouteByMessage(in.id, from.Chat, quoted)
	if errors.Is(err, sql.ErrNoRows) {
		return "找不到这条消息对应的会话，请引用回复最近的通知消息。"
	}
	if err != nil {
		return err.Error()
	}
	client, err := in.m.nodes.Client(route.NodeID)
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

func (in *channelInbox) Press(ctx context.Context, from From, routeID int64, idx int) string {
	if !in.allowInbound(from) {
		return ""
	}
	route, err := in.m.store.NotifyRoute(routeID)
	if errors.Is(err, sql.ErrNoRows) || route.ChannelID != in.id {
		return "找不到对应的请求，可能已过期。"
	}
	if err != nil {
		return err.Error()
	}
	var answers []PromptAnswer
	if err := json.Unmarshal(route.Answers, &answers); err != nil || idx < 0 || idx >= len(answers) {
		return "无效的选项。"
	}
	client, err := in.m.nodes.Client(route.NodeID)
	if err != nil {
		return connectMessage(err)
	}
	ans := answers[idx]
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

func (in *channelInbox) allowInbound(from From) bool {
	in.m.mu.Lock()
	defer in.m.mu.Unlock()
	mc := in.m.channels[in.id]
	if mc == nil || !mc.row.Enabled || !mc.row.AllowInbound || mc.binding == nil {
		return false
	}
	return mc.binding.ChatId == from.Chat && mc.binding.UserId == from.User
}

func (in *channelInbox) handleBind(from From, fields []string) string {
	in.m.mu.Lock()
	mc := in.m.channels[in.id]
	if mc == nil {
		in.m.mu.Unlock()
		return ""
	}
	if !mc.hasActiveBindLocked() {
		boundOther := mc.binding != nil && (mc.binding.ChatId != from.Chat || mc.binding.UserId != from.User)
		in.m.mu.Unlock()
		if boundOther {
			return ""
		}
		return "没有进行中的绑定，或绑定码已过期，请在设置页重新获取。"
	}
	if len(fields) != 2 || subtle.ConstantTimeCompare([]byte(fields[1]), []byte(mc.bindCode)) != 1 {
		in.m.mu.Unlock()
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
		in.m.mu.Unlock()
		return err.Error()
	}
	if err := in.m.store.UpdateNotifyChannelBinding(mc.row.ID, raw); err != nil {
		in.m.mu.Unlock()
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
	// Rebuild the sender immediately with the new binding so outgoing notices
	// work right away, while letting this Receiver finish replying "已绑定".
	if mc.sender != nil {
		mc.sender.cancel()
		mc.sender = nil
	}
	if mc.row.Enabled {
		if ch, err := newChannel(mc.proto(true)); err == nil {
			_, isBot := ch.(Receiver)
			in.m.startSenderLocked(mc, ch, isBot)
		} else {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR
			mc.lastErr = err.Error()
		}
	}
	if !mc.needsReceiveLocked() && mc.receiver != nil {
		oldRecv := mc.receiver
		mc.receiver = nil
		if mc.row.Enabled {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY
		} else {
			mc.state = hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED
		}
		time.AfterFunc(bindReplyGrace, oldRecv.cancel)
	}
	snap := in.m.listLocked()
	in.m.mu.Unlock()

	in.m.emitChannels(snap)
	return "已绑定"
}

// --- Helpers ---

func (m *Manager) listLocked() []*hubv1.NotifyChannel {
	out := make([]*hubv1.NotifyChannel, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.channels[id].proto(false))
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

func (mc *managedChannel) proto(withSecrets bool) *hubv1.NotifyChannel {
	ch := &hubv1.NotifyChannel{
		Name:              ids.Name(channelCollection, mc.row.ID),
		Title:             mc.row.Title,
		Enabled:           mc.row.Enabled,
		Events:            slices.Clone(mc.events),
		InputDelaySeconds: mc.row.InputDelayS,
		AllowInbound:      mc.row.AllowInbound,
		Bot:               mc.row.Bot,
	}
	if mc.binding != nil {
		ch.Binding = proto.Clone(mc.binding).(*hubv1.NotifyBinding)
	}
	unmarshal := protojson.UnmarshalOptions{DiscardUnknown: true}
	switch mc.row.Kind {
	case kindTelegram:
		cfg := &hubv1.TelegramConfig{}
		_ = unmarshal.Unmarshal(mc.row.Config, cfg)
		cfg.HasBotToken = mc.secrets.BotToken != ""
		if withSecrets {
			cfg.BotToken = mc.secrets.BotToken
		}
		ch.Config = &hubv1.NotifyChannel_Telegram{Telegram: cfg}
	case kindLark:
		cfg := &hubv1.LarkConfig{}
		_ = unmarshal.Unmarshal(mc.row.Config, cfg)
		cfg.HasAppSecret = mc.secrets.AppSecret != ""
		if withSecrets {
			cfg.AppSecret = mc.secrets.AppSecret
		}
		ch.Config = &hubv1.NotifyChannel_Lark{Lark: cfg}
	case kindWebhook:
		cfg := &hubv1.WebhookConfig{}
		_ = unmarshal.Unmarshal(mc.row.Config, cfg)
		cfg.HasUrl = mc.secrets.URL != ""
		cfg.HasSignSecret = mc.secrets.SignSecret != ""
		if withSecrets {
			cfg.Url = mc.secrets.URL
			cfg.SignSecret = mc.secrets.SignSecret
		}
		ch.Config = &hubv1.NotifyChannel_Webhook{Webhook: cfg}
	}
	if !withSecrets {
		st := &hubv1.NotifyChannelStatus{
			State: mc.state,
			Error: mc.lastErr,
		}
		if mc.hasActiveBindLocked() {
			st.BindCode = mc.bindCode
			st.BindExpireTime = timestamppb.New(mc.bindExpire)
		}
		ch.Status = st
	}
	return ch
}

func decodeRow(r store.NotifyChannelRow) (*managedChannel, error) {
	mc := &managedChannel{row: r}
	if err := json.Unmarshal([]byte(r.Events), &mc.events); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(r.Secrets, &mc.secrets); err != nil {
		return nil, err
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

func splitConfig(ch *hubv1.NotifyChannel, prev channelSecrets) (string, []byte, channelSecrets, error) {
	secrets := prev
	switch c := ch.Config.(type) {
	case *hubv1.NotifyChannel_Telegram:
		if c.Telegram.BotToken != "" {
			secrets.BotToken = c.Telegram.BotToken
		}
		clean := proto.Clone(c.Telegram).(*hubv1.TelegramConfig)
		clean.BotToken = ""
		clean.HasBotToken = false
		raw, err := protojson.Marshal(clean)
		return kindTelegram, raw, secrets, err
	case *hubv1.NotifyChannel_Lark:
		if c.Lark.AppSecret != "" {
			secrets.AppSecret = c.Lark.AppSecret
		}
		clean := proto.Clone(c.Lark).(*hubv1.LarkConfig)
		clean.AppSecret = ""
		clean.HasAppSecret = false
		raw, err := protojson.Marshal(clean)
		return kindLark, raw, secrets, err
	case *hubv1.NotifyChannel_Webhook:
		if c.Webhook.Url != "" {
			secrets.URL = c.Webhook.Url
		}
		if c.Webhook.SignSecret != "" {
			secrets.SignSecret = c.Webhook.SignSecret
		}
		clean := proto.Clone(c.Webhook).(*hubv1.WebhookConfig)
		clean.Url = ""
		clean.HasUrl = false
		clean.SignSecret = ""
		clean.HasSignSecret = false
		raw, err := protojson.Marshal(clean)
		return kindWebhook, raw, secrets, err
	default:
		return "", nil, channelSecrets{}, connect.NewError(connect.CodeInvalidArgument, "缺少渠道配置")
	}
}

func wrapCreateErr(err error) error {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce
	}
	return connect.NewError(connect.CodeInvalidArgument, err.Error())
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
