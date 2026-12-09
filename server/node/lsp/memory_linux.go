package lsp

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// residentBytes is the resident memory of the processes in the group pid
// leads, from /proc.
func residentBytes(pid int) (int64, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}
	group := strconv.Itoa(pid)
	var pages int64
	for _, e := range entries {
		if e.Name()[0] < '0' || e.Name()[0] > '9' {
			continue
		}
		data, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			continue // Gone since listed, or another user's.
		}
		if err != nil {
			return 0, err
		}
		// The fields after the command, which may hold spaces, start with
		// state; pgrp is the third and rss the 22nd.
		fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+1:]))
		if fields[2] != group {
			continue
		}
		rss, err := strconv.ParseInt(fields[21], 10, 64)
		if err != nil {
			return 0, err
		}
		pages += rss
	}
	return pages * int64(os.Getpagesize()), nil
}
