package term

import (
	"reflect"
	"testing"
)

// replayFilter.test.ts: matches terminal query responses emitted by
// xterm.js.
func TestResponses(t *testing.T) {
	for _, seq := range []string{
		"\x1b[?1;2c",                       // DA1
		"\x1b[>0;276;0c",                   // DA2
		"\x1b[12;34R",                      // CPR
		"\x1b[?12;34R",                     // DECXCPR
		"\x1b[0n",                          // DSR status
		"\x1b[?2004;2$y",                   // DECRQM
		"\x1b[4;1$y",                       // ANSI DECRQM
		"\x1b[?0u",                         // Kitty keyboard query
		"\x1b[8;40;120t",                   // window size report
		"\x1b]10;rgb:ffff/ffff/ffff\x07",   // OSC 10 foreground
		"\x1b]11;rgb:1414/1515/1818\x1b\\", // OSC 11 background with ST
		"\x1b]4;1;rgb:cc/00/00\x07",        // OSC 4 palette color
		"\x1bP>|xterm.js(6.0.0)\x1b\\",     // XTVERSION
		"\x1bP!|00000000\x1b\\",            // DA3
		"\x1b[?1;2c\x1b[>0;276;0c",         // concatenated responses
	} {
		if !IsTerminalResponse([]byte(seq)) {
			t.Errorf("%q is not taken for a response", seq)
		}
	}
}

// replayFilter.test.ts: lets user input, control keys, navigation keys, and
// pastes through.
func TestInputPasses(t *testing.T) {
	for _, in := range []string{
		"", "a", "ls -la\r",
		"\x03",                        // Ctrl+C
		"\x1b",                        // Escape
		"\x1b[A",                      // up
		"\x1b[1;5C",                   // Ctrl+Right
		"\x1b[5~",                     // PageUp
		"\x1bOP",                      // F1
		"\x1b[200~echo hi\n\x1b[201~", // bracketed paste
		"0;276;0c",                    // plain text without ESC
		"\x1b[>0;276;0c ls",           // trailing real input
	} {
		if IsTerminalResponse([]byte(in)) {
			t.Errorf("%q is taken for a response", in)
		}
	}
}

// insert.test.ts.
func TestPlanInsert(t *testing.T) {
	refused := Insert{Refuse, "该终端未开启括号粘贴，多行命令无法安全插入"}
	for _, c := range []struct {
		text      string
		bracketed bool
		want      Insert
	}{
		// uses bracketed paste when DECSET 2004 is active
		{"echo a\necho b", true, Insert{Paste, "echo a\necho b"}},
		{"git status", true, Insert{Paste, "git status"}},
		// sends single-line text without trailing newlines when bracketed paste is off
		{"git status\r\n", false, Insert{Send, "git status"}},
		{"git status\n", false, Insert{Send, "git status"}},
		{"git status", false, Insert{Send, "git status"}},
		// refuses multi-line text when bracketed paste is off
		{"echo a\necho b", false, refused},
		{"echo a\r\necho b", false, refused},
	} {
		if got := PlanInsert(c.text, c.bracketed); got != c.want {
			t.Errorf("PlanInsert(%q, %v) = %+v, want %+v", c.text, c.bracketed, got, c.want)
		}
	}
}

// cells lays text out as a terminal does: CJK takes two cells, the second
// empty.
func cells(text string) []Cell {
	var out []Cell
	for _, r := range text {
		if r >= 0x3000 && r <= 0x9fff || r >= 0xff00 && r <= 0xffef {
			out = append(out, Cell{string(r), 2}, Cell{"", 0})
		} else {
			out = append(out, Cell{string(r), 1})
		}
	}
	return out
}

// pathLinks.test.ts.
func TestPathLinks(t *testing.T) {
	for _, c := range []struct {
		name string
		line []Cell
		want []PathLink
	}{
		{"finds a path with its line", cells("error at src/app.ts:12:3 here"),
			[]PathLink{{Text: "src/app.ts:12:3", Path: "src/app.ts", Line: 12, Start: 10, End: 24}}},
		{"finds Windows paths, with either slash", cells(`at C:\Users\me\app\main.go:7 and D:/src/a.ts`), []PathLink{
			{Text: `C:\Users\me\app\main.go:7`, Path: `C:\Users\me\app\main.go`, Line: 7, Start: 4, End: 28},
			{Text: "D:/src/a.ts", Path: "D:/src/a.ts", Start: 34, End: 44},
		}},
		// "错误：" is three wide characters, six columns.
		{"counts a wide character before the path as two columns", cells("错误：src/main.go:7"),
			[]PathLink{{Text: "src/main.go:7", Path: "src/main.go", Line: 7, Start: 7, End: 19}}},
		// "a/b.ts" 6 columns, " " 1, "和" 2, " " 1: c/d.ts starts at column 11.
		{"places each path of a line mixing wide and narrow text", cells("a/b.ts 和 c/d.ts:3"), []PathLink{
			{Text: "a/b.ts", Path: "a/b.ts", Start: 1, End: 6},
			{Text: "c/d.ts:3", Path: "c/d.ts", Line: 3, Start: 11, End: 18},
		}},
		{"reads empty cells as spaces", append([]Cell{{"", 1}}, cells("/etc/hosts")...),
			[]PathLink{{Text: "/etc/hosts", Path: "/etc/hosts", Start: 2, End: 11}}},
	} {
		if got := PathLinks(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
