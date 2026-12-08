package composer

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// menuKind is which of the composer's menus a trigger opens.
type menuKind uint8

const (
	slashMenu    menuKind = iota + 1 // commands, at the start of the message
	mentionMenu                      // files (and a discussion's participants), after an @ starting a word
	delegateMenu                     // agents and sessions, after a # or ＃
)

// trigger is web/src/lib/composerTriggers.ts's Trigger, in runes of the
// raw text: start is the trigger character's, end where its word ends,
// which may be past the caret.
type trigger struct {
	kind       menuKind
	query      string
	start, end int
}

// jsSpace is what JavaScript's \s takes, which RE2's (ASCII) does not.
const jsSpace = `\t\n\v\f\r\p{Zs}\x{2028}\x{2029}\x{feff}`

var (
	slashRE    = regexp.MustCompile(`^/[^` + jsSpace + `]*$`)
	mentionRE  = regexp.MustCompile(`(?:^|[` + jsSpace + `])@([^` + jsSpace + `]*)$`)
	delegateRE = regexp.MustCompile(`(?:^|[^a-zA-Z0-9_/.:#＃\[])[#＃]([^` + jsSpace + `#＃\[\]()]*)$`)
)

func isJSSpace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// isCJKPunct is CJK_PUNCT: CJK punctuation and full-width forms end a word
// as a space does.
func isCJKPunct(r rune) bool { return r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef }

// wordEnd is where the word at the caret ends. A word that is not CJK by
// the caret stops where CJK text starts: typing #cl into the middle of a
// sentence leaves the rest of it alone.
func wordEnd(text []rune, caret int) int {
	cjkWord := caret > 0 && isCJK(text[caret-1])
	end := caret
	for _, r := range text[caret:] {
		if isJSSpace(r) || isCJKPunct(r) || !cjkWord && isCJK(r) {
			break
		}
		end++
	}
	return end
}

// detectTrigger is the menu the caret is in, nil for none.
func detectTrigger(raw string, caret int) *trigger {
	text := []rune(raw)
	before := string(text[:caret])
	end := wordEnd(text, caret)
	if slashRE.MatchString(before) {
		return &trigger{slashMenu, string(text[1:caret]), 0, end}
	}
	if m := mentionRE.FindStringSubmatch(before); m != nil {
		return &trigger{mentionMenu, m[1], caret - utf8.RuneCountInString(m[1]) - 1, end}
	}
	if m := delegateRE.FindStringSubmatch(before); m != nil {
		return &trigger{delegateMenu, m[1], caret - utf8.RuneCountInString(m[1]) - 1, end}
	}
	return nil
}

// completionSpan is applyCompletion as the runes of the raw text that
// insert replaces: the trigger's word, and the space after it when insert
// ends with one, so that it is not doubled.
func completionSpan(raw string, t *trigger, insert string) (start, end int) {
	if rest := []rune(raw)[t.end:]; strings.HasSuffix(insert, " ") && len(rest) > 0 && rest[0] == ' ' {
		return t.start, t.end + 1
	}
	return t.start, t.end
}

// applyCompletion puts insert in place of the trigger's word, and returns
// the text and the caret after the insert.
func applyCompletion(raw string, t *trigger, insert string) (string, int) {
	a, z := completionSpan(raw, t, insert)
	r := []rune(raw)
	return string(r[:a]) + insert + string(r[z:]), a + utf8.RuneCountInString(insert)
}

// rankCommands is the commands whose name or alias starts with the query
// first, then those containing it, each in the agent's order.
func rankCommands(commands []*nodev1.SlashCommand, query string) []*nodev1.SlashCommand {
	q := strings.ToLower(query)
	names := func(c *nodev1.SlashCommand) []string {
		out := []string{strings.ToLower(c.GetName())}
		for _, a := range c.GetAliases() {
			out = append(out, strings.ToLower(a))
		}
		return out
	}
	var starts, contains []*nodev1.SlashCommand
	for _, c := range commands {
		switch n := names(c); {
		case slices.ContainsFunc(n, func(s string) bool { return strings.HasPrefix(s, q) }):
			starts = append(starts, c)
		case slices.ContainsFunc(n, func(s string) bool { return strings.Contains(s, q) }):
			contains = append(contains, c)
		}
	}
	return append(starts, contains...)
}

// charPositions turns the UTF-8 byte offsets a node reports of a match
// into the indices of the path's runes.
func charPositions(path string, bytes []int32) map[int]bool {
	out := map[int]bool{}
	i := 0
	for b := range path {
		if slices.Contains(bytes, int32(b)) {
			out[i] = true
		}
		i++
	}
	return out
}

// mergeSkillCommands adds the workspace's SKILL.md skills to an agent's
// commands, those of a name or alias it has left out.
func mergeSkillCommands(commands []*nodev1.SlashCommand, skills []*nodev1.Skill) []*nodev1.SlashCommand {
	seen := map[string]bool{}
	for _, c := range commands {
		seen[strings.ToLower(c.GetName())] = true
		for _, a := range c.GetAliases() {
			seen[strings.ToLower(a)] = true
		}
	}
	out := commands
	for _, sk := range skills {
		k := strings.ToLower(sk.GetName())
		if seen[k] {
			continue
		}
		seen[k] = true
		tag := "[全局 Skill]"
		if sk.GetSource() == "workspace" {
			tag = "[工作区 Skill]"
		}
		desc := tag
		if sk.GetDescription() != "" {
			desc = tag + " " + sk.GetDescription()
		}
		out = append(slices.Clip(out), &nodev1.SlashCommand{Name: sk.GetName(), Description: desc, ArgumentHint: sk.GetArgumentHint()})
	}
	return out
}
