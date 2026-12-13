package fixture

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The hub's side of the settings' devices, notifications and about pages:
// the devices that may sign in, the notification plugins and channels, and
// the hub's upgrade.

// BindCode is the code StartBinding gives a bot that binds by "/bind".
const BindCode = "483920"

// bindTime is how long a binding code or QR code lasts, as the hub's.
const bindTime = 10 * time.Minute

func sampleDevices(now time.Time) []*hubv1.Device {
	seen := func(ago time.Duration) *timestamppb.Timestamp { return timestamppb.New(now.Add(-ago)) }
	return []*hubv1.Device{
		{Name: "devices/d1", Title: "Trizano Native", Kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY, LastSeenTime: seen(0)},
		{Name: "devices/d2", Title: "Safari · MacBook", Kind: hubv1.DeviceKind_DEVICE_KIND_PASSKEY, LastSeenTime: seen(26 * time.Hour)},
		{Name: "devices/d3", Title: "Pixel 9", Kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY, LastSeenTime: seen(3 * time.Hour)},
		{Name: "devices/d4", Title: "桌面端 · Windows", Kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY},
	}
}

// samplePlugins are the plugins of the hub's release and one added by path:
// Telegram, which binds by "/bind"; WeChat, by a QR code, writing within a
// window; a webhook, whose form shows a field by another's value; Feishu,
// not downloaded yet; and ntfy, a program of the owner's.
func samplePlugins() []*hubv1.NotifyPlugin {
	return []*hubv1.NotifyPlugin{
		{Name: "telegram", Title: "Telegram", Official: true, Installed: true, Version: "0.13.0",
			Description:  "1. 在 Telegram 里找 **@BotFather** 新建机器人\n2. 把它给的 token 填在下面",
			Capabilities: &hubv1.NotifyCapabilities{Receive: true, Edit: true},
			Fields: []*hubv1.NotifyField{
				{Key: "token", Label: "Bot Token", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SECRET, Required: true, Placeholder: "123456:ABC…"},
				{Key: "proxy", Label: "代理", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_STRING, Advanced: true, Placeholder: "socks5://127.0.0.1:1080", Help: "连不上 Telegram 时经它转发。"},
			}},
		{Name: "weixin", Title: "微信", Official: true, Installed: true, Version: "0.13.0",
			Capabilities: &hubv1.NotifyCapabilities{Receive: true, BindQr: true, Window: true}},
		{Name: "webhook", Title: "Webhook", Official: true, Installed: true, Version: "0.13.0",
			Fields: []*hubv1.NotifyField{
				{Key: "url", Label: "地址", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_STRING, Required: true, Placeholder: "https://example.com/hook"},
				{Key: "method", Label: "方法", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SELECT, DefaultValue: "POST",
					Options: []*hubv1.NotifyFieldOption{{Value: "POST"}, {Value: "GET", Label: "GET（参数在网址里）"}}},
				{Key: "body", Label: "消息体模板", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_TEXT, ShowIfKey: "method", ShowIfValues: []string{"POST"}, Help: "{{title}} 和 {{body}} 会被替换。"},
				{Key: "secret", Label: "签名密钥", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SECRET, Advanced: true},
			}},
		{Name: "lark", Title: "飞书", Official: true, Description: "飞书自建应用机器人，可在群里按按钮批准。"},
		{Name: "ntfy", Title: "ntfy", Installed: true, Version: "1.2.0", Path: "/usr/local/bin/trizano-notify-ntfy",
			Fields: []*hubv1.NotifyField{{Key: "topic", Label: "主题", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_STRING, Required: true}}},
	}
}

// sampleChannels are the entry's channels: a Telegram bot not bound yet, a
// WeChat bot bound, whose window is open, and a webhook turned off.
func sampleChannels(now time.Time) []*hubv1.NotifyChannel {
	ready := &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY}
	all := []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_COMPLETED, hubv1.NoticeKind_NOTICE_KIND_FAILED}
	return []*hubv1.NotifyChannel{
		{Name: "notifyChannels/c1", Title: "Telegram", Enabled: true, Plugin: "telegram", Bot: "@trizano_bot", Status: ready,
			Events: []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_FAILED}, InputDelaySeconds: 10, AllowInbound: true,
			Values: map[string]string{}, SecretsSet: []string{"token"}},
		{Name: "notifyChannels/c2", Title: "微信", Enabled: true, Plugin: "weixin", Events: all, InputDelaySeconds: 10, AllowInbound: true,
			Binding: &hubv1.NotifyBinding{UserId: "wx-1", DisplayName: "我"},
			Status: &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY,
				Window: &hubv1.NotifyWindow{ExpireTime: timestamppb.New(now.Add(5 * time.Hour)), Sent: 3, Limit: 10}}},
		{Name: "notifyChannels/c3", Title: "构建通知", Plugin: "webhook", InputDelaySeconds: 10,
			Events: []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_COMPLETED, hubv1.NoticeKind_NOTICE_KIND_FAILED},
			Values: map[string]string{"url": "https://hooks.example.com/build", "method": "POST"},
			Status: &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED}},
	}
}

// Versions gives the sample machines online the programs they run, as the
// about page lists them, and has the VPS wait for the hub's build. Call it
// as the samples arrived, outside a view's body.
func Versions(m *state.App) {
	builds := map[string]*nodev1.NodeInfo{
		"mac-mini": {Version: "0.13.0", Build: "a1b2c3d4", Os: "darwin", Arch: "arm64"},
		"vps":      {Version: "0.12.0", Build: "9f8e7d6c", Os: "linux", Arch: "amd64"},
	}
	for _, n := range m.Nodes.Peek() {
		if info, ok := builds[n.ID]; ok {
			next := proto.Clone(n.Info.Peek()).(*hubv1.Node)
			next.Info, next.EntryHost = info, n.ID == "mac-mini"
			if n.ID == "vps" {
				next.PendingBuild = "a1b2c3d4"
			}
			n.Info.Set(next)
		}
	}
}

// auth is the AuthService of the sample hub: once this device signed out or
// was removed, the hub refuses it, which signs the model out as the
// client's interceptor does.
type auth struct {
	hubv1connect.AuthServiceClient
	a *actions
}

func (s auth) Logout(context.Context, *hubv1.LogoutRequest) (*hubv1.LogoutResponse, error) {
	s.a.signedOut = true
	return &hubv1.LogoutResponse{}, nil
}

func (s auth) Me(context.Context, *hubv1.MeRequest) (*hubv1.MeResponse, error) {
	if s.a.signedOut {
		s.a.m.Reset()
		s.a.m.SignedIn.Set(false)
		return nil, connect.NewError(connect.CodeUnauthenticated, "未登录")
	}
	return &hubv1.MeResponse{Device: s.a.m.Me.Peek()}, nil
}

func (d devices) ListDevices(context.Context, *hubv1.ListDevicesRequest) (*hubv1.ListDevicesResponse, error) {
	return &hubv1.ListDevicesResponse{Devices: d.a.devices}, nil
}

func (d devices) RevokeDevice(_ context.Context, req *hubv1.RevokeDeviceRequest) (*hubv1.RevokeDeviceResponse, error) {
	d.a.devices = slices.DeleteFunc(slices.Clone(d.a.devices), func(x *hubv1.Device) bool { return x.GetName() == req.GetName() })
	if req.GetName() == d.a.m.Me.Peek().GetName() {
		d.a.signedOut = true
	}
	return &hubv1.RevokeDeviceResponse{}, nil
}

// notifier is the NotifyService of the sample hub: what changes a channel
// tells the model as the hub's NotifyChannelsChanged does. A channel titled
// "失败" fails its test, as a platform refusing it.
type notifier struct {
	hubv1connect.NotifyServiceClient
	a *actions
}

func (n notifier) ListPlugins(context.Context, *hubv1.ListPluginsRequest) (*hubv1.ListPluginsResponse, error) {
	return &hubv1.ListPluginsResponse{Plugins: n.a.plugins}, nil
}

func (n notifier) InstallPlugin(_ context.Context, req *hubv1.InstallPluginRequest) (*hubv1.InstallPluginResponse, error) {
	if p := req.GetPath(); p != "" {
		plugin := &hubv1.NotifyPlugin{Name: path.Base(p), Title: path.Base(p), Installed: true, Version: "dev", Path: p}
		n.a.plugins = append(slices.Clip(n.a.plugins), plugin)
		return &hubv1.InstallPluginResponse{Plugin: plugin}, nil
	}
	i := slices.IndexFunc(n.a.plugins, func(p *hubv1.NotifyPlugin) bool { return p.GetName() == req.GetName() })
	plugin := proto.Clone(n.a.plugins[i]).(*hubv1.NotifyPlugin)
	plugin.Installed, plugin.Version = true, "0.13.0"
	plugin.Fields = []*hubv1.NotifyField{
		{Key: "app_id", Label: "App ID", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_STRING, Required: true},
		{Key: "app_secret", Label: "App Secret", Type: hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SECRET, Required: true},
	}
	n.a.plugins = slices.Clone(n.a.plugins)
	n.a.plugins[i] = plugin
	return &hubv1.InstallPluginResponse{Plugin: plugin}, nil
}

func (n notifier) RemovePlugin(_ context.Context, req *hubv1.RemovePluginRequest) (*hubv1.RemovePluginResponse, error) {
	n.a.plugins = slices.DeleteFunc(slices.Clone(n.a.plugins), func(p *hubv1.NotifyPlugin) bool { return p.GetName() == req.GetName() })
	return &hubv1.RemovePluginResponse{}, nil
}

func (n notifier) ListChannels(context.Context, *hubv1.ListChannelsRequest) (*hubv1.ListChannelsResponse, error) {
	return &hubv1.ListChannelsResponse{Channels: n.a.m.NotifyChannels.Peek()}, nil
}

// running is the status of a channel as it is turned on or off.
func running(c *hubv1.NotifyChannel) *hubv1.NotifyChannelStatus {
	if c.GetEnabled() {
		return &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY}
	}
	return &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_STOPPED}
}

func (n notifier) CreateChannel(_ context.Context, req *hubv1.CreateChannelRequest) (*hubv1.CreateChannelResponse, error) {
	n.a.next++
	c := proto.Clone(req.GetChannel()).(*hubv1.NotifyChannel)
	c.Name, c.Status = fmt.Sprintf("notifyChannels/n%d", n.a.next), running(c)
	n.a.m.NotifyChannels.Set(append(slices.Clip(n.a.m.NotifyChannels.Peek()), c))
	return &hubv1.CreateChannelResponse{Channel: c}, nil
}

// change replaces the channel of the name with what edit makes of a copy.
func (n notifier) change(name string, edit func(c *hubv1.NotifyChannel)) *hubv1.NotifyChannel {
	list := slices.Clone(n.a.m.NotifyChannels.Peek())
	i := slices.IndexFunc(list, func(c *hubv1.NotifyChannel) bool { return c.GetName() == name })
	c := proto.Clone(list[i]).(*hubv1.NotifyChannel)
	edit(c)
	list[i] = c
	n.a.m.NotifyChannels.Set(list)
	return c
}

func (n notifier) UpdateChannel(_ context.Context, req *hubv1.UpdateChannelRequest) (*hubv1.UpdateChannelResponse, error) {
	next := req.GetChannel()
	c := n.change(next.GetName(), func(c *hubv1.NotifyChannel) {
		binding, secrets := c.Binding, c.SecretsSet
		proto.Reset(c)
		proto.Merge(c, next)
		c.Binding, c.Status, c.SecretsSet = binding, running(next), secrets
	})
	return &hubv1.UpdateChannelResponse{Channel: c}, nil
}

func (n notifier) DeleteChannel(_ context.Context, req *hubv1.DeleteChannelRequest) (*hubv1.DeleteChannelResponse, error) {
	n.a.m.NotifyChannels.Set(slices.DeleteFunc(slices.Clone(n.a.m.NotifyChannels.Peek()), func(c *hubv1.NotifyChannel) bool { return c.GetName() == req.GetName() }))
	return &hubv1.DeleteChannelResponse{}, nil
}

func (n notifier) TestChannel(_ context.Context, req *hubv1.TestChannelRequest) (*hubv1.TestChannelResponse, error) {
	for _, c := range n.a.m.NotifyChannels.Peek() {
		if c.GetName() == req.GetName() && c.GetTitle() == "失败" {
			return nil, connect.NewError(connect.CodeUnavailable, "Bad Request: chat not found")
		}
	}
	return &hubv1.TestChannelResponse{}, nil
}

// StartBinding gives a bot that binds by "/bind" BindCode, and one that
// binds by scanning a QR code to scan, which then asks for the number the
// phone shows.
func (n notifier) StartBinding(_ context.Context, req *hubv1.StartBindingRequest) (*hubv1.StartBindingResponse, error) {
	expire := timestamppb.New(time.Now().Add(bindTime))
	var code string
	n.change(req.GetName(), func(c *hubv1.NotifyChannel) {
		st := proto.Clone(c.GetStatus()).(*hubv1.NotifyChannelStatus)
		if c.GetPlugin() == "weixin" {
			st.BindQrPng, st.BindQrUrl, st.BindNeedsCode = qrCode(), "https://example.com/weixin-bind", true
		} else {
			code, st.BindCode = BindCode, BindCode
		}
		st.BindExpireTime = expire
		c.Status = st
	})
	return &hubv1.StartBindingResponse{Code: code, ExpireTime: expire}, nil
}

func (n notifier) SubmitBindingCode(_ context.Context, req *hubv1.SubmitBindingCodeRequest) (*hubv1.SubmitBindingCodeResponse, error) {
	n.change(req.GetName(), func(c *hubv1.NotifyChannel) {
		c.Binding = &hubv1.NotifyBinding{UserId: "wx-1", DisplayName: "我"}
		c.Status = &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY}
	})
	return &hubv1.SubmitBindingCodeResponse{}, nil
}

// qrModules is the side of the sample QR code, in modules: version 2's.
const qrModules = 25

// qrCode is a picture of a QR code's look, a pixel a module.
func qrCode() []byte {
	img := image.NewGray(image.Rect(0, 0, qrModules, qrModules))
	finder := func(x, y, ox, oy int) bool {
		dx, dy := x-ox, y-oy
		if dx < 0 || dy < 0 || dx > 6 || dy > 6 {
			return false
		}
		ring := max(abs(dx-3), abs(dy-3))
		return ring != 2
	}
	for y := range qrModules {
		for x := range qrModules {
			dark := (x*7+y*13+x*y)%3 == 0
			for _, o := range [][2]int{{0, 0}, {qrModules - 7, 0}, {0, qrModules - 7}} {
				if x >= o[0]-1 && x <= o[0]+7 && y >= o[1]-1 && y <= o[1]+7 {
					dark = finder(x, y, o[0], o[1])
				}
			}
			if !dark {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func abs(v int) int { return max(v, -v) }

// hubUpdates is the HubService of the sample hub: a check tells nothing
// new but when it ran, and an upgrade of the version available starts, as
// the hub's HubUpdateChanged tells.
type hubUpdates struct {
	hubv1connect.HubServiceClient
	a *actions
}

func (h hubUpdates) CheckHubUpdate(context.Context, *hubv1.CheckHubUpdateRequest) (*hubv1.CheckHubUpdateResponse, error) {
	u := proto.Clone(h.a.m.HubUpdate.Peek()).(*hubv1.HubUpdate)
	u.CheckedAt, u.CheckError = time.Now().UnixMilli(), ""
	return &hubv1.CheckHubUpdateResponse{Update: u}, nil
}

func (h hubUpdates) UpgradeHub(_ context.Context, req *hubv1.UpgradeHubRequest) (*hubv1.UpgradeHubResponse, error) {
	u := proto.Clone(h.a.m.HubUpdate.Peek()).(*hubv1.HubUpdate)
	if req.GetVersion() != u.GetAvailableVersion() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "要升级的版本不是可用的新版本")
	}
	u.Upgrading, u.UpgradeError = true, ""
	h.a.m.PutHubUpdate(u, false)
	return &hubv1.UpgradeHubResponse{}, nil
}
