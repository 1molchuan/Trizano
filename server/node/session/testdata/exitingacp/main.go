// Command exitingacp is an ACP agent that exits in the middle of a turn. The
// session tests run it for what a session makes of that.
//
//	EXITINGACP_ON=prompt  exits with a reason on stderr when prompted
//	EXITINGACP_ON=cancel  holds the prompt and exits when the turn is canceled
//
// It appends a line to the file EXITINGACP_PROMPTS names for each prompt.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
}

func respond(id json.RawMessage, result any) {
	line, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	fmt.Println(string(line))
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println("exitingacp 1.0")
		return
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<26)
	for in.Scan() {
		var m message
		json.Unmarshal(in.Bytes(), &m)
		switch {
		case m.Method == "initialize":
			respond(m.ID, map[string]any{"protocolVersion": 1, "agentCapabilities": map[string]any{}})
		case m.Method == "session/new":
			respond(m.ID, map[string]any{"sessionId": "s1"})
		case m.Method == "session/prompt":
			if os.Getenv("EXITINGACP_ON") == "prompt" {
				fmt.Fprintln(os.Stderr, "fatal: out of memory")
				os.Exit(3)
			}
			f, _ := os.OpenFile(os.Getenv("EXITINGACP_PROMPTS"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			f.WriteString("prompt\n")
			f.Close()
		case m.Method == "session/cancel":
			if os.Getenv("EXITINGACP_ON") == "cancel" {
				os.Exit(1)
			}
		case m.Method != "" && len(m.ID) > 0:
			respond(m.ID, map[string]any{})
		}
	}
}
