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
	home, err := os.UserHomeDir()
	if err != nil {
		fail(err)
	}
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	exeDir := filepath.Dir(exe)

	listen := flag.String("listen", "127.0.0.1:47900", "address of the web UI and API")
	dataDir := flag.String("data", filepath.Join(home, ".1molchuan", "hub"), "the hub's state directory")
	nodeBin := flag.String("node-bin", filepath.Join(exeDir, "molchuan-node"), "node program for this machine")
	nodeRoot := flag.String("node-root", "", "state directory of this machine's node (default ~/.1molchuan/node)")
	dist := flag.String("node-dist", filepath.Join(exeDir, "dist"), "directory of molchuan-node_<os>_<arch> programs for ssh nodes")
	remoteDir := flag.String("remote-dir", ".1molchuan", "where ssh nodes keep the node program and state, relative to the remote home")
	sshConfig := flag.String("ssh-config", "", "ssh config file (default ~/.ssh/config)")
	flag.Parse()

	err = run(*listen, hub.Config{
		DataDir:   *dataDir,
		Local:     nodes.LocalDialer{Bin: *nodeBin, Root: *nodeRoot},
		Dist:      nodes.Dist{Dir: *dist},
		RemoteDir: *remoteDir,
		SSHConfig: *sshConfig,
	})
	if err != nil {
		fail(err)
	}
}

func run(listen string, cfg hub.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	h, err := hub.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer h.Close()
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

func fail(err error) {
	fmt.Fprintln(os.Stderr, "molchuan:", err)
	os.Exit(1)
}
