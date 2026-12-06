//go:build windows

package main

import (
	"fmt"
	"os/exec"
)

func openWith(path string) error {
	if err := exec.Command("rundll32.exe", "shell32.dll,OpenAs_RunDLL", path).Start(); err != nil {
		return fmt.Errorf("无法打开“打开方式”对话框：%w", err)
	}
	return nil
}
