package node

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"syscall"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// wsaeconnrefused is Winsock's "connection refused"; on Windows
// syscall.ECONNREFUSED is an invented value that real dial errors never carry.
const wsaeconnrefused = syscall.Errno(10061)

// previewService implements molchuan.node.v1.PreviewService: a byte tunnel to
// a loopback port on this node.
type previewService struct{}

func (previewService) Dial(ctx context.Context, stream nodev1connect.PreviewServiceDialServerStream) error {
	first, err := stream.Receive()
	if err != nil {
		return err
	}
	port := first.GetOpen().GetPort()
	if port == 0 || port > 65535 {
		return connect.NewError(connect.CodeInvalidArgument, "首条消息必须指定 1–65535 的端口")
	}
	var dialer net.Dialer
	c, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaeconnrefused) {
		return connect.Errorf(connect.CodeFailedPrecondition, "端口 %d 没有在监听", port)
	}
	if err != nil {
		return connect.Errorf(connect.CodeUnavailable, "连接端口 %d 失败：%v", port, err)
	}
	conn := c.(*net.TCPConn)
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	if err := stream.SendHeaders(); err != nil {
		return err
	}

	// Client to port, until close_write or the end of the request stream,
	// then half-close toward the port.
	toPort := make(chan error, 1)
	go func() {
		for {
			req, err := stream.Receive()
			if errors.Is(err, io.EOF) || req.GetCloseWrite() != nil {
				toPort <- conn.CloseWrite()
				return
			}
			if err != nil {
				conn.Close()
				toPort <- err
				return
			}
			if _, err := conn.Write(req.GetData()); err != nil {
				toPort <- connect.Errorf(connect.CodeUnavailable, "写入端口 %d 失败：%v", port, err)
				return
			}
		}
	}()

	// Port to client, then close_write once the port has finished writing.
	buf := make([]byte, 32<<10)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			if err := stream.Send(&nodev1.DialResponse{Kind: &nodev1.DialResponse_Data{Data: buf[:n]}}); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return connect.Errorf(connect.CodeUnavailable, "读取端口 %d 失败：%v", port, err)
		}
	}
	if err := stream.Send(&nodev1.DialResponse{Kind: &nodev1.DialResponse_CloseWrite{CloseWrite: &nodev1.DialClose{}}}); err != nil {
		return err
	}
	return <-toPort
}
