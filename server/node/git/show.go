package git

import (
	"context"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

// ReadFile reads the file at path (relative to the work tree's top) as the
// index holds it, or as commit rev does when that is not empty.
func ReadFile(ctx context.Context, dir, path, rev string) (*nodev1.ReadGitFileResponse, error) {
	t, err := requireWorkTree(ctx, dir)
	if err != nil {
		return nil, err
	}
	clean, err := validateRelPaths(t.root, []string{path})
	if err != nil {
		return nil, err
	}
	if len(clean) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "未指定文件")
	}
	// HEAD before the first commit names nothing, so no file is in it.
	if rev == "HEAD" && t.head == "" {
		return &nodev1.ReadGitFileResponse{}, nil
	}
	var listing []byte
	if rev == "" {
		listing, err = run(ctx, t.root, "ls-files", "-s", "-z", "--", clean[0])
	} else {
		listing, err = run(ctx, t.root, "ls-tree", "-z", "--end-of-options", rev, "--", clean[0])
	}
	if err != nil {
		return nil, err
	}
	if len(listing) == 0 {
		return &nodev1.ReadGitFileResponse{}, nil
	}
	// Both listings name the object as "<mode> <sha>" or "<mode> <type> <sha>"
	// before a tab (ls-files has the stage after the sha); the first entry
	// stands for a path in conflict.
	meta, _, _ := strings.Cut(strings.SplitN(string(listing), "\x00", 2)[0], "\t")
	fields := strings.Fields(meta)
	sha := fields[1]
	if rev != "" {
		sha = fields[2]
	}
	text, err := runCapped(ctx, t.root, maxBlameBytes+1, "cat-file", "blob", sha)
	if err != nil {
		return nil, err
	}
	if len(text) > maxBlameBytes {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "文件超过 1 MiB，不读取")
	}
	// Text in the encoding its bytes are in, as ReadFile gives the file's.
	if files.IsBinary(text) {
		return &nodev1.ReadGitFileResponse{Exists: true, Binary: true}, nil
	}
	return &nodev1.ReadGitFileResponse{Exists: true, Text: files.Decode(text)}, nil
}
