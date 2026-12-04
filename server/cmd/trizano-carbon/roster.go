package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/1molchuan/1molchuan-code/server/hub"
)

// runRoster runs `trizano-carbon roster reset`.
func runRoster(defaultData string, args []string) error {
	if len(args) == 0 || args[0] != "reset" {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	fs := flag.NewFlagSet("roster reset", flag.ExitOnError)
	dataDir := fs.String("data", defaultData, "the hub's state directory")
	var drop []string
	fs.Func("drop", "a member to leave out, as devices/ID, nodes/ID or entries/ID; repeatable",
		func(s string) error { drop = append(drop, s); return nil })
	fs.Parse(args[1:])
	if fs.NArg() != 0 {
		return errors.New("usage: trizano-carbon roster reset [--data DIR] [--drop devices/ID|nodes/ID|entries/ID ...]")
	}
	r, err := hub.ResetRoster(*dataDir, drop)
	if err != nil {
		return err
	}
	fmt.Printf("已开始名册的第 %d 纪元；hub 下次启动时会把它推给各节点\n", r.Epoch)
	return nil
}
