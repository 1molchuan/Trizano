// Parsing of git blame --line-porcelain output is adapted from
// github.com/Licoy/huncrow internal/gitx/blame.go (v0.6.0, commit 9d6b5c0,
// AGPL-3.0), modified for Trizano on 2026-12-09.

package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// maxBlameBytes is the largest file BlameFile and ReadGitFile take: the
// same 1 MiB ReadFile shows, so a client's text and the blame agree.
const maxBlameBytes = 1 << 20

// Blame tells who last changed each line of the file at path (relative to the
// work tree's top): as it is on disk, or at rev when that is not empty.
func Blame(ctx context.Context, dir, path, rev string) (*nodev1.BlameFileResponse, error) {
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
	rel := clean[0]
	tracked, err := run(ctx, t.root, "ls-files", "-z", "--", rel)
	if err != nil {
		return nil, err
	}
	if len(tracked) == 0 {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "文件尚未加入 Git")
	}
	// The bytes are read once and handed to git, so the lines, the hash and
	// the file a client holds are one and the same.
	var data []byte
	args := []string{"blame", "--line-porcelain", "--no-textconv"}
	var stdin []byte
	if rev == "" {
		abs := filepath.Join(t.root, rel)
		info, err := os.Stat(abs)
		if err != nil {
			return nil, connect.Errorf(connect.CodeNotFound, "读不到文件：%v", err)
		}
		if info.Size() > maxBlameBytes {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "文件超过 1 MiB，不显示 Git blame")
		}
		if data, err = os.ReadFile(abs); err != nil {
			return nil, connect.Errorf(connect.CodeNotFound, "读不到文件：%v", err)
		}
		args = append(args, "--contents", "-")
		stdin = data
	} else {
		if data, err = runCapped(ctx, t.root, maxBlameBytes+1, "show", "--end-of-options", rev+":"+rel); err != nil {
			return nil, err
		}
		if len(data) > maxBlameBytes {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "文件超过 1 MiB，不显示 Git blame")
		}
		args = append(args, "--end-of-options", rev)
	}
	out, err := runIn(ctx, t.root, nil, stdin, math.MaxInt, append(args, "--", rel)...)
	if err != nil {
		return nil, err
	}
	resp, err := parseBlame(out)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	resp.Sha256 = hex.EncodeToString(sum[:])
	if t.head != "" {
		head, err := run(ctx, t.root, "rev-parse", "HEAD")
		if err != nil {
			return nil, err
		}
		resp.Head = strings.TrimSpace(string(head))
	}
	return resp, nil
}

// blameRecord is one line's header and fields from --line-porcelain.
type blameRecord struct {
	sha                  string
	author, email, title string
	authorTime           int64
}

// parseBlame reads --line-porcelain output into runs of lines of one commit.
func parseBlame(out []byte) (*nodev1.BlameFileResponse, error) {
	resp := &nodev1.BlameFileResponse{}
	index := map[string]int32{}
	var rec *blameRecord
	var next int32
	for line := range bytes.SplitSeq(out, []byte{'\n'}) {
		switch {
		case rec == nil:
			if len(line) == 0 {
				continue
			}
			sha, _, _ := strings.Cut(string(line), " ")
			rec = &blameRecord{sha: sha}
		case line[0] == '\t':
			add(resp, index, rec, next)
			next++
			rec = nil
		default:
			key, value, _ := strings.Cut(string(line), " ")
			switch key {
			case "author":
				rec.author = value
			case "author-mail":
				rec.email = strings.TrimSuffix(strings.TrimPrefix(value, "<"), ">")
			case "author-time":
				n, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("git blame 的作者时间无法解析：%q", value)
				}
				rec.authorTime = n
			case "summary":
				rec.title = value
			}
		}
	}
	return resp, nil
}

// add puts line number n of commit rec.sha into resp: onto the last range when
// it is of the same commit, else into a new one.
func add(resp *nodev1.BlameFileResponse, index map[string]int32, rec *blameRecord, n int32) {
	// git names lines not committed yet by the all-zero commit.
	uncommitted := strings.Trim(rec.sha, "0") == ""
	var commit int32
	if !uncommitted {
		var seen bool
		if commit, seen = index[rec.sha]; !seen {
			commit = int32(len(resp.Commits))
			index[rec.sha] = commit
			resp.Commits = append(resp.Commits, &nodev1.BlameCommit{
				Sha: rec.sha, Author: rec.author, AuthorEmail: rec.email,
				AuthorTime: timestamppb.New(time.Unix(rec.authorTime, 0)), Subject: rec.title,
			})
		}
	}
	if last := len(resp.Ranges) - 1; last >= 0 && resp.Ranges[last].Uncommitted == uncommitted && resp.Ranges[last].Commit == commit {
		resp.Ranges[last].Count++
		return
	}
	resp.Ranges = append(resp.Ranges, &nodev1.BlameRange{Start: n, Count: 1, Uncommitted: uncommitted, Commit: commit})
}
