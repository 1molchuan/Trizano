// Command molchuan-node is the per-machine daemon of 1molchuan-code.
//
//	molchuan-node serve   run the daemon in the foreground
//	molchuan-node attach  bridge stdio to the daemon, starting it if needed
//	molchuan-node stop    have the daemon stop its agents and exit, if it runs
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/1molchuan/1molchuan-code/server/node"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cmd == "nodes" || cmd == "delegate" || cmd == "thread" || cmd == "discuss" {
		if err := runOrchCLI(ctx, cmd, args); err != nil {
			fail(err)
		}
		return
	}
	if cmd == "mcp" {
		if err := runMCPServer(ctx, os.Stdin, os.Stdout, callOrch); err != nil {
			fail(err)
		}
		return
	}

	flags := flag.NewFlagSet(cmd, flag.ExitOnError)
	root := flags.String("root", "", "state directory (default ~/.1molchuan/node)")
	flags.Parse(args)

	layout, err := node.DefaultLayout()
	if err != nil {
		fail(err)
	}
	if *root != "" {
		// Absolute, since agents are given paths under it and the hub passes
		// one relative to the ssh login's home.
		if layout.Root, err = filepath.Abs(*root); err != nil {
			fail(err)
		}
	}

	switch cmd {
	case "serve":
		err = node.Serve(ctx, layout)
	case "attach":
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
		err = node.Attach(ctx, layout, os.Stdin, os.Stdout)
	case "stop":
		err = node.Stop(ctx, layout)
	default:
		usage()
	}
	if err != nil {
		fail(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: molchuan-node serve|attach|stop|nodes|delegate|thread|discuss|mcp ...")
	os.Exit(2)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "molchuan-node:", err)
	os.Exit(1)
}
