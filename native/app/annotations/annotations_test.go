package annotations

// The cases of web/src/lib/annotations.test.ts, one for one.

import (
	"strings"
	"testing"
)

func TestFormatsASingleQuoteAndMultipleNumberedAnnotationsCleanly(t *testing.T) {
	if got := ForPrompt([]*Annotation{{ID: "1", ItemID: "m1", Quote: "line A\nline B"}}, "请解释这里"); got != "[引用]\n> line A\n> line B\n\n请解释这里" {
		t.Errorf("one: %q", got)
	}
	got := ForPrompt([]*Annotation{{ID: "1", ItemID: "m1", Quote: "foo()", Note: "改为异步"}, {ID: "2", ItemID: "m2", Quote: "bar()"}}, "")
	if got != "[引用 #1]\n> foo()\n批注：改为异步\n\n[引用 #2]\n> bar()" {
		t.Errorf("two: %q", got)
	}
}

func TestTruncatesLongMultiLineQuotesIntoCrispChipExcerpts(t *testing.T) {
	if got := Excerpt("hello\n   world", 20); got != "hello world" {
		t.Errorf("%q", got)
	}
	if got := Excerpt(strings.Repeat("a", 50), 10); got != "aaaaaaaaa…" {
		t.Errorf("%q", got)
	}
}

func TestFormatsFileLocationAnnotationsWithFencedCodeBlocks(t *testing.T) {
	got := ForPrompt([]*Annotation{{ID: "1", ItemID: "file:src/app.ts:10-12", Quote: "  const x = 1;\n  return x;\n", Location: &Location{Path: "src/app.ts", StartLine: 10, EndLine: 12}}}, "帮我重构这段")
	if got != "[引用] src/app.ts:L10-L12\n```\n  const x = 1;\n  return x;\n```\n\n帮我重构这段" {
		t.Errorf("one: %q", got)
	}
	got = ForPrompt([]*Annotation{
		{ID: "1", ItemID: "file:README.md:5-5", Quote: "```ts\nconst a = 1;\n```", Note: "更新示例", Location: &Location{Path: "README.md", StartLine: 5, EndLine: 5}},
		{ID: "2", ItemID: "m1", Quote: "keep this"},
	}, "")
	if got != "[引用 #1] README.md:L5\n````\n```ts\nconst a = 1;\n```\n````\n批注：更新示例\n\n[引用 #2]\n> keep this" {
		t.Errorf("two: %q", got)
	}
}
