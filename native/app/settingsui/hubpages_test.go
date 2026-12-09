package settingsui

// What the devices, notification channels and about pages do, as the web's
// DeviceSettings, NotifySettings and AboutSettings:
//
//  1. The entries of the roster show by title and origin, the one this
//     window uses marked; with none, the entry in use "未配置对外地址".
//                                     TestEntriesListTheRoster
//  2. 添加入口 opens the steps: the address of this entry filled in, the
//     addresses typed going into the commands, trimmed of their slashes;
//     copying the command checks for 1.8 s; Escape closes the dialog alone.
//                                     TestAddEntryDialog
//  3. The devices show their kind, this one marked, when each was last used
//     as the time format says; they load again as the roster changes.
//                                     TestDevicesListed
//  4. 移除 another device asks first, then removes it; 取消 keeps it.
//                                     TestRevokeAnotherDevice
//  5. 退出登录, and removing this device, take the window back to signing
//     in at once.                     TestSignOutLeavesTheWindow
//  6. A channel shows its title, plugin and state, its bot, binding, what
//     it sends and its error; with none, "还没有配置通知渠道".
//                                     TestChannelRowsTellTheirState
//  7. A channel changed elsewhere changes its row alone, making no nodes.
//                                     TestChannelChangeUpdatesOnlyItsRow
//  8. The switch turns a channel on and off; 测试 is off for a bot not
//     bound, says it sent, or why it failed.
//                                     TestChannelSwitchAndTest
//  9. 绑定 shows "/bind <code>" to copy and the time left, then that it
//     expired.                        TestBindByCode
// 10. 扫码绑定 shows the QR code and the time left, then asks the number
//     the phone shows, whose 提交 binds the bot; expired, it says so.
//                                     TestBindByQRCode
// 11. A bot writing within a window tells its time left and what it sent,
//     or that it is closed, or not opened yet.
//                                     TestReplyWindow
// 12. 删除 asks first while the settings say so, and deletes at once
//     otherwise.                      TestDeleteChannel
// 13. 添加渠道 lists the plugins: one downloaded opens its form, another
//     downloads first; 更换插件 goes back; Escape closes the dialog alone.
//                                     TestAddChannelPicksPlugin
// 14. The form is the plugin's fields: a secret set says so, a field shows
//     by another's value, the advanced ones fold unless saved, a required
//     one left empty is named; 保存 creates the channel.
//                                     TestChannelFormFollowsFields
// 15. The events checked choose what it sends and whether it waits before
//     a prompt; a bot that answers back has its switch, one with a window
//     its fallback; editing keeps the channel on and its secrets.
//                                     TestChannelFormEventsAndEdit
// 16. A plugin added by path lists with its name, version and path, and is
//     removed once confirmed.         TestCustomPlugins
// 17. The hub tells its host, version and address, that it is the latest
//     or why its check failed; 检查更新 checks.
//                                     TestHubLatestAndCheck
// 18. A newer release shows its notes, folded by their summary, and its
//     page; 升级 Hub asks, then the download goes, then the restart, then
//     the version it runs.            TestHubUpgradeFlow
// 19. A hub that cannot upgrade itself says why with the command to run,
//     which copies; one too old says so; a failed upgrade shows its error
//     and retries.                    TestHubCannotUpgradeItself
// 20. A desktop newer than the hub says so; its own hub shows no section.
//                                     TestHubOlderThanDesktop
// 21. Each machine shows the node and build it runs, offline, or the build
//     it waits for.                   TestMachineVersions
// 22. Narrow, a row's controls go under its title and a dialog is a sheet
//     as wide as the window.          TestNarrowPages
// 23. The desktop's switch away from its endpoint offers its hubs, the
//     first chosen, or a new address, which must be one.
//                                     TestSwitchToHubDialog

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/hubupdate"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// clocked opens a page as window does, and the window's context, whose
// clock the times of a test count from.
func clocked(t *testing.T, w, h float32, route string, more func(*Hooks)) (*env, *ui.Context) {
	var c *ui.Context
	e := windowWith(t, w, h, route, func(hk *Hooks) {
		c = ui.Current()
		if more != nil {
			more(hk)
		}
	})
	return e, c
}

// channel is the model's channel of the name.
func (e *env) channel(name string) *hubv1.NotifyChannel {
	list := e.m.NotifyChannels.Peek()
	if i := slices.IndexFunc(list, func(c *hubv1.NotifyChannel) bool { return c.GetName() == name }); i >= 0 {
		return list[i]
	}
	return nil
}

// change changes a channel as the hub's event would.
func (e *env) change(name string, edit func(*hubv1.NotifyChannel)) {
	list := slices.Clone(e.m.NotifyChannels.Peek())
	i := slices.IndexFunc(list, func(c *hubv1.NotifyChannel) bool { return c.GetName() == name })
	c := proto.Clone(list[i]).(*hubv1.NotifyChannel)
	edit(c)
	list[i] = c
	e.m.NotifyChannels.Set(list)
	e.settle()
}

func (e *env) update(edit func(u *hubv1.HubUpdate)) {
	u := proto.Clone(e.m.HubUpdate.Peek()).(*hubv1.HubUpdate)
	edit(u)
	e.m.PutHubUpdate(u, false)
	e.settle()
}

// part checks that a text shows within another, as a run of rich text.
func (e *env) part(texts ...string) {
	e.t.Helper()
	for _, s := range texts {
		if !e.tt.HasText(s) {
			e.t.Errorf("no %q in %q", s, e.tt.Texts())
		}
	}
}

func (e *env) off(name string) bool {
	e.t.Helper()
	a, ok := e.tt.AccessNamed(name)
	if !ok {
		e.t.Fatalf("no %q", name)
	}
	return a.Disabled
}

func TestEntriesListTheRoster(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=devices")
	e.has("入口", "Mac mini", "https://mac-mini.example.net", "VPS", "https://vps.example.com:8443")
	e.lacks("当前连接", "当前入口")
	e.m.Entries.Set(append(slices.Clone(e.m.Entries.Peek()), &hubv1.Entry{Name: "entries/here", Title: "这里", Origin: "https://hub.example.ts.net"}))
	e.settle()
	if e.count("当前连接") != 1 {
		t.Errorf("当前连接 %d times", e.count("当前连接"))
	}
	e.m.Entries.Set(nil)
	e.settle()
	e.has("当前入口", "当前连接", "https://hub.example.ts.net · 未配置对外地址")
}

func TestAddEntryDialog(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=devices")
	e.click("添加入口")
	// Neither entry is this window's, nor is it this device's own hub.
	if f, _ := e.tt.AccessByRole(ui.RoleTextField, "已有入口地址"); f.Value != "https://hub.example.ts.net" {
		t.Errorf("the existing address %q", f.Value)
	}
	e.has("trizano-carbon entry join https://hub.example.ts.net --origin <新入口地址>")
	e.part("trizano-carbon --origin <新入口地址> --no-local-node")
	e.typeIn("新入口的对外地址（可选）", " https://hub2.example.com// ")
	e.typeIn("已有入口地址", "")
	e.has("trizano-carbon entry join <已有入口地址> --origin https://hub2.example.com")
	e.part("trizano-carbon --origin https://hub2.example.com --no-local-node")
	e.click("复制加入命令")
	if got := e.tt.Clipboard(); got != "trizano-carbon entry join <已有入口地址> --origin https://hub2.example.com" {
		t.Errorf("copied %q", got)
	}
	if d, ok := e.tt.NextTimer(); !ok || d > copiedTime {
		t.Errorf("the check lasts %v", d)
	}
	e.key(0, ui.KeyEscape)
	e.lacks("在另一台机器（比如 VPS）上再部署一个入口，作为备用。")
	if !e.shown() {
		t.Fatal("Escape closed the settings with the dialog")
	}
	e.click("添加入口")
	e.click("关闭")
	e.lacks("在另一台机器（比如 VPS）上再部署一个入口，作为备用。")

	// The entry this window uses is the one to join.
	e.m.Entries.Set([]*hubv1.Entry{{Name: "entries/a", Title: "A", Origin: "https://a.example.com"}, {Name: "entries/b", Title: "B", Origin: "https://hub.example.ts.net"}})
	e.settle()
	e.click("添加入口")
	if f, _ := e.tt.AccessByRole(ui.RoleTextField, "已有入口地址"); f.Value != "https://hub.example.ts.net" {
		t.Errorf("the existing address %q", f.Value)
	}
}

func TestDevicesListed(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=devices")
	e.has("已授权设备", "Trizano Native", "当前设备", "Safari · MacBook", "passkey", "Pixel 9", "桌面端 · Windows")
	if n := e.count("设备密钥"); n != 3 {
		t.Errorf("设备密钥 %d times", n)
	}
	if n := e.count("当前设备"); n != 1 {
		t.Errorf("当前设备 %d times", n)
	}
	if e.tt.HasText("上午") || e.tt.HasText("下午") {
		t.Error("a time of 12 hours under 24")
	}
	e.set.TimeFormat.Set("12h")
	e.settle()
	if !e.tt.HasText("最近使用") || !e.tt.HasText("上午") && !e.tt.HasText("下午") {
		t.Errorf("no time of 12 hours in %q", e.tt.Texts())
	}
	// Another device removed elsewhere goes as the roster changes.
	e.act.Hub().Devices.RevokeDevice(t.Context(), &hubv1.RevokeDeviceRequest{Name: "devices/d3"})
	e.has("Pixel 9")
	e.m.RosterRev.Set(e.m.RosterRev.Peek() + 1)
	e.settle()
	e.lacks("Pixel 9")
}

func TestRevokeAnotherDevice(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=devices")
	e.click("移除 Pixel 9")
	e.has("移除「Pixel 9」？", "它会立即退出登录，之后要重新配对。")
	e.click("取消")
	e.has("Pixel 9")
	e.click("移除 Pixel 9")
	e.click("移除")
	e.lacks("Pixel 9")
	if !e.m.SignedIn.Peek() {
		t.Error("removing another device signed this one out")
	}
}

func TestSignOutLeavesTheWindow(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=devices")
	e.click("退出登录")
	if e.m.SignedIn.Peek() {
		t.Error("still signed in after 退出登录")
	}
	e = window(t, 1200, 800, "/?settings=devices")
	e.click("移除 Trizano Native")
	e.has("移除这台设备「Trizano Native」？", "会立即退出登录，之后要重新配对。")
	e.click("移除")
	if e.m.SignedIn.Peek() {
		t.Error("still signed in after removing this device")
	}
}

func TestChannelRowsTellTheirState(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	e.has("渠道只在当前入口生效；同一个机器人不要在多个入口同时启用。",
		"Telegram", "@trizano_bot · 未绑定 · 等你确认、失败", "微信", "已绑定 我 · 等你确认、已完成、失败",
		"构建通知", "Webhook", "已完成、失败", "未启用")
	if n := e.count("正常"); n != 2 {
		t.Errorf("正常 %d times", n)
	}
	e.change("notifyChannels/c1", func(c *hubv1.NotifyChannel) {
		c.AllowInbound = false
		c.Status = &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR, Error: "Unauthorized"}
	})
	e.has("@trizano_bot · 未绑定 · 仅通知 · 等你确认、失败", "出错", "Unauthorized")
	e.change("notifyChannels/c1", func(c *hubv1.NotifyChannel) {
		c.Status = &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING}
	})
	e.has("连接中")
	e.lacks("Unauthorized")
	e.m.NotifyChannels.Set(nil)
	e.settle()
	e.has("还没有配置通知渠道")
}

func TestChannelChangeUpdatesOnlyItsRow(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	before := e.tt.Stats().Made
	e.change("notifyChannels/c3", func(c *hubv1.NotifyChannel) { c.Title = "部署通知" })
	e.has("部署通知")
	e.lacks("构建通知")
	if made := e.tt.Stats().Made - before; made != 0 {
		t.Errorf("renaming a channel made %d nodes", made)
	}
}

func TestChannelSwitchAndTest(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	e.press(ui.RoleSwitch, "启用 构建通知")
	if c := e.channel("notifyChannels/c3"); !c.GetEnabled() || c.GetStatus().GetState() != hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY {
		t.Errorf("the channel %v", c)
	}
	if !e.tt.Checked("启用 构建通知") {
		t.Error("the switch shows off")
	}
	if !e.off("测试 Telegram") {
		t.Error("测试 on for a bot not bound")
	}
	e.click("测试 构建通知")
	e.has("测试通知已发送")
	e.change("notifyChannels/c3", func(c *hubv1.NotifyChannel) { c.Title = "失败" })
	e.click("测试 失败")
	e.has("测试通知失败", "Bad Request: chat not found")
}

func TestBindByCode(t *testing.T) {
	e, c := clocked(t, 1200, 800, "/?settings=notify", nil)
	e.click("绑定")
	e.has("/bind " + fixture.BindCode)
	// The code lasts five minutes from the window's now.
	e.change("notifyChannels/c1", func(ch *hubv1.NotifyChannel) {
		ch.Status.BindExpireTime = timestamppb.New(c.Now().Add(5 * time.Minute))
	})
	e.has("把上面的消息发给 @trizano_bot 即可完成绑定（剩余 5 分 00 秒）。")
	e.tt.Advance(61 * time.Second)
	e.has("把上面的消息发给 @trizano_bot 即可完成绑定（剩余 3 分 59 秒）。")
	e.click("复制绑定指令")
	if got := e.tt.Clipboard(); got != "/bind "+fixture.BindCode {
		t.Errorf("copied %q", got)
	}
	e.tt.Advance(5 * time.Minute)
	e.has("绑定码已过期，请重新点击「绑定」。")
	// Bound, the prompt goes.
	e.change("notifyChannels/c1", func(ch *hubv1.NotifyChannel) { ch.Binding = &hubv1.NotifyBinding{UserId: "42"} })
	e.lacks("/bind "+fixture.BindCode, "绑定")
	e.has("@trizano_bot · 已绑定 42 · 等你确认、失败")
}

func TestBindByQRCode(t *testing.T) {
	e, c := clocked(t, 1200, 800, "/?settings=notify", nil)
	// A bound WeChat bot binds again only once it failed.
	e.lacks("重新扫码", "扫码绑定")
	e.change("notifyChannels/c2", func(ch *hubv1.NotifyChannel) {
		ch.Binding = nil
		ch.Status = &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY}
	})
	e.click("扫码绑定")
	e.change("notifyChannels/c2", func(ch *hubv1.NotifyChannel) {
		ch.Status.BindNeedsCode = false
		ch.Status.BindExpireTime = timestamppb.New(c.Now().Add(2 * time.Minute))
	})
	e.has("绑定二维码", "扫描二维码完成绑定（剩余 2 分 00 秒）。", "在手机上打开")
	e.click("在手机上打开")
	if urls := e.tt.OpenedURLs(); !slices.Equal(urls, []string{"https://example.com/weixin-bind"}) {
		t.Errorf("opened %q", urls)
	}
	e.change("notifyChannels/c2", func(ch *hubv1.NotifyChannel) { ch.Status.BindNeedsCode = true })
	e.has("请填写手机上显示的验证数字并提交（剩余 2 分 00 秒）。")
	if !e.off("提交") {
		t.Error("提交 on with no number")
	}
	e.typeIn("验证数字", " 123456 ")
	e.click("提交")
	if e.channel("notifyChannels/c2").GetBinding() == nil {
		t.Fatal("the number bound nothing")
	}
	e.lacks("绑定二维码")
	e.has("已绑定 我 · 等你确认、已完成、失败")

	e.change("notifyChannels/c2", func(ch *hubv1.NotifyChannel) {
		ch.Status = &hubv1.NotifyChannelStatus{State: hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR,
			BindQrPng: []byte(nil), BindNeedsCode: true, BindExpireTime: timestamppb.New(c.Now().Add(time.Second))}
	})
	e.has("重新扫码")
	e.tt.Advance(2 * time.Second)
	e.has("二维码已过期，请重新点击「重新扫码」。")
	e.lacks("验证数字", "在手机上打开")
}

func TestReplyWindow(t *testing.T) {
	e, c := clocked(t, 1200, 800, "/?settings=notify", nil)
	window := func(w *hubv1.NotifyWindow) {
		e.change("notifyChannels/c2", func(ch *hubv1.NotifyChannel) { ch.Status.Window = w })
	}
	window(&hubv1.NotifyWindow{ExpireTime: timestamppb.New(c.Now().Add(150 * time.Minute)), Sent: 3, Limit: 10})
	e.has("通知窗口还剩 3 小时 · 已发 3/10")
	window(&hubv1.NotifyWindow{ExpireTime: timestamppb.New(c.Now().Add(90 * time.Second)), Sent: 3, Limit: 10})
	e.has("通知窗口还剩 2 分钟 · 已发 3/10")
	e.tt.Advance(2 * time.Minute)
	e.has("窗口已关闭，给机器人发任意消息恢复")
	window(&hubv1.NotifyWindow{ExpireTime: timestamppb.New(c.Now().Add(time.Hour)), Sent: 3, Limit: 10, Missed: 2})
	e.has("窗口已关闭，错过 2 条，给机器人发任意消息恢复")
	window(nil)
	e.has("已绑定，给机器人发一句话以打开通知窗口")
}

func TestDeleteChannel(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	e.click("删除 构建通知")
	e.has("删除通知渠道「构建通知」？", "删除后将停止向该渠道推送通知，且无法恢复。")
	e.click("删除")
	if e.channel("notifyChannels/c3") != nil {
		t.Error("the channel stayed")
	}
	e.set.ConfirmDelete.Set(false)
	e.settle()
	e.click("删除 微信")
	if e.channel("notifyChannels/c2") != nil {
		t.Error("deleting without asking kept the channel")
	}
}

func TestAddChannelPicksPlugin(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	e.click("添加渠道")
	e.has("选择通知插件", "Telegram", "微信", "Webhook", "飞书", "飞书自建应用机器人，可在群里按按钮批准。", "ntfy", "自定义")
	e.click("下载 lark")
	e.has("添加 飞书", "App ID", "App Secret")
	e.click("更换插件")
	e.has("选择通知插件")
	e.click("选择插件 Webhook")
	e.has("添加 Webhook", "保存时会校验配置；密钥字段留空表示不修改。")
	e.key(0, ui.KeyEscape)
	e.lacks("添加 Webhook")
	if !e.shown() {
		t.Fatal("Escape closed the settings with the dialog")
	}
	// A channel whose plugin is gone says so.
	e.change("notifyChannels/c3", func(c *hubv1.NotifyChannel) { c.Plugin = "gone" })
	e.click("编辑 构建通知")
	e.has("编辑通知渠道", "未找到插件「gone」。")
	e.lacks("更换插件")
}

func TestChannelFormFollowsFields(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	e.click("添加渠道")
	e.click("选择插件 Webhook")
	e.has("地址", "方法", "消息体模板", "{{title}} 和 {{body}} 会被替换。", "高级")
	e.lacks("签名密钥")
	e.press(ui.RolePopUpButton, "方法")
	e.click("GET（参数在网址里）")
	e.lacks("消息体模板")
	e.click("保存")
	e.has("请填写必填项")
	e.typeIn("地址", " https://hooks.example.com/x ")
	e.click("高级")
	e.typeIn("签名密钥", " s3cret ")
	e.typeIn("名称", " 部署 ")
	e.click("保存")
	var made *hubv1.NotifyChannel
	for _, c := range e.m.NotifyChannels.Peek() {
		if c.GetTitle() == "部署" {
			made = c
		}
	}
	if made == nil {
		t.Fatalf("no channel made in %v", e.m.NotifyChannels.Peek())
	}
	want := map[string]string{"url": "https://hooks.example.com/x", "method": "GET", "secret": "s3cret"}
	if !made.GetEnabled() || made.GetPlugin() != "webhook" || !mapsEqual(made.GetValues(), want) || made.GetInputDelaySeconds() != 10 || made.GetAllowInbound() {
		t.Errorf("made %v", made)
	}
	e.lacks("添加 Webhook")

	// A secret saved says so, and keeps its field folded open.
	e.click("编辑 Telegram")
	if f, _ := e.tt.AccessNamed("Bot Token"); f.Placeholder != "已设置，留空不改" {
		t.Errorf("the secret's placeholder %q", f.Placeholder)
	}
	e.lacks("代理")
	e.change("notifyChannels/c1", func(c *hubv1.NotifyChannel) { c.Values = map[string]string{"proxy": "socks5://h:1"} })
	e.key(0, ui.KeyEscape)
	e.click("编辑 Telegram")
	e.has("代理", "连不上 Telegram 时经它转发。")
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestChannelFormEventsAndEdit(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	e.click("编辑 Telegram")
	e.has("编辑通知渠道", "推送事件", "等你确认延迟（秒）", "接受按钮和回复")
	e.lacks("兜底渠道", "更换插件")
	if e.tt.Checked("已完成") || !e.tt.Checked("等你确认") {
		t.Error("the events checked are not the channel's")
	}
	e.press(ui.RoleCheckBox, "已完成")
	e.click("增大")
	e.press(ui.RoleSwitch, "接受按钮和回复")
	e.press(ui.RoleCheckBox, "等你确认")
	e.lacks("等你确认延迟（秒）")
	e.press(ui.RoleCheckBox, "等你确认")
	e.click("保存")
	c := e.channel("notifyChannels/c1")
	if !slices.Equal(c.GetEvents(), []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_COMPLETED, hubv1.NoticeKind_NOTICE_KIND_FAILED}) ||
		c.GetInputDelaySeconds() != 11 || c.GetAllowInbound() || !c.GetEnabled() || !mapsEqual(c.GetValues(), map[string]string{"proxy": ""}) || !slices.Equal(c.GetSecretsSet(), []string{"token"}) {
		t.Errorf("saved %v", c)
	}
	// WeChat writes within a window, and falls back to the others but its
	// kind; a bot of it answers back.
	e.click("编辑 微信")
	e.has("兜底渠道", "回复窗口关闭期间的通知将转发到此渠道。", "保存后点击「扫码绑定」完成绑定。")
	e.press(ui.RolePopUpButton, "兜底渠道")
	e.has("不转发", "Telegram · Telegram", "构建通知 · Webhook")
	e.click("构建通知 · Webhook")
	e.click("保存")
	if got := e.channel("notifyChannels/c2").GetFallbackChannel(); got != "notifyChannels/c3" {
		t.Errorf("fallback %q", got)
	}
}

func TestCustomPlugins(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=notify")
	e.has("自定义插件", "填写入口所在机器上的可执行文件路径，添加第三方通知渠道插件。", "ntfy", "1.2.0", "/usr/local/bin/trizano-notify-ntfy")
	if !e.off("添加") {
		t.Error("添加 on with no path")
	}
	e.typeIn("自定义插件路径", " /opt/bin/notify-bark ")
	e.key(0, ui.KeyEnter)
	e.has("已添加插件", "notify-bark", "/opt/bin/notify-bark", "dev")
	if f, _ := e.tt.AccessNamed("自定义插件路径"); f.Value != "" {
		t.Errorf("the path stayed %q", f.Value)
	}
	e.click("移除 ntfy")
	e.has("移除自定义插件「ntfy」？", "移除后将不再在列表中显示该插件；正在使用它的渠道需先删除。")
	e.click("移除")
	e.lacks("/usr/local/bin/trizano-notify-ntfy")
}

func TestHubLatestAndCheck(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=about")
	fixture.Versions(e.m)
	e.settle()
	e.has("Hub", "Mac mini · darwin/arm64", "当前版本 0.13.0 · https://hub.example.ts.net", "Hub 更新", "已是最新", "每 6 小时检查一次 · 尚未检查")
	e.click("检查更新")
	e.has("每 6 小时检查一次 · 上次检查：刚刚")
	e.update(func(u *hubv1.HubUpdate) { u.CheckError = "GitHub 不可达" })
	e.has("检查失败", "GitHub 不可达")
	e.lacks("已是最新")
	// Loading, the section hides.
	e.m.HubUpdate.Set(nil)
	e.settle()
	e.lacks("Hub 更新")
}

func TestHubUpgradeFlow(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=about")
	e.update(func(u *hubv1.HubUpdate) {
		u.AvailableVersion, u.Notes, u.ReleaseUrl = "0.14.0", "## 新功能\n\n- 原生界面", "https://github.com/1molchuan/Trizano/releases/tag/v0.14.0"
	})
	e.has("有新版本 0.14.0", "0.13.0 → 0.14.0 · 在 GitHub 查看", "更新说明", "新功能")
	e.lacks("比桌面端旧")
	e.click("在 GitHub 查看")
	if urls := e.tt.OpenedURLs(); !slices.Equal(urls, []string{"https://github.com/1molchuan/Trizano/releases/tag/v0.14.0"}) {
		t.Errorf("opened %q", urls)
	}
	e.click("更新说明")
	e.lacks("新功能")
	e.click("升级 Hub")
	e.has("把 Hub 升级到 0.14.0？")
	e.click("取消")
	e.has("有新版本 0.14.0")
	e.click("升级 Hub")
	e.click("升级")
	if e.m.UpgradingTo.Peek() != "0.14.0" {
		t.Errorf("upgrading to %q", e.m.UpgradingTo.Peek())
	}
	e.has("正在升级到 0.14.0", "下载中", "正在准备下载… 下载完会校验 SHA256SUMS，然后 Hub 自动重启，各设备断开几秒后自动重连。正在运行的智能体任务不受影响。")
	e.update(func(u *hubv1.HubUpdate) { u.DownloadedBytes, u.TotalBytes = 5<<20, 20<<20 })
	e.has("5 MB / 20 MB · 下载完会校验 SHA256SUMS，然后 Hub 自动重启，各设备断开几秒后自动重连。正在运行的智能体任务不受影响。")
	e.m.Stream.Set(state.Reconnecting)
	e.settle()
	e.has("Hub 正在重启", "重新连接中…", "新版已装好，连上后这里会显示「Hub 已升级到 0.14.0」。各机器的节点会在当前任务结束后自动升级。")
	e.m.Stream.Set(state.Live)
	e.m.PutHubUpdate(&hubv1.HubUpdate{CurrentVersion: "0.14.0"}, true)
	e.settle()
	e.has("当前版本 0.14.0 · https://hub.example.ts.net", "已是最新")
}

func TestHubCannotUpgradeItself(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=about")
	e.update(func(u *hubv1.HubUpdate) {
		u.AvailableVersion, u.UnsupportedReason = "0.14.0", "安装目录不归 setup.sh 管理。"
	})
	e.has("有新版本 0.14.0", "需要手动升级", "安装目录不归 setup.sh 管理。请在 Hub 所在的机器上运行：", hubupdate.ManualCommand)
	e.click("复制")
	if e.tt.Clipboard() != hubupdate.ManualCommand {
		t.Errorf("copied %q", e.tt.Clipboard())
	}
	e.has("已复制")
	e.tt.Advance(copyTime)
	e.has("复制")

	e.update(func(u *hubv1.HubUpdate) { u.UnsupportedReason, u.UpgradeError = "", "SHA256SUMS 不匹配" })
	e.has("升级失败", "SHA256SUMS 不匹配", "Hub 还在运行 0.13.0，没有被改动。")
	e.click("重试")
	if e.m.UpgradingTo.Peek() != "0.14.0" {
		t.Errorf("retried to %q", e.m.UpgradingTo.Peek())
	}

	e.m.HubUpdate.Set(nil)
	e.m.HubTooOld.Set(true)
	e.m.UpgradingTo.Set("")
	e.settle()
	e.has("Hub 版本过旧", "这台 Hub 还不支持在线升级，项目知识等新功能也用不了。请在 Hub 所在的机器上运行一次（之后就能在这里一键升级）：", hubupdate.ManualCommand)
}

func TestHubOlderThanDesktop(t *testing.T) {
	mode := ui.NewSignal(hubupdate.Remote)
	e := windowWith(t, 1200, 800, "/?settings=about", func(h *Hooks) {
		h.DesktopVersion = func() (string, hubupdate.Mode) { return "0.14.0", mode.Get() }
	})
	e.has("比桌面端旧", "桌面端是 0.14.0，Hub 还是 0.13.0，部分新功能要升级 Hub 后才能用。Hub 还没查到新版本时，点「检查更新」。")
	e.update(func(u *hubv1.HubUpdate) { u.AvailableVersion = "0.14.0" })
	e.has("有新版本 0.14.0", "比桌面端旧", "升级 Hub")
	mode.Set(hubupdate.Standalone)
	e.settle()
	e.lacks("Hub 更新", "当前版本 0.13.0 · https://hub.example.ts.net")
}

func TestAboutHasNoVersionOfEachMachine(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=about")
	fixture.Versions(e.m)
	e.settle()
	e.has("Web 界面的部分代码来自 t3code（MIT 许可）。")
	e.lacks("版本", "节点 0.13.0 · 构建 a1b2c3d4", "节点 0.12.0 · 构建 9f8e7d6c", "家里电脑", "离线")
	// A machine waiting for an update is one line, which goes to the machines.
	e.has("1 台机器待更新")
	e.click("前往机器与智能体")
	e.at("/?row=machines&settings=machines")
	e = window(t, 1200, 800, "/?settings=about")
	e.has("1 台机器待更新")
	editInfo(e.m, "vps", func(i *hubv1.Node) { i.PendingBuild = "" })
	e.settle()
	e.lacks("待更新")
	editInfo(e.m, "mac-mini", func(i *hubv1.Node) { i.PendingBuild = "a1b2c3d4" })
	editInfo(e.m, "vps", func(i *hubv1.Node) { i.PendingBuild = "a1b2c3d4" })
	e.settle()
	e.has("2 台机器待更新")
}

func TestNarrowPages(t *testing.T) {
	e := window(t, 390, 844, "/?settings=notify")
	title := e.y("构建通知")
	edit, _ := e.tt.AccessNamed("编辑 构建通知")
	if edit.Bounds.Y <= title {
		t.Errorf("the controls beside the title at 390: %v, %v", edit.Bounds.Y, title)
	}
	e.click("添加渠道")
	if r, ok := e.tt.Find("通知渠道"); !ok || r.W != 390 {
		t.Errorf("the dialog is %v", r)
	}
}

func TestSwitchToHubDialog(t *testing.T) {
	var got []HubTarget
	hubs := ui.NewSignalFunc([]Hub{{"a", "Mac mini", "https://mac.example.net"}, {"b", "VPS", "https://vps.example.net"}}, slices.Equal)
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		SwitchToHub(open, hubs.Get, func() bool { return false }, func(h HubTarget) { got = append(got, h) })
		overlay.Root()
	}, 1200, 800)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.Checked("Mac mini") || tt.Checked("VPS") {
		t.Error("the first hub is not the one chosen")
	}
	tt.Click("切换并停止本机端点")
	tt.Click("VPS")
	tt.Click("切换并停止本机端点")
	tt.Click("新网址")
	tt.Frame()
	if a, _ := tt.AccessNamed("切换并停止本机端点"); !a.Disabled {
		t.Error("switching on without an address")
	}
	tt.Click("Hub 网址")
	tt.Command("selectAll")
	tt.Type("https://code.example.com")
	tt.Frame()
	tt.Click("切换并停止本机端点")
	want := []HubTarget{{ID: "a"}, {ID: "b"}, {Title: "code.example.com", URL: "https://code.example.com"}}
	if !slices.Equal(got, want) {
		t.Errorf("switched to %v, want %v", got, want)
	}
	// The hub chosen gone, the first is.
	tt.Click("VPS")
	hubs.Set([]Hub{{"a", "Mac mini", "https://mac.example.net"}})
	tt.Frame()
	if !tt.Checked("Mac mini") {
		t.Error("the first hub is not chosen once the one picked went")
	}
	tt.Click("取消")
	if open.Peek() {
		t.Error("取消 left the dialog open")
	}
}

// TestHubChoice is SwitchToHubDialog.test.ts's.
func TestHubChoice(t *testing.T) {
	hub := func(id string) Hub { return Hub{id, id, "https://" + id + ".example.com"} }
	for _, c := range []struct {
		name   string
		picked string
		hubs   []Hub
		want   string
	}{
		{"defaults to the first saved hub", "", nil, NewHub},
		{"defaults to the first saved hub", "", []Hub{hub("a"), hub("b")}, "a"},
		{"follows the hubs as they change", "", []Hub{hub("b")}, "b"},
		{"keeps what the person picked while it exists", "b", []Hub{hub("a"), hub("b")}, "b"},
		{"keeps what the person picked while it exists", NewHub, []Hub{hub("a")}, NewHub},
		{"falls back to the first hub once the picked one is removed", "gone", []Hub{hub("a")}, "a"},
		{"falls back to the first hub once the picked one is removed", "gone", nil, NewHub},
	} {
		if got := HubChoice(c.picked, c.hubs); got != c.want {
			t.Errorf("%s: HubChoice(%q, %v) = %q, want %q", c.name, c.picked, c.hubs, got, c.want)
		}
	}
}

// TestIsHubURL is desktop.test.ts's isHubUrl.
func TestIsHubURL(t *testing.T) {
	for _, ok := range []string{"https://code.example.com", "  http://127.0.0.1:47900/ ", "127.0.0.1:47900", "mac-mini.tail1234.ts.net"} {
		if !IsHubURL(ok) {
			t.Errorf("IsHubURL(%q) refuses an http(s) address with a host", ok)
		}
	}
	for _, bad := range []string{"https://", "http://", "   ", "ftp://example.com", "file:///etc/passwd"} {
		if IsHubURL(bad) {
			t.Errorf("IsHubURL(%q) takes a bare scheme, an empty field or another scheme", bad)
		}
	}
}
