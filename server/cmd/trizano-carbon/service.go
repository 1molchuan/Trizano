package main

import (
	"flag"
	"fmt"
	"os"
	"os/user"
	"path/filepath"

	"github.com/1molchuan/trizano/server/internal/service"
)

const serviceUsage = `usage:
  trizano-carbon service install [-- <hub flags...>]
  trizano-carbon service uninstall
  trizano-carbon service status
`

func runService(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, serviceUsage)
		os.Exit(2)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "install":
		fs := flag.NewFlagSet("service install", flag.ExitOnError)
		fs.Usage = func() { fmt.Fprint(os.Stderr, serviceUsage) }
		fs.Parse(rest)
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if err := service.Install(service.Unit{
			Name: "trizano-carbon",
			Exe:  exe,
			Args: fs.Args(),
		}); err != nil {
			return err
		}
		st, err := service.Query("trizano-carbon")
		if err != nil {
			return err
		}
		fmt.Printf("已安装并启动常驻服务 trizano-carbon（%s）\n", st.Path)
		if !st.Linger {
			printLingerHint()
		}
		return nil
	case "uninstall":
		if len(rest) != 0 {
			fmt.Fprint(os.Stderr, serviceUsage)
			os.Exit(2)
		}
		if err := service.Uninstall("trizano-carbon"); err != nil {
			return err
		}
		fmt.Println("已卸载常驻服务 trizano-carbon")
		return nil
	case "status":
		if len(rest) != 0 {
			fmt.Fprint(os.Stderr, serviceUsage)
			os.Exit(2)
		}
		st, err := service.Query("trizano-carbon")
		if err != nil {
			return err
		}
		printServiceStatus("trizano-carbon", st)
		return nil
	default:
		fmt.Fprint(os.Stderr, serviceUsage)
		os.Exit(2)
		return nil
	}
}

func runLogs(args []string) error {
	fs := flag.NewFlagSet("logs", flag.ExitOnError)
	lines := fs.Int("n", 50, "number of log lines to display")
	follow := fs.Bool("f", false, "follow log output")
	fs.Parse(args)
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: trizano-carbon logs [-n N] [-f]")
		os.Exit(2)
	}
	return service.Logs("trizano-carbon", *lines, *follow)
}

func printServiceStatus(name string, st service.Status) {
	if !st.Installed {
		fmt.Printf("%s: 未安装（%s）\n", name, st.Path)
		return
	}
	state := "未运行"
	if st.Running {
		state = "运行中"
	}
	fmt.Printf("%s: %s（%s）\n", name, state, st.Path)
	if !st.Linger {
		printLingerHint()
	}
}

func printLingerHint() {
	who := "$USER"
	if u, err := user.Current(); err == nil && u.Username != "" {
		who = u.Username
	}
	fmt.Printf("提示：loginctl linger 未开启，退出登录后服务可能停止；可执行：sudo loginctl enable-linger %s\n", who)
}
