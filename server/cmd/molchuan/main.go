// Command molchuan is the 1molchuan-code hub: it serves the web UI and API
// and drives the nodes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/1molchuan/1molchuan-code/server/hub"
	"github.com/1molchuan/1molchuan-code/server/hub/nodes"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:47900", "address of the web UI and API")
	nodeBin := flag.String("node-bin", "", "molchuan-node executable for the local node (default: next to this executable)")
	nodeRoot := flag.String("node-root", "", "state directory of the local node (default ~/.1molchuan/node)")
	flag.Parse()

	if err := run(*listen, *nodeBin, *nodeRoot); err != nil {
		fmt.Fprintln(os.Stderr, "molchuan:", err)
		os.Exit(1)
	}
}

func run(listen, nodeBin, nodeRoot string) error {
	if nodeBin == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		nodeBin = filepath.Join(filepath.Dir(exe), "molchuan-node")
	}
	attach := []string{"attach"}
	if nodeRoot != "" {
		attach = append(attach, "--root", nodeRoot)
	}
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	h := hub.New()
	h.AddNode(ctx, "local", hostname, nodes.CommandDialer{Name: nodeBin, Args: attach, Description: "local"})

	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Handler: h.Handler(), Protocols: protocols, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	slog.Info("hub listening", "addr", "http://"+ln.Addr().String())
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
