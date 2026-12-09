package editor

// Tokenizers of the texts git opens an editor on: a commit message and a
// rebase's todo list.

import (
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

func gitCommitLanguage() *editor.Language {
	return &editor.Language{Name: "Git Commit", LineComment: "#", TabSize: 2, Tokenizer: gitCommitTokenizer{}}
}

// The states of a commit message's lines: the first of the lines of a message
// is the subject, those after it the body, and those of the diff a commit -v
// adds at the end are the diff's, with its state above these bits.
const (
	gitSubject uint64 = iota
	gitBody
	gitDiff
	gitStateBits = 2
)

const (
	// gitSubjectLength is the length past which a subject is too long, as the
	// web's grammar warns of.
	gitSubjectLength = 50
)

type gitCommitTokenizer struct{}

// MyGo's tokenizers of what a message embeds: a diff, and the shell commands
// of a rebase's exec.
var (
	diffTokenizer  = sync.OnceValue(func() editor.Tokenizer { return editor.LanguageNamed("diff").Tokenizer })
	shellTokenizer = sync.OnceValue(func() editor.Tokenizer { return editor.LanguageNamed("sh").Tokenizer })
)

func (gitCommitTokenizer) Tokenize(line string, state uint64, toks []editor.Token) ([]editor.Token, uint64) {
	mode, inner := state&(1<<gitStateBits-1), state>>gitStateBits
	s := newSpans(toks)
	switch {
	case mode == gitDiff || strings.HasPrefix(line, "diff --git"):
		if mode != gitDiff {
			inner = 0
		}
		toks, inner = diffTokenizer().Tokenize(line, inner, toks)
		return toks, inner<<gitStateBits | gitDiff
	case strings.HasPrefix(line, "#"):
		if body, ok := strings.CutPrefix(line, "#\t"); ok {
			s.to(2, editor.TokenComment)
			switch colon := strings.IndexByte(body, ':'); {
			case strings.HasPrefix(body, "new file:"):
				s.to(len(line), editor.TokenInserted)
			case strings.HasPrefix(body, "modified:"), strings.HasPrefix(body, "renamed:"):
				s.to(len(line), editor.TokenType)
			case strings.HasPrefix(body, "deleted"):
				s.to(len(line), editor.TokenDeleted)
			case colon >= 0:
				s.to(2+colon, editor.TokenKeyword)
				s.to(len(line), editor.TokenText)
			}
		}
		s.to(len(line), editor.TokenComment)
		return s.toks, gitSubject
	}
	if mode == gitSubject {
		s.to(subjectEnd(line), editor.TokenText)
		s.to(len(line), editor.TokenInvalid)
	}
	s.to(len(line), editor.TokenText)
	return s.toks, gitBody
}

// subjectEnd is where a subject line gets too long: after its first
// gitSubjectLength characters.
func subjectEnd(line string) int {
	end := 0
	for range gitSubjectLength {
		if end == len(line) {
			break
		}
		_, size := utf8.DecodeRuneInString(line[end:])
		end += size
	}
	return end
}

func gitRebaseLanguage() *editor.Language {
	return &editor.Language{Name: "Git Rebase", LineComment: "#", TabSize: 2, Tokenizer: lineTokenizer(gitRebaseLine)}
}

var (
	// gitRebasePick is a command with a commit: its name, the commit's hash and
	// its subject.
	gitRebasePick = regexp.MustCompile(`^\s*(pick|p|reword|r|edit|e|squash|s|fixup|f|drop|d)\s+([0-9a-f]+)\s+(.*)$`)
	gitRebaseExec = regexp.MustCompile(`^\s*(exec|x)\s+(.*)$`)
	gitRebaseBare = regexp.MustCompile(`^\s*(b(?:reak)?)\s*$`)
)

func gitRebaseLine(line string, s *spans) {
	switch {
	case strings.HasPrefix(strings.TrimLeft(line, " \t"), "#"):
		s.to(len(line), editor.TokenComment)
	case gitRebasePick.MatchString(line):
		m := gitRebasePick.FindStringSubmatchIndex(line)
		s.span(m[2], m[3], editor.TokenConstant)
		s.span(m[4], m[5], editor.TokenConstant)
	case gitRebaseExec.MatchString(line):
		m := gitRebaseExec.FindStringSubmatchIndex(line)
		s.span(m[2], m[3], editor.TokenConstant)
		// The command is the shell's, whose tokens are those of the rest of the line.
		rest, _ := shellTokenizer().Tokenize(line[m[4]:], 0, nil)
		for _, t := range rest {
			s.to(m[4]+t.End, t.Kind)
		}
	case gitRebaseBare.MatchString(line):
		m := gitRebaseBare.FindStringSubmatchIndex(line)
		s.span(m[2], m[3], editor.TokenConstant)
	}
}
