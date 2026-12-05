//go:build !linux && !darwin

package selfupdate

import "errors"

func swapDirs(string, string) error {
	return errors.New("这个平台没有 Hub 安装包")
}
