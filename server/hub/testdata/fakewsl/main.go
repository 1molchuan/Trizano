// Command fakewsl imitates wsl.exe on a Windows machine for tests, run as
// `wsl.exe -d <distro> --exec <program> <args>...`. The distributions are
// the lines of the file fakewsl-distros beside the program; the home of each
// is the directory wsl-<distro> beside it, which the program gets as HOME,
// and WSL_DISTRO_NAME the distribution. Like wsl.exe, it leaves the program
// in the directory it was started in. An unknown
// distribution gets wsl.exe's complaint in UTF-16, as wsl.exe writes its own
// messages unless WSL_UTF8 is set.
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf16"
)

func main() {
	args := os.Args[1:]
	if len(args) < 4 || args[0] != "-d" || args[2] != "--exec" {
		fail(fmt.Sprintf("fakewsl: unexpected arguments %q", args))
	}
	distro, argv := args[1], args[3:]
	exe, err := os.Executable()
	if err != nil {
		fail(err.Error())
	}
	dir := filepath.Dir(exe)
	list, _ := os.ReadFile(filepath.Join(dir, "fakewsl-distros"))
	if !slices.ContainsFunc(strings.Fields(string(list)), func(d string) bool { return strings.EqualFold(d, distro) }) {
		message := "There is no distribution with the supplied name.\r\nError code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND\r\n"
		if os.Getenv("WSL_UTF8") == "1" {
			os.Stderr.WriteString(message)
		} else {
			units := utf16.Encode([]rune(message))
			b := make([]byte, 2*len(units))
			for i, u := range units {
				binary.LittleEndian.PutUint16(b[2*i:], u)
			}
			os.Stderr.Write(b)
		}
		os.Exit(255)
	}
	home := filepath.Join(dir, "wsl-"+distro)
	if err := os.MkdirAll(home, 0o700); err != nil {
		fail(err.Error())
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		fail(err.Error())
	}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "WSL_DISTRO_NAME=")
	})
	env = append(env, "HOME="+home, "WSL_DISTRO_NAME="+distro)
	fail(syscall.Exec(path, argv, env).Error())
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
