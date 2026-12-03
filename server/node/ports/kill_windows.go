//go:build windows

package ports

import (
	"os"

	"connectrpc.com/connect/v2"
)

// Kill terminates pid on Windows.
func Kill(pid uint32) error {
	if pid == 0 {
		return connect.NewError(connect.CodeInvalidArgument, "进程号不能为空")
	}
	p, err := os.FindProcess(int(pid))
	if err != nil {
		return connect.Errorf(connect.CodeNotFound, "进程 %d 不存在", pid)
	}
	if err := p.Kill(); err != nil {
		return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	return nil
}
