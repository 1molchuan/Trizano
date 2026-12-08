//go:build !js

package composer

import "github.com/egoist/mygo"

// pick has the system's dialog pick files to attach. The dialog blocks, so
// it shows from a goroutine of its own.
func (k *composer) pick() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "添加图片或文件", Multiple: true})
		k.scope.Post(func() {
			if err != nil {
				k.fail("无法选择文件", err)
				return
			}
			k.addPaths(paths)
		})
	}()
}
