package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/net/http2"

	"github.com/1molchuan/1molchuan-code/server/internal/orch"
)

func runOrchCLI(ctx context.Context, cmd string, args []string) error {
	switch cmd {
	case "nodes":
		var res orch.NodesListResponse
		if err := callOrch(ctx, orch.MethodNodesList, struct{}{}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "delegate":
		if len(args) == 0 || args[0] != "start" {
			return errors.New("usage: molchuan-node delegate start --agent <id> --task <text> [flags]")
		}
		fs := flag.NewFlagSet("delegate start", flag.ContinueOnError)
		agent := fs.String("agent", "", "target agent id (e.g. claude, codex, antigravity)")
		nodeID := fs.String("node", "", "target hub node id (default: current node)")
		ws := fs.String("workspace", "", "target workspace resource name")
		model := fs.String("model", "", "override model id")
		mode := fs.String("mode", "", "override permission mode id")
		title := fs.String("task-name", "", "short child session title")
		task := fs.String("task", "", "task instructions for the child session")
		wtBranch := fs.String("worktree", "", "optional git worktree branch name")
		wtBase := fs.String("base", "", "optional git ref for worktree base (default HEAD)")
		watch := fs.Bool("watch", false, "subscribe until the delegated turn finishes (notifies on needs_input, stall, and completion)")
		note := fs.String("note", "", "optional note attached to the watch callback")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *task == "" && fs.NArg() > 0 {
			*task = strings.Join(fs.Args(), " ")
		}
		var res orch.DelegateStartResponse
		if err := callOrch(ctx, orch.MethodDelegateStart, orch.DelegateStartRequest{
			TargetNode:      *nodeID,
			TargetWorkspace: *ws,
			Agent:           *agent,
			Model:           *model,
			Mode:            *mode,
			Title:           *title,
			Task:            *task,
			WorktreeBranch:  *wtBranch,
			WorktreeBase:    *wtBase,
			Watch:           *watch,
			Note:            *note,
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "thread":
		if len(args) == 0 {
			return errors.New("usage: molchuan-node thread list|read|wait|send|answer|cancel|watch|unwatch|watches ...")
		}
		return runThreadCLI(ctx, args[0], args[1:])

	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func runThreadCLI(ctx context.Context, sub string, args []string) error {
	switch sub {
	case "list":
		fs := flag.NewFlagSet("thread list", flag.ContinueOnError)
		nodeID := fs.String("node", "", "target node id")
		parent := fs.String("parent", "", "filter by parent session")
		if err := fs.Parse(args); err != nil {
			return err
		}
		var res orch.ThreadListResponse
		if err := callOrch(ctx, orch.MethodThreadList, orch.ThreadListRequest{
			TargetNode:    *nodeID,
			ParentSession: *parent,
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "read":
		ref, rest, err := popRef(args)
		if err != nil {
			return errors.New("usage: molchuan-node thread read <ref> [--messages] [--from N] [--to M]")
		}
		fs := flag.NewFlagSet("thread read", flag.ContinueOnError)
		messages := fs.Bool("messages", false, "include turn-by-turn messages")
		from := fs.Int("from", 0, "1-based start turn")
		to := fs.Int("to", 0, "1-based end turn")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		nodeID, sess := splitSessionRef(ref)
		var res orch.ThreadReadResponse
		if err := callOrch(ctx, orch.MethodThreadRead, orch.ThreadReadRequest{
			TargetNode:      nodeID,
			Session:         sess,
			IncludeMessages: *messages,
			FromTurn:        int32(*from),
			ToTurn:          int32(*to),
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "wait":
		ref, rest, err := popRef(args)
		if err != nil {
			return errors.New("usage: molchuan-node thread wait <ref> [--timeout 300s]")
		}
		fs := flag.NewFlagSet("thread wait", flag.ContinueOnError)
		timeout := fs.Duration("timeout", 5*time.Minute, "wait timeout")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		nodeID, sess := splitSessionRef(ref)
		deadline := time.Now().Add(*timeout)
		for {
			var res orch.ThreadReadResponse
			if err := callOrch(ctx, orch.MethodThreadRead, orch.ThreadReadRequest{
				TargetNode: nodeID,
				Session:    sess,
			}, &res); err != nil {
				return err
			}
			if res.State != "running" || len(res.PendingQuestions) > 0 {
				return printJSON(res)
			}
			if time.Now().After(deadline) {
				return printJSON(map[string]any{"timedOut": true, "session": res})
			}
			select {
			case <-time.After(250 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
		}

	case "send":
		ref, rest, err := popRef(args)
		if err != nil {
			return errors.New("usage: molchuan-node thread send <ref> --text <msg> [--interrupt] [--watch]")
		}
		fs := flag.NewFlagSet("thread send", flag.ContinueOnError)
		text := fs.String("text", "", "message text")
		interrupt := fs.Bool("interrupt", false, "interrupt active turn before sending")
		watch := fs.Bool("watch", false, "subscribe until the sent turn finishes (stays active across needs_input and stall)")
		note := fs.String("note", "", "optional watch note")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if *text == "" && fs.NArg() > 0 {
			*text = strings.Join(fs.Args(), " ")
		}
		nodeID, sess := splitSessionRef(ref)
		var res orch.ThreadSendResponse
		if err := callOrch(ctx, orch.MethodThreadSend, orch.ThreadSendRequest{
			TargetNode: nodeID,
			Session:    sess,
			Text:       *text,
			Interrupt:  *interrupt,
			Watch:      *watch,
			Note:       *note,
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "answer":
		ref, rest, err := popRef(args)
		if err != nil {
			return errors.New("usage: molchuan-node thread answer <ref> --item <id> [--option <id>] [--text ...] [--answers-json ...]")
		}
		fs := flag.NewFlagSet("thread answer", flag.ContinueOnError)
		itemID := fs.String("item", "", "prompt item id")
		option := fs.String("option", "", "prompt option id (defaults to the primary allow/submit option)")
		text := fs.String("text", "", "free-form answer text")
		answersJSON := fs.String("answers-json", "", "JSON array of string arrays, one per question")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		var answers [][]string
		if *answersJSON != "" {
			if err := json.Unmarshal([]byte(*answersJSON), &answers); err != nil {
				return fmt.Errorf("invalid --answers-json: %w", err)
			}
		}
		nodeID, sess := splitSessionRef(ref)
		var res orch.ThreadAnswerResponse
		if err := callOrch(ctx, orch.MethodThreadAnswer, orch.ThreadAnswerRequest{
			TargetNode: nodeID,
			Session:    sess,
			ItemID:     *itemID,
			Option:     *option,
			Text:       *text,
			Answers:    answers,
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "cancel":
		ref, _, err := popRef(args)
		if err != nil {
			return errors.New("usage: molchuan-node thread cancel <ref>")
		}
		nodeID, sess := splitSessionRef(ref)
		var res orch.ThreadCancelResponse
		if err := callOrch(ctx, orch.MethodThreadCancel, orch.ThreadCancelRequest{
			TargetNode: nodeID,
			Session:    sess,
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "watch":
		ref, rest, err := popRef(args)
		if err != nil {
			return errors.New("usage: molchuan-node thread watch <ref> [--note ...]")
		}
		fs := flag.NewFlagSet("thread watch", flag.ContinueOnError)
		note := fs.String("note", "", "optional note")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		nodeID, sess := splitSessionRef(ref)
		var res orch.ThreadWatchResponse
		if err := callOrch(ctx, orch.MethodThreadWatch, orch.ThreadWatchRequest{
			TargetNode: nodeID,
			Session:    sess,
			Note:       *note,
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "unwatch":
		var ref string
		rest := args
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			ref, rest = args[0], args[1:]
		}
		fs := flag.NewFlagSet("thread unwatch", flag.ContinueOnError)
		watchID := fs.String("id", "", "optional watch id to cancel directly")
		nodeFlag := fs.String("node", "", "target node id when cancelling by --id on a remote node")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if ref == "" && *watchID == "" {
			return errors.New("usage: molchuan-node thread unwatch <ref> | --id <watch-id> [--node <node-id>]")
		}
		nodeID, sess := "", ""
		if ref != "" {
			nodeID, sess = splitSessionRef(ref)
		}
		if *nodeFlag != "" {
			nodeID = *nodeFlag
		}
		var res orch.ThreadUnwatchResponse
		if err := callOrch(ctx, orch.MethodThreadUnwatch, orch.ThreadUnwatchRequest{
			TargetNode: nodeID,
			Session:    sess,
			WatchID:    *watchID,
		}, &res); err != nil {
			return err
		}
		return printJSON(res)

	case "watches":
		var res orch.ThreadWatchesResponse
		if err := callOrch(ctx, orch.MethodThreadWatches, struct{}{}, &res); err != nil {
			return err
		}
		return printJSON(res)

	default:
		return fmt.Errorf("unknown thread subcommand %q", sub)
	}
}

func popRef(args []string) (string, []string, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", nil, errors.New("missing session ref")
	}
	return args[0], args[1:], nil
}

// splitSessionRef parses "<node>/sessions/<id>" or "sessions/<id>".
func splitSessionRef(ref string) (nodeID, session string) {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "molchuan-session://")
	if strings.HasPrefix(ref, "sessions/") {
		return "", ref
	}
	if n, rest, ok := strings.Cut(ref, "/sessions/"); ok {
		return n, "sessions/" + rest
	}
	return "", "sessions/" + ref
}

func callOrch(ctx context.Context, method string, payload any, out any) error {
	sock := os.Getenv("MOLCHUAN_SOCKET")
	token := os.Getenv("MOLCHUAN_SESSION_TOKEN")
	if sock == "" || token == "" {
		return errors.New("MOLCHUAN_SOCKET 和 MOLCHUAN_SESSION_TOKEN 环境变量未设置（仅可在 1molchuan 会话内调用）")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	client := &http.Client{
		Transport: &http2.Transport{
			AllowHTTP: true,
			DialTLSContext: func(ctx context.Context, _, _ string, _ *tls.Config) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sock)
			},
		},
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://node/internal/orch/"+method, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var e struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &e) == nil && e.Message != "" {
			return fmt.Errorf("%s (%s)", e.Message, e.Code)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if out != nil && len(body) > 0 {
		return json.Unmarshal(body, out)
	}
	return nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
