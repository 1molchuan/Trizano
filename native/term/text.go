package term

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// terminalResponse matches what an emulator answers queries with as it
// parses output (replayFilter.ts): DA1/DA2/DA3, XTVERSION and other DCS
// replies, DSR/CPR, DECRQM, OSC color reports, the Kitty keyboard mode and
// window size reports.
var terminalResponse = regexp.MustCompile(`^(?:` +
	`\x1b\[\?[\d;]*c|` +
	`\x1b\[>[\d;]*c|` +
	`\x1b\[\??[\d;]*[Rn]|` +
	`\x1b\[\??[\d;]*\$y|` +
	`\x1b\[\?\d+u|` +
	`\x1b\[[1-9](?:;\d+)*t|` +
	`\x1b\](?:4;\d+|1[01279]);rgb:[^\x07\x1b]*(?:\x07|\x1b\\)|` +
	`\x1bP[^\x1b\x07]*(?:\x1b\\|\x07)` +
	`)+$`)

// IsTerminalResponse reports whether p is nothing but answers to queries:
// what a snapshot's replay drops, letting what is typed and pasted through.
func IsTerminalResponse(p []byte) bool { return len(p) > 0 && terminalResponse.Match(p) }

// InsertKind is how text goes into a terminal without running it.
type InsertKind int

const (
	// Paste it: the shell takes a bracketed paste whole, newlines included.
	Paste InsertKind = iota
	// Send it as typed, without its trailing newlines.
	Send
	// Refuse it: lines sent one by one would run.
	Refuse
)

// Insert is how a text goes into a terminal, and the text to paste or send,
// or why not.
type Insert struct {
	Kind InsertKind
	Text string
}

// PlanInsert decides how text goes into a terminal without ever running it
// (insert.ts): pasted while bracketed paste is on; else one line sent
// without its trailing newlines; several lines refused.
func PlanInsert(text string, bracketed bool) Insert {
	if bracketed {
		return Insert{Paste, text}
	}
	stripped := strings.TrimRight(text, "\r\n")
	if strings.ContainsAny(stripped, "\r\n") {
		return Insert{Refuse, "该终端未开启括号粘贴，多行命令无法安全插入"}
	}
	return Insert{Send, stripped}
}

// Cell is a cell of a line of output: its characters, "" for an empty cell
// and for the right half of a wide one, and its width: 2 for a wide
// character, 0 for its right half, 1 otherwise.
type Cell struct {
	Chars string
	Width int
}

// PathLink is a path a line shows, maybe with its line, over the 1-based
// columns from Start to End.
type PathLink struct {
	Text, Path string
	// Line is 0 for none.
	Line       int
	Start, End int
}

// path matches a path, maybe with :line[:column]: src/app.ts:12,
// ./a/b, /etc/hosts, main.go:7, and on Windows C:\Users\me\a.go or
// C:/Users/me/a.go (pathLinks.ts). A file name with an extension and no
// slash is one only with a line, the second alternative, which RE2 says
// without pathLinks.ts's lookahead; what may not come before a path,
// which RE2 cannot look behind for, PathLinks checks.
var path = regexp.MustCompile(`(?:[A-Za-z]:[\\/][\w@.-]+(?:[\\/][\w@.-]+)*|(?:\.{1,2}/|/)?[\w@.-]+(?:/[\w@.-]+)+)(?::(\d+))?(?::\d+)?|[\w.-]+\.\w+:(\d+)(?::\d+)?`)

// PathLinks finds the paths of a line of output by the columns they take
// (pathLinks.ts), not in a URL: a wide character takes two columns.
func PathLinks(cells []Cell) []PathLink {
	var text strings.Builder
	// The first and last column of each byte of text's cell.
	var first, last []int
	for x, cell := range cells {
		if cell.Width == 0 {
			continue
		}
		chars := cell.Chars
		if chars == "" {
			chars = " "
		}
		for range len(chars) {
			first, last = append(first, x+1), append(last, x+cell.Width)
		}
		text.WriteString(chars)
	}
	s := text.String()
	var out []PathLink
	for at := 0; at < len(s); {
		m := path.FindStringSubmatchIndex(s[at:])
		if m == nil {
			break
		}
		start, end := at+m[0], at+m[1]
		if pathAfter(s[:start]) {
			// Where pathLinks.ts's lookbehind fails, its search goes on from
			// the next character.
			_, size := utf8.DecodeRuneInString(s[start:])
			at = start + size
			continue
		}
		link := s[start:end]
		pl := PathLink{Text: link, Path: trimLines(link), Start: first[start], End: last[end-1]}
		for _, g := range [][2]int{{m[2], m[3]}, {m[4], m[5]}} {
			if g[0] >= 0 {
				pl.Line, _ = strconv.Atoi(s[at+g[0] : at+g[1]])
			}
		}
		out = append(out, pl)
		at = end
	}
	return out
}

// pathAfter reports whether a path may not start after before: right after
// a word's character or one of :/.@~- (an empty before decodes to
// utf8.RuneError, which is none).
func pathAfter(before string) bool {
	r, _ := utf8.DecodeLastRuneInString(before)
	return r < utf8.RuneSelf && (r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune(":/.@~-", r))
}

// trimLines drops the :line and :column of a path.
func trimLines(link string) string {
	for {
		i := strings.LastIndexByte(link, ':')
		if i < 0 || i == len(link)-1 || strings.Trim(link[i+1:], "0123456789") != "" {
			return link
		}
		link = link[:i]
	}
}
