//go:build !js

package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/1molchuan/trizano/native/client"
)

// serveWeb serves the browser build and the hub it calls, signed in as the
// device the window paired, to try the client in browsers and on phones.
func serveWeb(args []string) {
	flags := flag.NewFlagSet("serve-web", flag.ExitOnError)
	// 47820 sits beside the hub's 47900 and the desktop app's 47801, apart from both.
	listen := flags.String("listen", "127.0.0.1:47820", "监听的地址。监听非本机地址等于把已登录的会话开放给能访问该地址的人")
	dir := flags.String("dir", "web/dist", "浏览器版的目录（web/build.sh 的输出）")
	var hosts []string
	flags.Func("host", "除 IP 地址和 localhost 外，还允许用这个主机名访问（经 Tailscale Serve 等暴露时填它的域名，可重复）", func(h string) error {
		hosts = append(hosts, h)
		return nil
	})
	flags.Parse(args)
	hub := client.Saved()
	if hub == nil {
		log.Fatal("还没有配对：先运行 trizano-native 打开窗口，与 hub 配对")
	}
	handler, err := client.WebHandler(hub, *dir, hosts)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("浏览器版在 http://%s，连接 %s", *listen, hub.BaseURL)
	log.Fatal(http.ListenAndServe(*listen, handler))
}
