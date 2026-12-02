package node

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"golang.org/x/net/http2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

const adminUsage = `usage:
  molchuan-node admin [--root DIR] sessions
  molchuan-node admin [--root DIR] show [--last N] <session>
  molchuan-node admin [--root DIR] prompts
  molchuan-node admin [--root DIR] answer [--option ID] [--text T] <session> <item>
  molchuan-node admin [--root DIR] send --text T <session>
  molchuan-node admin [--root DIR] cancel <session>`

// RunAdminCLI runs the owner emergency CLI against the node daemon's owner
// unix socket (<root>/run/node.sock). It never auto-starts the daemon.
func RunAdminCLI(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("admin", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	rootFlag := fs.String("root", "", "state directory (default ~/.1molchuan/node)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, adminUsage)
	}
	if fs.NArg() < 1 {
		return errors.New(adminUsage)
	}
	sub, subArgs := fs.Arg(0), fs.Args()[1:]

	layout, err := DefaultLayout()
	if err != nil {
		return err
	}
	if *rootFlag != "" {
		if layout.Root, err = filepath.Abs(*rootFlag); err != nil {
			return err
		}
	}

	client, closeConn, err := dialOwnerClient(layout)
	if err != nil {
		return err
	}
	defer closeConn()
	sessions := nodev1connect.NewSessionServiceClient(client)

	switch sub {
	case "sessions":
		if len(subArgs) > 0 {
			return errors.New("usage: molchuan-node admin [--root DIR] sessions")
		}
		res, err := sessions.ListSessions(ctx, &nodev1.ListSessionsRequest{})
		if err != nil {
			return err
		}
		if len(res.Sessions) == 0 {
			fmt.Fprintln(out, "没有会话")
			return nil
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\t状态\t智能体\t标题")
		for _, s := range res.Sessions {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Name, adminSessionState(s), s.Agent, s.Title)
		}
		return tw.Flush()

	case "show":
		sfs := flag.NewFlagSet("admin show", flag.ContinueOnError)
		sfs.SetOutput(io.Discard)
		last := sfs.Int("last", 20, "number of trailing items to print")
		if err := sfs.Parse(subArgs); err != nil || sfs.NArg() != 1 {
			return errors.New("usage: molchuan-node admin [--root DIR] show [--last N] <session>")
		}
		view, err := sessions.GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: normalizeAdminSession(sfs.Arg(0))})
		if err != nil {
			return err
		}
		items := view.Items
		if *last > 0 && len(items) > *last {
			items = items[len(items)-*last:]
		}
		fmt.Fprintf(out, "%s (%s, %s) %s\n", view.Session.Name, view.Session.Agent, adminSessionState(view.Session), view.Session.Title)
		for _, it := range items {
			if line := summarizeItem(it); line != "" {
				fmt.Fprintln(out, line)
			}
		}
		return nil

	case "prompts":
		if len(subArgs) > 0 {
			return errors.New("usage: molchuan-node admin [--root DIR] prompts")
		}
		list, err := sessions.ListSessions(ctx, &nodev1.ListSessionsRequest{})
		if err != nil {
			return err
		}
		var rows []string
		for _, s := range list.Sessions {
			view, err := sessions.GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: s.Name})
			if err != nil {
				return err
			}
			for _, it := range view.Items {
				if p := it.GetPrompt(); p.GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
					rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s", s.Name, it.Id, p.Title, formatPromptOptions(p.Options)))
				}
			}
		}
		if len(rows) == 0 {
			fmt.Fprintln(out, "没有等待处理的请求")
			return nil
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "会话\t条目 ID\t标题\t选项")
		for _, r := range rows {
			fmt.Fprintln(tw, r)
		}
		return tw.Flush()

	case "answer":
		afs := flag.NewFlagSet("admin answer", flag.ContinueOnError)
		afs.SetOutput(io.Discard)
		option := afs.String("option", "", "prompt option id (defaults to allow/submit)")
		text := afs.String("text", "", "optional answer text")
		if err := afs.Parse(subArgs); err != nil || afs.NArg() != 2 {
			return errors.New("usage: molchuan-node admin [--root DIR] answer [--option ID] [--text T] <session> <item>")
		}
		name, itemID := normalizeAdminSession(afs.Arg(0)), afs.Arg(1)
		if _, err := sessions.AnswerPrompt(ctx, &nodev1.AnswerPromptRequest{
			Session: name,
			Item:    itemID,
			Option:  *option,
			Text:    *text,
		}); err != nil {
			return err
		}
		fmt.Fprintf(out, "已回答 %s %s\n", name, itemID)
		return nil

	case "send":
		sfs := flag.NewFlagSet("admin send", flag.ContinueOnError)
		sfs.SetOutput(io.Discard)
		text := sfs.String("text", "", "message text")
		if err := sfs.Parse(subArgs); err != nil || sfs.NArg() != 1 || strings.TrimSpace(*text) == "" {
			return errors.New("usage: molchuan-node admin [--root DIR] send --text T <session>")
		}
		name := normalizeAdminSession(sfs.Arg(0))
		res, err := sessions.SendMessage(ctx, &nodev1.SendMessageRequest{Session: name, Text: *text})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "已发送到 %s (turn %d)\n", name, res.TurnSeq)
		return nil

	case "cancel":
		if len(subArgs) != 1 {
			return errors.New("usage: molchuan-node admin [--root DIR] cancel <session>")
		}
		name := normalizeAdminSession(subArgs[0])
		if _, err := sessions.Interrupt(ctx, &nodev1.InterruptRequest{Session: name}); err != nil {
			return err
		}
		fmt.Fprintf(out, "已取消 %s 的当前轮次\n", name)
		return nil

	default:
		return fmt.Errorf("未知的 admin 子命令 %q\n%s", sub, adminUsage)
	}
}

func dialOwnerClient(layout Layout) (*connect.Client, func(), error) {
	conn, err := dial(layout)
	if err != nil {
		return nil, nil, fmt.Errorf("节点守护进程未运行（无法连接 %s）: %w", layout.Socket(), err)
	}
	cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(conn)
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	client := connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: cc}, "http://node"))
	cleanup := func() {
		cc.Close()
		conn.Close()
	}
	return client, cleanup, nil
}

func normalizeAdminSession(s string) string {
	if strings.HasPrefix(s, "sessions/") {
		return s
	}
	return "sessions/" + s
}

func adminSessionState(s *nodev1.Session) string {
	if s.Attention {
		return "等待输入"
	}
	switch s.State {
	case nodev1.SessionState_SESSION_STATE_RUNNING:
		return "运行中"
	case nodev1.SessionState_SESSION_STATE_IDLE:
		return "空闲"
	case nodev1.SessionState_SESSION_STATE_FAILED:
		return "失败"
	default:
		return s.State.String()
	}
}

func formatPromptOptions(opts []*nodev1.PromptOption) string {
	parts := make([]string, 0, len(opts))
	for _, o := range opts {
		if o.Label != "" {
			parts = append(parts, fmt.Sprintf("%s(%s)", o.Id, o.Label))
		} else {
			parts = append(parts, o.Id)
		}
	}
	return strings.Join(parts, ", ")
}

func summarizeItem(it *nodev1.Item) string {
	switch b := it.Body.(type) {
	case *nodev1.Item_User:
		return "[用户] " + singleLine(b.User.Text, 120)
	case *nodev1.Item_Text:
		return "[助手] " + singleLine(b.Text.Text, 120)
	case *nodev1.Item_Reasoning:
		return "[思考] " + singleLine(b.Reasoning.Text, 120)
	case *nodev1.Item_Tool:
		name := b.Tool.Title
		if name == "" {
			name = b.Tool.Name
		}
		return fmt.Sprintf("[工具 %s] %s (%s)", it.Id, singleLine(name, 100), b.Tool.Status.String())
	case *nodev1.Item_Prompt:
		state := "待处理"
		switch b.Prompt.State {
		case nodev1.PromptState_PROMPT_STATE_ANSWERED:
			state = "已回答"
		case nodev1.PromptState_PROMPT_STATE_CANCELED:
			state = "已取消"
		}
		return fmt.Sprintf("[%s %s] %s [%s]", state, it.Id, singleLine(b.Prompt.Title, 100), formatPromptOptions(b.Prompt.Options))
	case *nodev1.Item_Notice:
		return "[通知] " + singleLine(b.Notice.Text, 120)
	case *nodev1.Item_TurnEnd:
		return "[轮次结束]"
	case *nodev1.Item_Todos:
		return fmt.Sprintf("[待办] %d 项", len(b.Todos.Todos))
	case *nodev1.Item_Discussion:
		return fmt.Sprintf("[讨论 %s] %s", b.Discussion.ParticipantName, singleLine(b.Discussion.Text, 120))
	default:
		return ""
	}
}

func singleLine(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", " "), "\n", " "))
	r := []rune(s)
	if len(r) > maxRunes {
		return string(r[:maxRunes]) + "…"
	}
	return s
}
