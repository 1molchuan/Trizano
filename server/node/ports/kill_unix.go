//go:build !windows

package ports

import (
	"errors"
	"syscall"

	"connectrpc.com/connect/v2"
)

// Kill sends SIGTERM to pid.
func Kill(pid uint32) error {
	if pid == 0 {
		return connect.NewError(connect.CodeInvalidArgument, "进程号不能为空")
	}
	if err := syscall.Kill(int(pid), syscall.SIGTERM); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return connect.Errorf(connect.CodeNotFound, "进程 %d 不存在", pid)
		}
		if errors.Is(err, syscall.EPERM) {
			return connect.Errorf(connect.CodePermissionDenied, "没有权限停止进程 %d", pid)
		}
		return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	return nil
}
