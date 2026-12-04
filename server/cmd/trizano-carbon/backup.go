package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"golang.org/x/term"

	"github.com/1molchuan/1molchuan-code/server/hub"
)

const backupPassphraseEnv = "TRIZANO_BACKUP_PASSPHRASE"

func runBackup(defaultData string, args []string) error {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	dataDir := fs.String("data", defaultData, "the hub's state directory")
	outFile := fs.String("out", "", "output backup archive file")
	fs.Parse(args)
	if *outFile == "" || fs.NArg() != 0 {
		return errors.New("usage: trizano-carbon backup [--data DIR] --out FILE")
	}
	pass, err := readPassphrase(true)
	if err != nil {
		return err
	}
	if err := hub.Backup(*dataDir, *outFile, pass); err != nil {
		return err
	}
	fmt.Printf("备份已写入 %s\n", *outFile)
	return nil
}

func runRestore(defaultData string, args []string) error {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	dataDir := fs.String("data", defaultData, "the hub's state directory")
	inFile := fs.String("in", "", "input backup archive file")
	force := fs.Bool("force", false, "move existing non-empty data directory aside before restoring")
	fs.Parse(args)
	if *inFile == "" || fs.NArg() != 0 {
		return errors.New("usage: trizano-carbon restore [--data DIR] --in FILE [--force]")
	}
	pass, err := readPassphrase(false)
	if err != nil {
		return err
	}
	if err := hub.Restore(*dataDir, *inFile, pass, *force); err != nil {
		return err
	}
	fmt.Printf("已恢复到 %s\n", *dataDir)
	return nil
}

func readPassphrase(confirm bool) (string, error) {
	if p := os.Getenv(backupPassphraseEnv); p != "" {
		return p, nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", fmt.Errorf("非交互环境下请通过环境变量 %s 提供备份口令", backupPassphraseEnv)
	}
	fmt.Fprint(os.Stderr, "输入备份口令: ")
	p1, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if len(p1) == 0 {
		return "", errors.New("备份口令不能为空")
	}
	if !confirm {
		return string(p1), nil
	}
	fmt.Fprint(os.Stderr, "再次输入备份口令: ")
	p2, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(p1) != string(p2) {
		return "", errors.New("两次输入的口令不一致")
	}
	return string(p1), nil
}
