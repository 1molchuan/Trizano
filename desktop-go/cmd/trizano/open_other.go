//go:build !windows

package main

import "errors"

func openWith(string) error {
	return errors.New("当前平台不支持“打开方式”对话框")
}
