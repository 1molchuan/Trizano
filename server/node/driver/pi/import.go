package pi

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

var _ driver.Importer = (*Driver)(nil)

const maxSessionLineBytes = 16 << 20

type sessionEntry struct {
	Type      string        `json:"type"`
	Version   int           `json:"version"`
	ID        string        `json:"id"`
	ParentID  string        `json:"parentId"`
	Timestamp string        `json:"timestamp"`
	Cwd       string        `json:"cwd"`
	Name      string        `json:"name"`
	Message   *agentMessage `json:"message"`
}

// Conversations scans Pi's sessions directory read-only for sessions belonging
// to cwd. Each Conversation.Handle is the absolute path to the .jsonl file.
func (d *Driver) Conversations(ctx context.Context, cwd string) ([]driver.Conversation, error) {
	sessionsDir, err := piSessionsDir()
	if err != nil {
		return nil, err
	}
	var out []driver.Conversation
	seen := make(map[string]bool)
	for _, dir := range sessionDirsForCwd(sessionsDir, cwd) {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			if seen[full] {
				continue
			}
			seen[full] = true
			conv, ok := peekSession(full, cwd)
			if ok {
				out = append(out, conv)
			}
		}
	}
	slices.SortFunc(out, func(a, b driver.Conversation) int {
		if b.UpdateTime.After(a.UpdateTime) {
			return 1
		}
		if a.UpdateTime.After(b.UpdateTime) {
			return -1
		}
		return strings.Compare(a.Handle, b.Handle)
	})
	return out, nil
}

// Read parses a Pi v3 tree JSONL session file and reconstructs the linear
// conversation along the path ending at the last entry.
func (d *Driver) Read(ctx context.Context, cwd, handle string) ([]*nodev1.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, header, err := loadSessionEntries(handle)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, connect.Errorf(connect.CodeNotFound, "Pi 会话文件不存在：%s", handle)
		}
		return nil, connect.Errorf(connect.CodeInternal, "读取 Pi 会话失败：%v", err)
	}
	if header == nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "无效的 Pi 会话文件：%s", handle)
	}

	path := activeBranch(entries)
	var items []*nodev1.Item
	tools := make(map[string]*nodev1.Item)

	for idx, e := range path {
		if e.Type != "message" || e.Message == nil {
			continue
		}
		msg := e.Message
		eid := e.ID
		if eid == "" {
			eid = fmt.Sprintf("l%d", idx)
		}
		switch msg.Role {
		case "system":
			continue
		case "user":
			if text := extractMessageText(msg.Content); text != "" {
				items = append(items, &nodev1.Item{
					Id:   "pi-u-" + eid,
					Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: text}},
				})
			}
		case "assistant":
			for bi, b := range parseContentBlocks(msg.Content) {
				switch b.Type {
				case "thinking":
					if b.Thinking != "" {
						items = append(items, &nodev1.Item{
							Id:   fmt.Sprintf("pi-r-%s-%d", eid, bi),
							Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: b.Thinking}},
						})
					}
				case "text":
					if b.Text != "" {
						items = append(items, &nodev1.Item{
							Id:   fmt.Sprintf("pi-t-%s-%d", eid, bi),
							Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: b.Text}},
						})
					}
				case "toolCall":
					it := toolItem(b.ID, b.Name, b.Arguments)
					it.GetTool().Status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
					tools[b.ID] = it
					items = append(items, it)
				}
			}
		case "toolResult":
			if it, ok := tools[msg.ToolCallID]; ok {
				call := it.GetTool()
				call.Output = resultText(parseContentBlocks(msg.Content))
				if msg.IsError {
					call.Status = nodev1.ToolStatus_TOOL_STATUS_FAILED
				} else {
					call.Status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
				}
			}
		}
	}
	return items, nil
}

func piSessionsDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv("PI_CODING_AGENT_DIR")); env != "" {
		return filepath.Join(env, "sessions"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".pi", "agent", "sessions"), nil
}

// encodeCwdRaw matches Pi's getDefaultSessionDirPath: strips leading path
// separator and replaces '/', '\', and ':' with '-', wrapped in "--...--".
func encodeCwdRaw(p string) string {
	trimmed := strings.TrimLeft(filepath.Clean(p), `/\`)
	r := strings.NewReplacer("/", "-", `\`, "-", ":", "-")
	return "--" + r.Replace(trimmed) + "--"
}

func sessionDirsForCwd(sessionsRoot, cwd string) []string {
	clean := filepath.Clean(cwd)
	first := filepath.Join(sessionsRoot, encodeCwdRaw(clean))
	dirs := []string{first}
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved != clean {
		second := filepath.Join(sessionsRoot, encodeCwdRaw(resolved))
		if second != first {
			dirs = append(dirs, second)
		}
	}
	return dirs
}

func peekSession(path, fallbackCwd string) (driver.Conversation, bool) {
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return driver.Conversation{}, false
	}
	entries, header, err := loadSessionEntries(path)
	if err != nil || header == nil {
		return driver.Conversation{}, false
	}
	var (
		hasMsg     bool
		firstUser  string
		name       string
		lastActive time.Time
	)
	for _, e := range activeBranch(entries) {
		switch e.Type {
		case "session_info":
			name = strings.TrimSpace(e.Name)
		case "message":
			if e.Message == nil {
				continue
			}
			role := e.Message.Role
			if role != "user" && role != "assistant" {
				continue
			}
			hasMsg = true
			if e.Message.Timestamp > 0 {
				if t := time.UnixMilli(e.Message.Timestamp); t.After(lastActive) {
					lastActive = t
				}
			} else if t, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil && t.After(lastActive) {
				lastActive = t
			}
			if firstUser == "" && role == "user" {
				firstUser = strings.TrimSpace(extractMessageText(e.Message.Content))
			}
		}
	}
	if !hasMsg {
		return driver.Conversation{}, false
	}
	if lastActive.IsZero() {
		if t, err := time.Parse(time.RFC3339Nano, header.Timestamp); err == nil {
			lastActive = t
		} else {
			lastActive = info.ModTime()
		}
	}
	return driver.Conversation{
		Handle:     path,
		Cwd:        cmp.Or(header.Cwd, fallbackCwd),
		Title:      cmp.Or(name, firstUser),
		UpdateTime: lastActive,
	}, true
}

func loadSessionEntries(path string) (entries []sessionEntry, header *sessionEntry, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	r := bufio.NewReaderSize(f, 64<<10)
	var long []byte
	for {
		line, rerr := r.ReadSlice('\n')
		if rerr == bufio.ErrBufferFull {
			long = append(long[:0], line...)
			for rerr == bufio.ErrBufferFull {
				line, rerr = r.ReadSlice('\n')
				if len(long) <= maxSessionLineBytes {
					long = append(long, line...)
				}
			}
			line = long
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 && (rerr == nil || rerr == io.EOF) && len(trimmed) <= maxSessionLineBytes {
			var e sessionEntry
			if json.Unmarshal(trimmed, &e) == nil {
				if header == nil && e.Type == "session" && e.ID != "" {
					cp := e
					header = &cp
				} else if header != nil && e.Type != "session" {
					entries = append(entries, e)
				}
			}
		}
		if rerr == io.EOF {
			return entries, header, nil
		}
		if rerr != nil {
			return nil, nil, rerr
		}
	}
}

// activeBranch walks parentId pointers back from the last entry in the file
// (Pi's current leaf) to the root and reverses to chronological order.
func activeBranch(entries []sessionEntry) []sessionEntry {
	if len(entries) == 0 {
		return nil
	}
	last := entries[len(entries)-1]
	if last.ID == "" {
		// v1 linear format without id/parentId.
		return entries
	}
	byID := make(map[string]sessionEntry, len(entries))
	for _, e := range entries {
		if e.ID != "" {
			byID[e.ID] = e
		}
	}
	var path []sessionEntry
	visited := make(map[string]bool)
	cur := last
	for {
		if visited[cur.ID] {
			break
		}
		visited[cur.ID] = true
		path = append(path, cur)
		if cur.ParentID == "" {
			break
		}
		parent, ok := byID[cur.ParentID]
		if !ok {
			break
		}
		cur = parent
	}
	slices.Reverse(path)
	return path
}

func extractMessageText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return resultText(parseContentBlocks(raw))
}

func parseContentBlocks(raw json.RawMessage) []contentBlock {
	if len(raw) == 0 {
		return nil
	}
	var blocks []contentBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	return blocks
}
