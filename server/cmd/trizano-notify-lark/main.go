// Command trizano-notify-lark is the official Feishu / Lark notification
// channel plugin for Trizano.
package main

import (
	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/notify/lark"
	"github.com/1molchuan/trizano/server/notify/plugin"
)

const description = `**飞书开放平台配置步骤**

1. 创建企业自建应用，开启机器人能力；
2. 开通权限：` + "`im:message`" + `、` + "`im:message:send_as_bot`" + `，以及读取单聊消息的权限；
3. 事件订阅选“使用长连接接收事件”，添加 ` + "`im.message.receive_v1`" + `；
4. 回调订阅同样选长连接，添加卡片回传交互；
5. 发布版本。`

func main() {
	plugin.Serve(plugin.Info{
		Name:        "lark",
		Title:       "飞书",
		Version:     version.Version,
		Description: description,
		Fields: []plugin.Field{
			{
				Key:         "app_id",
				Label:       "App ID",
				Type:        plugin.FieldString,
				Placeholder: "cli_xxxxxxxxxxxx",
				Required:    true,
			},
			{
				Key:         "app_secret",
				Label:       "App Secret",
				Type:        plugin.FieldSecret,
				Placeholder: "应用凭证 App Secret",
				Required:    true,
			},
			{
				Key:         "api_base",
				Label:       "开放平台地址",
				Type:        plugin.FieldString,
				Placeholder: "https://open.feishu.cn",
				Help:        "国内飞书留空（默认 https://open.feishu.cn），海外 Lark 填 https://open.larksuite.com。",
				Advanced:    true,
			},
		},
		Caps: plugin.Caps{
			Receive: true,
			Edit:    true,
		},
	}, lark.Open)
}
