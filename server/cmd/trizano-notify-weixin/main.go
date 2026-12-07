// Command trizano-notify-weixin is the official WeChat ClawBot (iLink)
// notification channel plugin for Trizano.
package main

import (
	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/notify/plugin"
	"github.com/1molchuan/trizano/server/notify/weixin"
)

const description = `需先在手机微信里开通 ClawBot。机器人只能在你最近一次给它发消息后的 24 小时内发通知，每个窗口约 10 条；窗口关闭期间的通知会转到兜底渠道，下次你给它发消息时补发一条汇总。`

func main() {
	plugin.Serve(plugin.Info{
		Name:        "weixin",
		Title:       "微信",
		Version:     version.Version,
		Description: description,
		Fields: []plugin.Field{
			{
				Key:         "api_base",
				Label:       "iLink 地址",
				Type:        plugin.FieldString,
				Placeholder: "https://ilinkai.weixin.qq.com",
				Help:        "扫码登录入口地址，留空使用官方地址。",
				Advanced:    true,
			},
		},
		Caps: plugin.Caps{
			Receive: true,
			BindQR:  true,
			Window:  true,
		},
	}, weixin.Open)
}
