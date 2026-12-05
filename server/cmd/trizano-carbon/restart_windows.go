//go:build windows

package main

import "errors"

func restartHub(string) error {
	return errors.New("Windows 不支持原地重启")
}
