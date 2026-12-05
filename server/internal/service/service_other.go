//go:build !linux && !darwin && !windows

package service

import (
	"fmt"
	"runtime"
)

func installPlatform(u Unit) error {
	return fmt.Errorf("当前平台 %s 不支持自动安装常驻服务；可改用前台运行：%s", runtime.GOOS, formatCommand(u.Exe, u.Args))
}

func uninstallPlatform(name string) error {
	return fmt.Errorf("当前平台 %s 不支持常驻服务管理", runtime.GOOS)
}

func queryPlatform(name string) (Status, error) {
	return Status{Linger: true}, nil
}

func logsPlatform(name string, lines int, follow bool) error {
	return fmt.Errorf("当前平台 %s 不支持查看常驻服务日志", runtime.GOOS)
}
