//go:build windows

// Command winprobe answers what Windows does to the node's processes, for the
// CI probe of feat/windows-native-nodes: the job the caller runs in, whether a
// detached process outlives an OpenSSH session, and whether stdio passes
// through OpenSSH's default shell unchanged.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var isProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

func main() {
	switch os.Args[1] {
	case "jobinfo":
		jobinfo(os.Args[2])
	case "cat":
		io.Copy(os.Stdout, os.Stdin)
	case "spawn":
		spawn(os.Args[2] == "1", os.Args[3])
	case "sleep":
		os.WriteFile(os.Args[2], []byte(strconv.Itoa(os.Getpid())), 0o644)
		time.Sleep(10 * time.Minute)
	case "alive":
		alive(os.Args[2])
	case "passthrough":
		passthrough(os.Args[2], os.Args[3])
	}
}

func jobinfo(label string) {
	var in int32
	r, _, err := isProcessInJob.Call(uintptr(windows.CurrentProcess()), 0, uintptr(unsafe.Pointer(&in)))
	if r == 0 {
		fmt.Printf("%s: IsProcessInJob failed: %v\n", label, err)
		os.Exit(1)
	}
	if in == 0 {
		fmt.Printf("%s: not in a job\n", label)
		return
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if err := windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
		fmt.Printf("%s: in a job, QueryInformationJobObject failed: %v\n", label, err)
		os.Exit(1)
	}
	f := info.BasicLimitInformation.LimitFlags
	fmt.Printf("%s: in a job, limits 0x%x kill_on_close=%v breakaway_ok=%v silent_breakaway_ok=%v\n", label, f,
		f&windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE != 0, f&windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK != 0, f&windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK != 0)
}

func spawn(breakaway bool, pidFile string) {
	exe, _ := os.Executable()
	cmd := exec.Command(exe, "sleep", pidFile)
	flags := uint32(windows.CREATE_NO_WINDOW)
	if breakaway {
		flags |= windows.CREATE_BREAKAWAY_FROM_JOB
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
	if err := cmd.Start(); err != nil {
		fmt.Printf("spawn breakaway=%v: %v\n", breakaway, err)
		os.Exit(1)
	}
	for range 50 {
		if _, err := os.Stat(pidFile); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Printf("spawn breakaway=%v: started %d\n", breakaway, cmd.Process.Pid)
	cmd.Process.Release()
}

func alive(pidFile string) {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		fmt.Printf("%s: no pid: %v\n", pidFile, err)
		return
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		fmt.Printf("%s: pid %d gone (%v)\n", pidFile, pid, err)
		return
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, 0)
	fmt.Printf("%s: pid %d alive=%v\n", pidFile, pid, ev == uint32(windows.WAIT_TIMEOUT))
	if ev == uint32(windows.WAIT_TIMEOUT) {
		p, _ := os.FindProcess(pid)
		p.Kill()
	}
}

// passthrough sends 4 MiB of random bytes through `ssh host <remote> cat`
// and checks they come back unchanged.
func passthrough(host, remote string) {
	data := make([]byte, 4<<20)
	rand.Read(data)
	cmd := exec.Command("ssh", host, remote+" cat")
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	done := make(chan struct{})
	var out []byte
	var err error
	go func() { out, err = cmd.Output(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		cmd.Process.Kill()
		fmt.Println("passthrough: hung for 60 s")
		os.Exit(1)
	}
	want, got := sha256.Sum256(data), sha256.Sum256(out)
	fmt.Printf("passthrough: sent %d, got %d, same=%v, err=%v, stderr=%q\n", len(data), len(out), want == got, err, strings.ToValidUTF8(stderr.String(), "?"))
	if want != got {
		os.Exit(1)
	}
}
