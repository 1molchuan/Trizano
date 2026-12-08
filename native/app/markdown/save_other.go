//go:build !js

package markdown

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// Download saves what src addresses (as Preview.Src) into the person's
// Downloads folder, as a browser does without asking, under name or one
// near it, and says where.
func Download(c *ui.Context, act state.Actions, name, src string) {
	go func() {
		data, err := fetch(context.Background(), act, src)
		var to string
		if err == nil {
			to, err = saveAs(name, data)
		}
		c.Post(func() {
			if err != nil {
				toast.Show(c, toast.Toast{Title: "无法下载 " + name, Description: err.Error(), Tone: toast.Error})
				return
			}
			toast.Show(c, toast.Toast{Title: "已下载", Description: to, Tone: toast.Success})
		})
	}()
}

// saveAs writes data to ~/Downloads/name, or name (1), (2)… where taken.
func saveAs(name string, data []byte) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Downloads")
	ext := filepath.Ext(name)
	for i := 0; ; i++ {
		to := filepath.Join(dir, name)
		if i > 0 {
			to = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", name[:len(name)-len(ext)], i, ext))
		}
		f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return to, err
	}
}
