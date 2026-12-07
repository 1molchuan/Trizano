// Command trizano-carbon is the Trizano hub: it serves the web UI and API
// and drives the nodes. Its subcommands let the owner, on the hub's machine,
// approve devices and sign them out.
package main

import (
	"cmp"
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
	"sync/atomic"
	"syscall"
	"time"

	"github.com/1molchuan/trizano/server/hub"
	"github.com/1molchuan/trizano/server/hub/nodes"
	"github.com/1molchuan/trizano/server/hub/selfupdate"
	"github.com/1molchuan/trizano/server/internal/version"
)

const usage = `usage:
  trizano-carbon [flags]                           run the hub
  trizano-carbon pairings                          list devices and nodes waiting for approval
  trizano-carbon approve CODE                      let the device or node showing CODE in
  trizano-carbon deny CODE                         turn the device or node showing CODE away
  trizano-carbon devices                           list the devices that may sign in
  trizano-carbon revoke DEVICE                     sign DEVICE out everywhere and remove it
  trizano-carbon backup [--data DIR] --out FILE    create an encrypted backup of the hub state
  trizano-carbon restore [--data DIR] --in FILE    restore the hub state from an encrypted backup
  trizano-carbon entry join URL [--origin ORIGIN]  join the roster of the entry at URL as another entry
  trizano-carbon roster reset [--drop NAME ...]    start a new roster epoch without the named members
                                             (devices/ID, nodes/ID, entries/ID); the hub must be
                                             stopped and this entry must hold the roster's root
  trizano-carbon service install|uninstall|status  manage the background user service
  trizano-carbon logs [-n N] [-f]                  show logs of the background user service
  trizano-carbon setup [flags]                     interactive setup wizard for the hub
  trizano-carbon bootstrap                         create a one-time first-device pairing link and QR code
  trizano-carbon status [--json]                   show hub, service, devices, and nodes status
  trizano-carbon version                           print the hub version

Every command takes --data to name the hub's state directory.
`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version.Version)
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fail(err)
	}
	defaultData := filepath.Join(home, ".trizano", "hub")
	if len(os.Args) > 1 && os.Args[1][0] != '-' {
		switch os.Args[1] {
		case "backup":
			if err := runBackup(defaultData, os.Args[2:]); err != nil {
				fail(err)
			}
		case "restore":
			if err := runRestore(defaultData, os.Args[2:]); err != nil {
				fail(err)
			}
		case "entry":
			if err := runEntry(defaultData, os.Args[2:]); err != nil {
				fail(err)
			}
		case "roster":
			if err := runRoster(defaultData, os.Args[2:]); err != nil {
				fail(err)
			}
		case "service":
			if err := runService(os.Args[2:]); err != nil {
				fail(err)
			}
		case "logs":
			if err := runLogs(os.Args[2:]); err != nil {
				fail(err)
			}
		case "setup":
			if err := runSetup(defaultData, os.Args[2:]); err != nil {
				fail(err)
			}
		case "bootstrap":
			if err := runBootstrap(defaultData, os.Args[2:]); err != nil {
				fail(err)
			}
		case "status":
			if err := runStatus(defaultData, os.Args[2:]); err != nil {
				fail(err)
			}
		default:
			if err := admin(defaultData, os.Args[1], os.Args[2:]); err != nil {
				fail(err)
			}
		}
		return
	}

	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	exeDir := filepath.Dir(exe)
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usage, "\nflags:\n")
		flag.PrintDefaults()
	}
	listen := flag.String("listen", "127.0.0.1:47900", "address of the web UI and API")
	var origins []string
	flag.Func("origin", "a web origin browsers reach the hub at, like https://code.example.com; repeatable (http://localhost:<port> of --listen is always allowed)",
		func(s string) error { origins = append(origins, s); return nil })
	dataDir := flag.String("data", defaultData, "the hub's state directory")
	nodeBin := flag.String("node-bin", filepath.Join(exeDir, "trizano-h3"), "node program for this machine")
	nodeRoot := flag.String("node-root", "", "state directory of this machine's node (default ~/.trizano/node)")
	noLocalNode := flag.Bool("no-local-node", false, "do not start or register a local node on this machine")
	dist := flag.String("node-dist", filepath.Join(exeDir, "dist"), "directory of trizano-h3_<os>_<arch> programs for ssh and WSL nodes")
	remoteDir := flag.String("remote-dir", ".trizano", "where ssh and WSL nodes keep the node program and state, relative to the remote home")
	sshConfig := flag.String("ssh-config", "", "ssh config file (default ~/.ssh/config)")
	notifyPlugins := flag.String("notify-plugins", "", "directory of notification channel plugins (skip downloading)")
	flag.Parse()

	_, port, err := net.SplitHostPort(*listen)
	if err != nil {
		fail(err)
	}
	restart, err := run(*listen, hub.Config{
		DataDir:         *dataDir,
		Origins:         append([]string{"http://localhost:" + port}, origins...),
		Origin:          cmp.Or(origins...),
		Local:           nodes.LocalDialer{Bin: *nodeBin, Root: *nodeRoot},
		NoLocalNode:     *noLocalNode,
		Dist:            nodes.Dist{Dir: *dist},
		RemoteDir:       *remoteDir,
		SSHConfig:       *sshConfig,
		NotifyPluginDir: *notifyPlugins,
		SelfUpdate: &selfupdate.Config{
			AppDir:   exeDir,
			NodeBin:  *nodeBin,
			NodeDist: *dist,
		},
	})
	if err != nil {
		fail(err)
	}
	if restart {
		if err := restartHub(filepath.Join(exeDir, "trizano-carbon")); err != nil {
			fail(err)
		}
	}
}

func run(listen string, cfg hub.Config) (bool, error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wantRestart atomic.Bool
	if cfg.SelfUpdate != nil {
		su := *cfg.SelfUpdate
		su.Restart = func() {
			wantRestart.Store(true)
			cancel()
		}
		cfg.SelfUpdate = &su
	}

	h, err := hub.New(ctx, cfg)
	if err != nil {
		return false, err
	}
	defer h.Close()
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return false, err
	}
	adminLn, err := h.ListenAdmin()
	if err != nil {
		ln.Close()
		return false, err
	}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Handler: h.Handler(), Protocols: protocols, ReadHeaderTimeout: 10 * time.Second}
	adminSrv := &http.Server{Handler: h.AdminHandler(), ReadHeaderTimeout: 10 * time.Second}
	defer srv.Close()
	defer adminSrv.Close()
	go adminSrv.Serve(adminLn)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		adminSrv.Shutdown(shutdown)
		srv.Shutdown(shutdown)
	}()
	slog.Info("hub listening", "addr", "http://"+ln.Addr().String(), "origins", cfg.Origins)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return false, err
	}
	return wantRestart.Load(), nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "trizano-carbon:", err)
	os.Exit(1)
}
