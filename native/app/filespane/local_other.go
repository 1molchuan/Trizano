//go:build !js

package filespane

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/app/toast"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// desktop says this is the desktop program, whose files can be opened by the
// machine's own programs (isDesktop), and windows that it has a dialog to
// choose the program.
const desktop = true

var windows = runtime.GOOS == "windows"

func mimeOf(name string) string {
	t, _, _ := mime_type(filepath.Ext(name))
	return t
}

func mime_type(ext string) (string, string, bool) {
	t := mime.TypeByExtension(ext)
	for i := range t {
		if t[i] == ';' {
			return t[:i], t[i+1:], true
		}
	}
	return t, "", false
}

// pickFiles has the system's dialog pick files for dir. The dialog blocks, so
// it shows from a goroutine of its own.
func pickFiles(pn *pane, dir string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "上传文件到工作区", Multiple: true})
		pn.c.Post(func() {
			if err != nil {
				toast.Show(pn.c, toast.Toast{Title: "无法选择文件", Description: err.Error(), Tone: toast.Error})
				return
			}
			pn.uploadPaths(dir, paths)
		})
	}()
}

// openLocal opens or reveals a workspace file on this machine: directly
// where its node is this machine, else a copy of it, which the node does not
// hear of again (openLocally).
func openLocal(f *Files, node *hubv1.Node, nodeID string, ws *nodev1.Workspace, path, action string) {
	titles := map[string]string{"open": "无法用本机默认程序打开", "reveal": "无法在本机文件夹中显示", "openWith": "无法打开“打开方式”对话框"}
	fail := func(err error) {
		f.c.Post(func() {
			toast.Show(f.c, toast.Toast{Title: titles[action], Description: err.Error(), Tone: toast.Error})
		})
	}
	hub := f.act.Hub()
	host := ""
	if u, err := url.Parse(hub.URL); err == nil {
		host = u.Hostname()
	}
	go func() {
		target := absolutePath(ws, path)
		if node.GetKind() == hubv1.NodeKind_NODE_KIND_LOCAL && node.GetWslDistro() == "" && (host == "localhost" || host == "127.0.0.1" || host == "::1") {
			if err := shell(action, target); err != nil {
				fail(err)
			}
			return
		}
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, hub.URL+rawURL(nodeID, ws.GetName(), path, true), nil)
		if err != nil {
			fail(err)
			return
		}
		res, err := hub.HTTP.Do(req)
		if err != nil {
			fail(err)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(res.Body)
			fail(fmt.Errorf("下载文件失败（%d）%s", res.StatusCode, body))
			return
		}
		dir, err := os.MkdirTemp("", "trizano-open-")
		if err != nil {
			fail(err)
			return
		}
		copyTo := filepath.Join(dir, baseName(path))
		out, err := os.Create(copyTo)
		if err == nil {
			_, err = io.Copy(out, res.Body)
			out.Close()
		}
		if err == nil {
			err = shell(action, copyTo)
		}
		if err != nil {
			fail(err)
			return
		}
		f.c.Post(func() { toast.Show(f.c, toast.Toast{Title: "已在本机打开副本，修改不会同步回节点"}) })
	}()
}

// shell does what the menu asked of a file of this machine.
func shell(action, path string) error {
	switch action {
	case "reveal":
		mygo.Shell.ShowItemInFolder(path)
		return nil
	case "openWith":
		return exec.Command("rundll32.exe", "shell32.dll,OpenAs_RunDLL", path).Start()
	}
	return mygo.Shell.OpenPath(path)
}
