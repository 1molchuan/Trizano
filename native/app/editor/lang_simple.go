package editor

// Tokenizers of formats a line says all of: dotenv, systemd units, ssh
// configs and CODEOWNERS. The kinds are those whose colors Shiki's grammars
// of them give in the web's themes: keys of a unit are tags (green), the
// names of sections types (purple in light, orange in dark), assignments operators, values
// constants when they are booleans, numbers or words a unit takes.

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// spans collects the tokens of a line: each covers the line up to its end,
// and neighbors of one kind are one token.
type spans struct {
	toks []editor.Token
	base int // where the line's tokens start in toks
	at   int // how far the line is covered
}

func newSpans(toks []editor.Token) *spans { return &spans{toks: toks, base: len(toks)} }

// to covers the line up to end in kind.
func (s *spans) to(end int, kind editor.TokenKind) {
	if end <= s.at {
		return
	}
	if n := len(s.toks); n > s.base && s.toks[n-1].Kind == kind {
		s.toks[n-1].End = end
	} else {
		s.toks = append(s.toks, editor.Token{End: end, Kind: kind})
	}
	s.at = end
}

// span covers [start, end) in kind, the line before it that nothing covers
// in plain text.
func (s *spans) span(start, end int, kind editor.TokenKind) {
	s.to(start, editor.TokenText)
	s.to(end, kind)
}

// lineTokenizer is a tokenizer of formats whose lines do not go on.
type lineTokenizer func(line string, s *spans)

func (f lineTokenizer) Tokenize(line string, _ uint64, toks []editor.Token) ([]editor.Token, uint64) {
	s := newSpans(toks)
	f(line, s)
	s.to(len(line), editor.TokenText)
	return s.toks, 0
}

// skipSpace is the index of the first byte of line from i that is not a space
// or a tab.
func skipSpace(line string, i int) int {
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

// wordEnd is the end of the run of bytes of line from i that stop is false of.
func wordEnd(line string, i int, stop func(byte) bool) int {
	for i < len(line) && !stop(line[i]) {
		i++
	}
	return i
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' }

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// quoted are the pairs of quotes a language closes as they are typed.
func quoted(quotes ...string) []editor.BracketPair {
	var out []editor.BracketPair
	for _, q := range quotes {
		out = append(out, editor.BracketPair{Open: q, Close: q, NotIn: []editor.TokenKind{editor.TokenString, editor.TokenComment}})
	}
	return out
}

// strOpts are what a string has inside it besides text: backslash escapes
// and ${NAME} interpolations.
type strOpts struct{ escapes, interp bool }

// quotedString covers the string of line that starts at i, with the quote
// line[i], as a string, its escapes and interpolations apart as opts say; it
// returns the end, which is the line's when the string is not closed.
func quotedString(s *spans, line string, i int, opts strOpts) int {
	q := line[i]
	j := i + 1
	for j < len(line) && line[j] != q {
		switch {
		case opts.escapes && line[j] == '\\' && j+1 < len(line):
			s.span(i, j, editor.TokenString)
			s.span(j, j+2, editor.TokenEscape)
			j += 2
			i = j
		case opts.interp && strings.HasPrefix(line[j:], "${") && strings.IndexByte(line[j:], '}') >= 0:
			s.span(i, j, editor.TokenString)
			j = interpolation(s, line, j)
			i = j
		default:
			j++
		}
	}
	j = min(j+1, len(line))
	s.span(i, j, editor.TokenString)
	return j
}

// interpolation covers the ${NAME} of line at i as the web's dotenv does: the
// braces as operators, the name a variable; it returns the end. The brace
// must close on the line.
func interpolation(s *spans, line string, i int) int {
	end := i + strings.IndexByte(line[i:], '}')
	s.span(i, i+2, editor.TokenOperator)
	s.span(i+2, end, editor.TokenVariable)
	s.span(end, end+1, editor.TokenOperator)
	return end + 1
}

// ---- dotenv ----

func dotenvLanguage() *editor.Language {
	return &editor.Language{Name: "Dotenv", LineComment: "#", AutoClose: quoted("\"", "'"), TabSize: 2,
		Tokenizer: lineTokenizer(dotenvLine)}
}

var dotenvNumber = regexp.MustCompile(`^[-+]?[0-9](?:[0-9_]*[0-9])?(?:\.[0-9](?:[0-9_]*[0-9])?)?$`)

func dotenvLine(line string, s *spans) {
	i := skipSpace(line, 0)
	if strings.HasPrefix(line[i:], "#") {
		s.to(len(line), editor.TokenComment)
		return
	}
	if strings.HasPrefix(line[i:], "export") && i+6 < len(line) && isSpace(line[i+6]) {
		s.span(i, i+6, editor.TokenKeyword)
		i = skipSpace(line, i+6)
	}
	eq := strings.IndexByte(line[i:], '=')
	if eq < 0 {
		return
	}
	eq += i
	s.span(i, len(strings.TrimRight(line[:eq], " \t")), editor.TokenVariable)
	s.span(eq, eq+1, editor.TokenOperator)
	i = skipSpace(line, eq+1)
	switch {
	case i == len(line):
	case line[i] == '"':
		i = quotedString(s, line, i, strOpts{escapes: true, interp: true})
	case line[i] == '\'':
		i = quotedString(s, line, i, strOpts{})
	default:
		end := len(line)
		if c := strings.Index(line[i:], " #"); c >= 0 {
			end = i + c
		}
		if dotenvNumber.MatchString(strings.TrimSpace(line[i:end])) {
			s.span(i, len(strings.TrimRight(line[:end], " \t")), editor.TokenNumber)
		} else {
			unquoted(s, line, i, end)
		}
		i = end
	}
	if j := skipSpace(line, i); strings.HasPrefix(line[j:], "#") {
		s.span(j, len(line), editor.TokenComment)
	}
}

// unquoted covers a value of line[from:to] that is not quoted: plain text with
// its ${NAME}s.
func unquoted(s *spans, line string, from, to int) {
	for i := from; i < to; {
		open := strings.Index(line[i:to], "${")
		if open < 0 || !strings.Contains(line[i+open:to], "}") {
			break
		}
		i = interpolation(s, line, i+open)
	}
	s.to(to, editor.TokenText)
}

// ---- systemd ----

func systemdLanguage() *editor.Language {
	return &editor.Language{Name: "Systemd", LineComment: "#", AutoClose: quoted("\"", "'"), TabSize: 2,
		Tokenizer: systemdTokenizer{}}
}

// systemdContinued is the state of a line that goes on a value whose last
// line ended in a backslash.
const systemdContinued = 1

type systemdTokenizer struct{}

var (
	systemdNumber = regexp.MustCompile(`^\d+(?:\.\d+)?(?:[a-zA-Z]{1,12})?$`)
	// systemdWords are the words that are constants as values: booleans, and
	// the options of Type= and Restart=.
	systemdWords = words("true false on off yes no simple exec forking oneshot dbus notify notify-reload idle " +
		"on-success on-failure on-abnormal on-watchdog on-abort always minutely hourly daily monthly weekly quarterly semiannually yearly")
)

// words is a set of the words of a list.
func words(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}

func (systemdTokenizer) Tokenize(line string, state uint64, toks []editor.Token) ([]editor.Token, uint64) {
	s := newSpans(toks)
	i := skipSpace(line, 0)
	continued := state == systemdContinued
	switch {
	case continued:
		systemdValue(s, line, i, false, false)
	case i < len(line) && (line[i] == '#' || line[i] == ';'):
		s.to(len(line), editor.TokenComment)
	case i < len(line) && line[i] == '[':
		s.span(i, min(strings.IndexByte(line[i:], ']')+i+1, len(line)), editor.TokenType)
	default:
		end := wordEnd(line, i, func(b byte) bool { return !(isWordByte(b) || b == '-' || b == '.') })
		eq := skipSpace(line, end)
		if end == i || eq == len(line) || line[eq] != '=' {
			break
		}
		continued = true
		key := line[i:end]
		s.span(i, end, editor.TokenTag)
		s.span(eq, eq+1, editor.TokenOperator)
		systemdValue(s, line, skipSpace(line, eq+1), strings.HasPrefix(key, "Exec"), key == "Environment")
	}
	s.to(len(line), editor.TokenText)
	if continued && strings.HasSuffix(line, "\\") {
		return s.toks, systemdContinued
	}
	return s.toks, 0
}

// systemdValue covers a value from i: quoted strings, $VARIABLES and %specifiers,
// words that are constants or numbers, the prefix of an Exec command, and the
// NAME= of an Environment's assignments.
func systemdValue(s *spans, line string, i int, exec, env bool) {
	if exec {
		if j := wordEnd(line, i, func(b byte) bool { return !strings.ContainsRune("-:@+!", rune(b)) }); j > i {
			s.span(i, j, editor.TokenOperator)
			i = j
		}
	}
	for i < len(line) {
		switch c := line[i]; {
		case isSpace(c):
			i++
		case c == '"' || c == '\'':
			i = quotedString(s, line, i, strOpts{escapes: true})
		case c == '$':
			j := i + 1
			if j < len(line) && line[j] == '{' {
				j = min(strings.IndexByte(line[j:], '}')+j+1, len(line))
			} else {
				j = wordEnd(line, j, func(b byte) bool { return !isWordByte(b) })
			}
			s.span(i, j, editor.TokenVariable)
			i = j
		case c == '%' && i+1 < len(line):
			s.span(i, i+2, editor.TokenConstant)
			i += 2
		default:
			j := wordEnd(line, i, func(b byte) bool { return isSpace(b) || b == '"' || b == '\'' || b == '$' || b == '%' })
			word := line[i:j]
			if at := strings.IndexByte(word, '='); env && at > 0 {
				s.span(i, i+at, editor.TokenVariable)
				s.span(i+at, i+at+1, editor.TokenOperator)
				i += at + 1
				continue
			}
			switch {
			case systemdNumber.MatchString(word):
				s.span(i, j, editor.TokenNumber)
			case systemdWords[word], strings.HasPrefix(word, "CAP_"):
				s.span(i, j, editor.TokenConstant)
			}
			i = j
		}
	}
}

// ---- ssh config ----

func sshConfigLanguage() *editor.Language {
	return &editor.Language{Name: "SSH Config", LineComment: "#", AutoClose: quoted("\"", "'"), TabSize: 2,
		Tokenizer: lineTokenizer(sshConfigLine)}
}

// sshOptions are the options of ssh_config and sshd_config, in lower case:
// ssh takes them in any case.
var sshOptions = words(`acceptenv addkeystoagent addressfamily allowagentforwarding allowgroups allowstreamlocalforwarding
allowtcpforwarding allowusers authenticationmethods authorizedkeyscommand authorizedkeyscommanduser authorizedkeysfile
authorizedprincipalscommand authorizedprincipalsfile banner batchmode bindaddress bindinterface canonicaldomains
canonicalizefallbacklocal canonicalizehostname canonicalizemaxdots canonicalizepermittedcnames casignaturealgorithms
certificatefile channeltimeout checkhostip chrootdirectory cipher ciphers clearallforwardings clientalivecountmax
clientaliveinterval compression connecttimeout connectionattempts controlmaster controlpath controlpersist
denygroups denyusers disableforwarding dynamicforward enablesshkeysign escapechar exitonforwardfailure exposeauthinfo
fingerprinthash forcecommand forwardagent forwardx11 forwardx11timeout forwardx11trusted gatewayports
globalknownhostsfile gssapiauthentication gssapidelegatecredentials hashknownhosts host hostbasedacceptedalgorithms
hostbasedauthentication hostbasedkeytypes hostcertificate hostkey hostkeyagent hostkeyalgorithms hostkeyalias hostname
identitiesonly identityagent identityfile ignoreunknown include ipqos kbdinteractiveauthentication kbdinteractivedevices
kerberosauthentication kexalgorithms listenaddress localcommand localforward logingracetime loglevel macs match
maxauthtries maxsessions maxstartups nohostauthenticationforlocalhost numberofpasswordprompts passwordauthentication
permitemptypasswords permitlisten permitlocalcommand permitopen permitrootlogin permittty permittunnel permituserenvironment
permituserrc pidfile port preferredauthentications printlastlog printmotd protocol proxycommand proxyjump proxyusefdpass
pubkeyacceptedalgorithms pubkeyacceptedkeytypes pubkeyauthentication rdomain rekeylimit remotecommand remoteforward
requesttty revokedhostkeys sendenv serveralivecountmax serveraliveinterval setenv streamlocalbindmask streamlocalbindunlink
stricthostkeychecking strictmodes subsystem syslogfacility tcpkeepalive tunnel tunneldevice updatehostkeys usekeychain
usepam user userknownhostsfile verifyhostkeydns versionaddendum visualhostkey x11displayoffset x11forwarding x11uselocalhost
xauthlocation`)

var sshIP = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,3}){3}$`)

func sshConfigLine(line string, s *spans) {
	i := skipSpace(line, 0)
	if strings.HasPrefix(line[i:], "#") || strings.HasPrefix(line[i:], "//") {
		s.span(i, len(line), editor.TokenComment)
		return
	}
	// Host's patterns are the name of a section.
	if strings.HasPrefix(line[i:], "Host") && i+4 < len(line) && isSpace(line[i+4]) {
		s.span(i, i+4, editor.TokenKeyword)
		s.span(skipSpace(line, i+4), len(line), editor.TokenType)
		return
	}
	for i < len(line) {
		if line[i] == '#' {
			s.span(i, len(line), editor.TokenComment)
			return
		}
		if !isWordByte(line[i]) {
			i++
			continue
		}
		j := wordEnd(line, i, func(b byte) bool { return !(isWordByte(b) || b == '.') })
		word := line[i:j]
		switch {
		case sshOptions[strings.ToLower(word)]:
			s.span(i, j, editor.TokenKeyword)
		case sshIP.MatchString(word), strings.Trim(word, "0123456789") == "":
			s.span(i, j, editor.TokenNumber)
		case word == "yes" || word == "no", word == strings.ToUpper(word) && strings.Trim(word, "_ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "":
			s.span(i, j, editor.TokenConstant)
		}
		i = j
	}
}

// ---- CODEOWNERS ----

func codeownersLanguage() *editor.Language {
	return &editor.Language{Name: "CODEOWNERS", LineComment: "#", TabSize: 2, Tokenizer: lineTokenizer(codeownersLine)}
}

func codeownersLine(line string, s *spans) {
	i := skipSpace(line, 0)
	if strings.HasPrefix(line[i:], "#") {
		s.span(i, len(line), editor.TokenComment)
		return
	}
	for _, owner := range ownerRe.FindAllStringIndex(line, -1) {
		s.span(owner[0], owner[1], editor.TokenKeyword)
	}
}

// ownerRe is an owner: a word with an @ in it, as @team or me@example.com.
var ownerRe = regexp.MustCompile(`\S*@\S+`)
