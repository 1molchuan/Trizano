// Command trizano-native tries the desktop app as a native window, to set
// beside the Tauri one (docs/ide.md §14.2): the hub's web page for the chat
// on the left, a native editor and file tree drawn by MyGo on the right,
// working on a workspace of the node on this machine.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	hub := flag.String("hub", "http://localhost:47900", "hub 的网页地址，对话在这里")
	socket := flag.String("node-socket", filepath.Join(home, ".1molchuan", "node", "run", "node.sock"), "本机节点的属主 socket")
	want := flag.String("workspace", "", "工作区的名称（workspaces/…）或目录；不填就用节点列出的第一个")
	flag.Parse()

	n := dialNode(*socket)
	ws, err := pickWorkspace(n, *want)
	if err != nil {
		log.Fatal(err)
	}
	a := newApp(n, ws)
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}, {Role: mygo.RoleWindowMenu}}))
		win := mygo.NewWindow(mygo.WindowOptions{Title: "Trizano · " + ws.Title, Width: 1440, Height: 900, MinWidth: 900, MinHeight: 500,
			StateKey: "main", Content: ui.View(a.view)})
		a.post = win.Update
		web, err := win.NewWebView(mygo.WebViewOptions{URL: *hub})
		if err != nil {
			log.Fatal(err)
		}
		a.web = web
		win.Invalidate()
		go a.watch(context.Background())
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// pickWorkspace finds the workspace by its name or directory, or takes the
// first the node lists.
func pickWorkspace(n node, want string) (*nodev1.Workspace, error) {
	res, err := n.workspaces.ListWorkspaces(context.Background(), &nodev1.ListWorkspacesRequest{})
	if err != nil {
		return nil, fmt.Errorf("连不上本机节点：%w", err)
	}
	for _, ws := range res.Workspaces {
		if want == "" || ws.Name == want || ws.Path == filepath.ToSlash(want) {
			return ws, nil
		}
	}
	return nil, fmt.Errorf("节点上没有工作区 %q", want)
}
