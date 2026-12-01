package node

import (
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// rootsPath stands above the drives' roots, which it lists.
const rootsPath = "/"

// browseRoots lists the drives when path is rootsPath.
func browseRoots(path string) (*nodev1.BrowseDirectoryResponse, bool, error) {
	if path != rootsPath {
		return nil, false, nil
	}
	buf := make([]uint16, 256)
	n, err := windows.GetLogicalDriveStrings(uint32(len(buf)), &buf[0])
	if err != nil {
		return nil, true, err
	}
	res := &nodev1.BrowseDirectoryResponse{Path: rootsPath}
	// "C:\" NUL "D:\" NUL ... NUL
	for _, root := range strings.Split(string(utf16.Decode(buf[:n])), "\x00") {
		if root == "" {
			continue
		}
		root = strings.TrimSuffix(root, `\`)
		res.Entries = append(res.Entries, &nodev1.DirectoryEntry{Name: root, Directory: true, Path: root + "/"})
	}
	return res, true, nil
}
