//go:build !js

package markdown

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/1molchuan/trizano/native/app/toast"
)

// save downloads the image into the person's Downloads folder, as a
// browser does without asking, under a name of its own.
func (v *view) save(t *target) {
	c := v.c
	name := t.title
	go func() {
		data, err := v.fetch(context.Background(), t.download)
		var to string
		if err == nil {
			to, err = saveAs(name, data)
		}
		c.Post(func() {
			if err != nil {
				toast.Show(c, toast.Toast{Title: "无法下载图片", Description: err.Error(), Tone: toast.Error})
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
