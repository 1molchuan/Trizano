// Package shellro provides a conservative read-only checker for shell commands.
//
// Threat model: prevent a cooperative coding agent in read-only mode from
// accidentally mutating workspace/system state or hanging indefinitely.
// It is not an OS sandbox against a hostile process.
package shellro

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// IsReadOnly reports whether cmd is a conservative read-only shell command.
func IsReadOnly(cmd string) bool {
	segments, ok := lexSegments(cmd)
	if !ok || len(segments) == 0 {
		return false
	}
	for _, seg := range segments {
		if !checkSegment(seg) {
			return false
		}
	}
	return true
}

type token struct {
	text      string
	envAssign bool // true if unquoted valid NAME=... assignment
	envName   string
}

func lexSegments(s string) ([][]token, bool) {
	var segments [][]token
	var seg []token
	var cur strings.Builder
	inTok := false
	hasQuoteOrEscape := false
	eqIdx := -1
	quoteBeforeEq := false

	flushTok := func() bool {
		if !inTok {
			return true
		}
		text := cur.String()
		if !hasQuoteOrEscape && (text == "{" || text == "}") {
			return false
		}
		tok := token{text: text}
		if eqIdx > 0 && !quoteBeforeEq && isValidEnvName(text[:eqIdx]) {
			tok.envAssign = true
			tok.envName = text[:eqIdx]
		}
		seg = append(seg, tok)
		cur.Reset()
		inTok = false
		hasQuoteOrEscape = false
		eqIdx = -1
		quoteBeforeEq = false
		return true
	}

	flushSeg := func() bool {
		if !flushTok() || len(seg) == 0 {
			return false
		}
		segments = append(segments, seg)
		seg = nil
		return true
	}

	n := len(s)
	for i := 0; i < n; {
		c := s[i]

		// Special allowed full-token stderr redirections at token start.
		if !inTok {
			if matchFullToken(s, i, "2>/dev/null") {
				i += len("2>/dev/null")
				continue
			}
			if matchFullToken(s, i, "2>&1") {
				i += len("2>&1")
				continue
			}
		}

		switch c {
		case ' ', '\t':
			if !flushTok() {
				return nil, false
			}
			i++
		case '\n', '\r':
			return nil, false
		case '|':
			if !flushSeg() {
				return nil, false
			}
			if i+1 < n && s[i+1] == '|' {
				i += 2
			} else {
				i++
			}
		case ';':
			if !flushSeg() {
				return nil, false
			}
			i++
		case '&':
			if i+1 < n && s[i+1] == '&' {
				if !flushSeg() {
					return nil, false
				}
				i += 2
			} else {
				return nil, false
			}
		case '<', '>', '`', '(', ')':
			return nil, false
		case '$':
			if i+1 < n && s[i+1] == '(' {
				return nil, false
			}
			inTok = true
			cur.WriteByte(c)
			i++
		case '\\':
			if i+1 >= n {
				return nil, false
			}
			nc := s[i+1]
			if nc == '\n' || nc == '\r' {
				return nil, false
			}
			inTok = true
			hasQuoteOrEscape = true
			if eqIdx < 0 {
				quoteBeforeEq = true
			}
			cur.WriteByte(nc)
			i += 2
		case '\'':
			inTok = true
			hasQuoteOrEscape = true
			if eqIdx < 0 {
				quoteBeforeEq = true
			}
			i++
			closed := false
			for i < n {
				if s[i] == '\'' {
					i++
					closed = true
					break
				}
				cur.WriteByte(s[i])
				i++
			}
			if !closed {
				return nil, false
			}
		case '"':
			inTok = true
			hasQuoteOrEscape = true
			if eqIdx < 0 {
				quoteBeforeEq = true
			}
			i++
			closed := false
			for i < n {
				ch := s[i]
				if ch == '"' {
					i++
					closed = true
					break
				}
				if ch == '\n' || ch == '\r' || ch == '`' {
					return nil, false
				}
				if ch == '$' && i+1 < n && s[i+1] == '(' {
					return nil, false
				}
				if ch == '\\' {
					if i+1 >= n {
						return nil, false
					}
					nc := s[i+1]
					if nc == '\n' || nc == '\r' {
						return nil, false
					}
					if nc == '"' || nc == '\\' || nc == '$' || nc == '`' {
						cur.WriteByte(nc)
					} else {
						cur.WriteByte('\\')
						cur.WriteByte(nc)
					}
					i += 2
					continue
				}
				cur.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, false
			}
		default:
			inTok = true
			if c == '=' && eqIdx < 0 {
				eqIdx = cur.Len()
				quoteBeforeEq = hasQuoteOrEscape
			}
			cur.WriteByte(c)
			i++
		}
	}

	if !flushSeg() {
		return nil, false
	}
	return segments, true
}

func matchFullToken(s string, i int, tok string) bool {
	if !strings.HasPrefix(s[i:], tok) {
		return false
	}
	end := i + len(tok)
	if end == len(s) {
		return true
	}
	switch s[end] {
	case ' ', '\t', '|', ';', '&':
		return true
	default:
		return false
	}
}

func isValidEnvName(name string) bool {
	if len(name) == 0 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func isForbiddenEnv(name string) bool {
	switch name {
	case "PATH", "IFS", "BASH_ENV", "ENV", "GIT_EXEC_PATH", "EDITOR", "VISUAL", "PAGER":
		return true
	}
	return strings.HasPrefix(name, "LD_") ||
		strings.HasPrefix(name, "DYLD_") ||
		strings.HasPrefix(name, "GIT_SSH") ||
		strings.HasPrefix(name, "GIT_CONFIG")
}

func checkSegment(seg []token) bool {
	i := 0
	for i < len(seg) && seg[i].envAssign {
		if isForbiddenEnv(seg[i].envName) {
			return false
		}
		i++
	}
	if i >= len(seg) {
		return false
	}

	prog := strings.ToLower(filepath.Base(seg[i].text))
	args := make([]string, len(seg)-i-1)
	for j := range args {
		args[j] = seg[i+1+j].text
	}

	if pureReadOnly[prog] {
		return true
	}

	switch prog {
	case "cd":
		return checkCD(args)
	case "tail":
		return !hasDisallowedFlags(args, "fF", []string{"--follow"}, []string{"--follow="})
	case "tree":
		return !hasDisallowedFlags(args, "o", []string{"--output"}, []string{"--output="})
	case "bat", "batcat":
		return !hasDisallowedFlags(args, "", []string{"--pager"}, []string{"--pager="})
	case "file":
		return !hasDisallowedFlags(args, "C", []string{"--compile"}, nil)
	case "rg", "ag":
		return !hasDisallowedFlags(args, "", []string{"--pre", "--pre-glob"}, []string{"--pre=", "--pre-glob="})
	case "find":
		return checkFind(args)
	case "fd", "fdfind":
		return !hasDisallowedFlags(args, "xX", []string{"--exec", "--exec-batch"}, []string{"--exec=", "--exec-batch="})
	case "sort":
		return !hasDisallowedFlags(args, "o", []string{"--output", "--compress-program"}, []string{"--output=", "--compress-program="})
	case "uniq":
		return checkUniq(args)
	case "sed":
		return checkSed(args)
	case "git":
		return checkGit(args)
	default:
		return false
	}
}

var pureReadOnly = map[string]bool{
	"ls":        true,
	"cat":       true,
	"head":      true,
	"wc":        true,
	"cut":       true,
	"nl":        true,
	"stat":      true,
	"du":        true,
	"df":        true,
	"pwd":       true,
	"echo":      true,
	"printf":    true,
	"which":     true,
	"jq":        true,
	"tr":        true,
	"comm":      true,
	"diff":      true,
	"paste":     true,
	"fold":      true,
	"column":    true,
	"rev":       true,
	"tac":       true,
	"basename":  true,
	"dirname":   true,
	"realpath":  true,
	"readlink":  true,
	"strings":   true,
	"hexdump":   true,
	"xxd":       true,
	"od":        true,
	"md5sum":    true,
	"sha256sum": true,
	"shasum":    true,
	"uname":     true,
	"id":        true,
	"whoami":    true,
	"true":      true,
	"false":     true,
	"test":      true,
	"[":         true,
	"grep":      true,
	"egrep":     true,
	"fgrep":     true,
}

func hasDisallowedFlags(args []string, shortSet string, longExact, longPrefixes []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if strings.HasPrefix(arg, "--") {
			for _, exact := range longExact {
				if arg == exact {
					return true
				}
			}
			for _, pfx := range longPrefixes {
				if strings.HasPrefix(arg, pfx) {
					return true
				}
			}
			continue
		}
		if len(arg) > 1 && arg[0] == '-' && shortSet != "" {
			for _, r := range arg[1:] {
				if strings.ContainsRune(shortSet, r) {
					return true
				}
			}
		}
	}
	return false
}

func checkCD(args []string) bool {
	positional := 0
	afterDD := false
	for _, arg := range args {
		if afterDD {
			positional++
			continue
		}
		if arg == "--" {
			afterDD = true
			continue
		}
		if arg == "-L" || arg == "-P" {
			continue
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			return false
		}
		positional++
	}
	return positional <= 1
}

func checkFind(args []string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-exec") ||
			strings.HasPrefix(arg, "-ok") ||
			strings.HasPrefix(arg, "-delete") ||
			strings.HasPrefix(arg, "-fprint") ||
			strings.HasPrefix(arg, "-fls") {
			return false
		}
	}
	return true
}

func checkUniq(args []string) bool {
	positional := 0
	afterDD := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDD {
			positional++
			continue
		}
		if arg == "--" {
			afterDD = true
			continue
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positional++
			continue
		}
		if strings.HasPrefix(arg, "--") {
			switch arg {
			case "--skip-fields", "--skip-chars", "--check-chars":
				i++ // consume option value
			}
			continue
		}
		// Short option cluster: if the last flag is f/s/w, it consumes the next arg.
		last := arg[len(arg)-1]
		if last == 'f' || last == 's' || last == 'w' {
			i++
		}
	}
	return positional <= 1
}

func checkSed(args []string) bool {
	quiet := false
	var scripts []string
	var positional []string
	afterDD := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDD {
			positional = append(positional, arg)
			continue
		}
		if arg == "--" {
			afterDD = true
			continue
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			switch {
			case arg == "--quiet" || arg == "--silent":
				quiet = true
			case arg == "--regexp-extended":
			case arg == "--expression":
				if i+1 >= len(args) {
					return false
				}
				i++
				scripts = append(scripts, args[i])
			case strings.HasPrefix(arg, "--expression="):
				scripts = append(scripts, strings.TrimPrefix(arg, "--expression="))
			default:
				return false
			}
			continue
		}
		// Short option cluster: only n, E, r, and trailing e (taking script).
		for j := 1; j < len(arg); j++ {
			switch arg[j] {
			case 'n':
				quiet = true
			case 'E', 'r':
			case 'e':
				if j+1 < len(arg) {
					scripts = append(scripts, arg[j+1:])
				} else {
					if i+1 >= len(args) {
						return false
					}
					i++
					scripts = append(scripts, args[i])
				}
				j = len(arg) // consumed rest of arg
			default:
				return false
			}
		}
	}

	if !quiet {
		return false
	}
	if len(scripts) == 0 {
		if len(positional) == 0 {
			return false
		}
		scripts = append(scripts, positional[0])
	}
	for _, sc := range scripts {
		if !isSedPureAddressPrint(sc) {
			return false
		}
	}
	return true
}

// isSedPureAddressPrint matches [addr [, addr]] p with optional whitespace.
func isSedPureAddressPrint(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) == 0 {
		return false
	}
	if s == "p" {
		return true
	}
	pos, ok := scanSedAddr(s, 0, false)
	if !ok {
		return false
	}
	pos = skipSpaces(s, pos)
	if pos < len(s) && s[pos] == ',' {
		pos = skipSpaces(s, pos+1)
		pos, ok = scanSedAddr(s, pos, true)
		if !ok {
			return false
		}
		pos = skipSpaces(s, pos)
	}
	return pos == len(s)-1 && s[pos] == 'p'
}

func skipSpaces(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t') {
		pos++
	}
	return pos
}

func scanSedAddr(s string, pos int, allowRel bool) (int, bool) {
	if pos >= len(s) {
		return pos, false
	}
	switch s[pos] {
	case '$':
		return pos + 1, true
	case '+':
		if !allowRel {
			return pos, false
		}
		pos++
		start := pos
		for pos < len(s) && s[pos] >= '0' && s[pos] <= '9' {
			pos++
		}
		return pos, pos > start
	case '/':
		pos++
		for pos < len(s) {
			if s[pos] == '\\' {
				if pos+1 >= len(s) {
					return pos, false
				}
				pos += 2
				continue
			}
			if s[pos] == '/' {
				return pos + 1, true
			}
			pos++
		}
		return pos, false
	default:
		start := pos
		for pos < len(s) && s[pos] >= '0' && s[pos] <= '9' {
			pos++
		}
		return pos, pos > start
	}
}

var gitReadOnlySubcommands = map[string]bool{
	"status":       true,
	"blame":        true,
	"grep":         true,
	"ls-files":     true,
	"ls-tree":      true,
	"rev-parse":    true,
	"rev-list":     true,
	"cat-file":     true,
	"describe":     true,
	"shortlog":     true,
	"merge-base":   true,
	"name-rev":     true,
	"show-ref":     true,
	"for-each-ref": true,
}

func checkGit(args []string) bool {
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		arg := args[i]
		switch {
		case arg == "-C":
			if i+1 >= len(args) {
				return false
			}
			i += 2
		case strings.HasPrefix(arg, "-C") && len(arg) > 2:
			i++
		case arg == "--no-pager" || arg == "-P" || arg == "--literal-pathspecs" || arg == "--no-optional-locks":
			i++
		default:
			return false
		}
	}
	if i >= len(args) {
		return false
	}

	sub := args[i]
	subArgs := args[i+1:]

	if gitReadOnlySubcommands[sub] {
		return true
	}

	switch sub {
	case "log", "show", "diff":
		return !hasDisallowedFlags(subArgs, "", []string{"--output", "--ext-diff"}, []string{"--output="})
	case "branch":
		return checkGitBranch(subArgs)
	case "tag":
		return checkGitTag(subArgs)
	case "remote":
		return checkGitRemote(subArgs)
	case "stash":
		return len(subArgs) > 0 && (subArgs[0] == "list" || subArgs[0] == "show")
	default:
		return false
	}
}

func checkGitBranch(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			return false
		}
		if strings.HasPrefix(arg, "--") {
			switch {
			case arg == "--list" || arg == "--all" || arg == "--remotes" || arg == "--verbose" || arg == "--show-current":
			case arg == "--contains" || arg == "--no-contains" || arg == "--merged" || arg == "--no-merged":
				if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					i++
				}
			case strings.HasPrefix(arg, "--contains=") || strings.HasPrefix(arg, "--no-contains=") ||
				strings.HasPrefix(arg, "--merged=") || strings.HasPrefix(arg, "--no-merged="):
			default:
				return false
			}
			continue
		}
		if len(arg) == 1 {
			return false
		}
		for _, r := range arg[1:] {
			switch r {
			case 'l', 'a', 'r', 'v':
			default:
				return false
			}
		}
	}
	return true
}

func checkGitTag(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if args[0] != "-l" && args[0] != "--list" {
		return false
	}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "-") {
			return false
		}
	}
	return true
}

func checkGitRemote(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if len(args) == 1 && (args[0] == "-v" || args[0] == "--verbose") {
		return true
	}
	return args[0] == "show" || args[0] == "get-url"
}

// Summary describes, for an agent's prompt, which commands IsReadOnly accepts.
func Summary() string {
	cmds := slices.Sorted(maps.Keys(pureReadOnly))
	cmds = append(cmds, "cd", "tail", "tree", "bat", "file", "rg", "ag", "find", "fd", "sort", "uniq", "sed -n")
	git := append(slices.Sorted(maps.Keys(gitReadOnlySubcommands)), "log", "show", "diff", "branch", "tag", "remote", "stash list|show")
	return "可用的 shell 命令：" + strings.Join(cmds, " ") + "；git " + strings.Join(git, "/") +
		"。可以用 | && || ; 串联，可以用 2>/dev/null；不能用重定向 >、命令替换 $( ) 或反引号、子 shell ( )、写文件或改变状态的参数（如 sed -i、find -delete、sort -o）。"
}
