package composer

// The cases of web/src/lib/composerTriggers.test.ts, delegationTokens.test.ts
// and web/src/state/drafts.test.ts, one for one.

import (
	"reflect"
	"slices"
	"testing"

	"github.com/1molchuan/trizano/native/app/store"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func trig(kind menuKind, query string, start, end int) *trigger {
	return &trigger{kind, query, start, end}
}

func checkTriggers(t *testing.T, cases []triggerCase) {
	t.Helper()
	for _, c := range cases {
		if got := detectTrigger(c.text, c.caret); !reflect.DeepEqual(got, c.want) {
			t.Errorf("detectTrigger(%q, %d) = %+v, want %+v", c.text, c.caret, got, c.want)
		}
	}
}

type triggerCase = struct {
	text  string
	caret int
	want  *trigger
}

func TestTriggerOffersCommandsOnlyAtTheStartOfTheMessage(t *testing.T) {
	checkTriggers(t, []triggerCase{
		{"/", 1, trig(slashMenu, "", 0, 1)},
		{"/comp", 5, trig(slashMenu, "comp", 0, 5)},
		{"看 /comp", 7, nil},
		{"/compact now", 12, nil},
		{"x\n/comp", 7, nil},
	})
}

func TestTriggerOffersFilesAfterAnAtThatStartsAWord(t *testing.T) {
	checkTriggers(t, []triggerCase{
		{"@", 1, trig(mentionMenu, "", 0, 1)},
		{"看看 @src/ma", 10, trig(mentionMenu, "src/ma", 3, 10)},
		{"第一行\n@ma", 7, trig(mentionMenu, "ma", 4, 7)},
		{"a@b.com", 7, nil},
		{"看看@src", 6, nil},
		{"@src 然后", 7, nil},
	})
}

func TestTriggerTakesChineseAroundAndInsideTheWord(t *testing.T) {
	checkTriggers(t, []triggerCase{{"改一下 @文档/说明 吧", 10, trig(mentionMenu, "文档/说明", 4, 10)}})
}

func TestTriggerReachesToTheEndOfTheWordWhenTheCaretIsInItsMiddle(t *testing.T) {
	checkTriggers(t, []triggerCase{
		{"看 @src/main.go 吧", 6, trig(mentionMenu, "src", 2, 14)},
		{"/compact", 3, trig(slashMenu, "co", 0, 8)},
	})
}

func TestTriggerOffersAgentsAndSessionsOnHashIncludingRightAfterCJK(t *testing.T) {
	checkTriggers(t, []triggerCase{
		{"#", 1, trig(delegateMenu, "", 0, 1)},
		{"请让＃agy", 6, trig(delegateMenu, "agy", 2, 6)},
		{"让#claude 检查", 8, trig(delegateMenu, "claude", 1, 8)},
		{"foo#bar", 7, nil},
		{"http://example.com#top", 22, nil},
	})
}

func TestTriggerStopsTheWordAtTheChineseAfterIt(t *testing.T) {
	tr := detectTrigger("让#cl检查一下", 4)
	if !reflect.DeepEqual(tr, trig(delegateMenu, "cl", 1, 4)) {
		t.Fatalf("trigger %+v", tr)
	}
	if text, _ := applyCompletion("让#cl检查一下", tr, "#claude "); text != "让#claude 检查一下" {
		t.Errorf("completed %q", text)
	}
	checkTriggers(t, []triggerCase{
		{"让#检查一下", 2, trig(delegateMenu, "", 1, 2)},
		{"看@src，然后", 4, nil},
		{"看 @src，然后", 6, trig(mentionMenu, "src", 2, 6)},
		{"看 @sr，然后", 5, trig(mentionMenu, "sr", 2, 5)},
	})
}

func TestTriggerKeepsAChineseWordWholeWhenTheCaretIsInsideIt(t *testing.T) {
	checkTriggers(t, []triggerCase{{"看 @文档说明 吧", 5, trig(mentionMenu, "文档", 2, 7)}})
}

func TestTriggerSkipsHeadingsAndDelegationsWritten(t *testing.T) {
	linked := "让[#claude](trizano-delegate://local/claude)"
	n := len([]rune(linked))
	checkTriggers(t, []triggerCase{
		{"##", 2, nil},
		{"### 标题", 3, nil},
		{"[#claude", 8, nil},
		{linked, n, nil},
		{linked + " 和#co", n + 5, trig(delegateMenu, "co", n+2, n+5)},
	})
}

func TestCompletionReplacesTheWordAndPutsTheCaretAfterTheInsert(t *testing.T) {
	for _, c := range []struct {
		text   string
		caret  int
		insert string
		want   string
		at     int
	}{
		{"看 @ma 吧", 5, "@src/main.go ", "看 @src/main.go 吧", 15},
		// The rest of the word after the caret goes too.
		{"@src/main.go", 3, "@src/lib.go ", "@src/lib.go ", 12},
		{"/con", 4, "/context ", "/context ", 9},
	} {
		if text, at := applyCompletion(c.text, detectTrigger(c.text, c.caret), c.insert); text != c.want || at != c.at {
			t.Errorf("applyCompletion(%q) = %q, %d", c.text, text, at)
		}
	}
}

func TestRankCommandsPutsPrefixMatchesFirst(t *testing.T) {
	cmd := func(name string, aliases ...string) *nodev1.SlashCommand {
		return &nodev1.SlashCommand{Name: name, Aliases: aliases}
	}
	commands := []*nodev1.SlashCommand{cmd("context"), cmd("compact"), cmd("clear", "reset"), cmd("cost"), cmd("init")}
	names := func(q string) []string {
		var out []string
		for _, c := range rankCommands(commands, q) {
			out = append(out, c.GetName())
		}
		return out
	}
	for q, want := range map[string][]string{
		"co": {"context", "compact", "cost"},
		"re": {"clear"},
		"t":  {"context", "compact", "clear", "cost", "init"},
		"":   {"context", "compact", "clear", "cost", "init"},
	} {
		if got := names(q); !slices.Equal(got, want) {
			t.Errorf("rankCommands(%q) = %q", q, got)
		}
	}
}

func TestCharPositionsTurnsByteOffsetsIntoIndices(t *testing.T) {
	if got := charPositions("src/main.go", []int32{4, 5}); !reflect.DeepEqual(got, map[int]bool{4: true, 5: true}) {
		t.Errorf("ascii: %v", got)
	}
	// 文 is three bytes in UTF-8.
	if got := charPositions("文档/main", []int32{0, 3, 7}); !reflect.DeepEqual(got, map[int]bool{0: true, 1: true, 3: true}) {
		t.Errorf("cjk: %v", got)
	}
}

func TestSegmentsParseDelegateAndSessionChipsAlongsideText(t *testing.T) {
	segs := segments("请让 [#Codex · Mac](trizano-delegate://mac/codex?ws=workspaces/1) 参考 [@排查日志](trizano-session://n1/sessions/s9) 修复")
	if len(segs) != 5 || segs[0].text != "请让 " || segs[2].text != " 参考 " || segs[4].text != " 修复" {
		t.Fatalf("segments %+v", segs)
	}
	d, se := segs[1].tok, segs[3].tok
	if d.session || d.label != "Codex · Mac" || d.node != "mac" || d.agent != "codex" || d.workspace != "workspaces/1" {
		t.Errorf("delegate %+v", d)
	}
	if !se.session || se.label != "排查日志" || se.node != "n1" || se.name != "sessions/s9" {
		t.Errorf("session %+v", se)
	}
}

var uploaded = &Uploaded{ID: "a1", Name: "shot.png", MimeType: "image/png", Size: 10}

func TestDraftsKeepTextUploadsAndAnswersAcrossAReload(t *testing.T) {
	area := new(store.Memory)
	d := NewDrafts(area)
	d.Update("n1/sessions/a", func(x Draft) Draft {
		x.Text = "还没写完"
		x.Attachments = []*Attachment{
			{Key: "k1", Name: "shot.png", MimeType: "image/png", Size: 10, Uploaded: uploaded},
			{Key: "k2", Name: "big.zip", MimeType: "application/zip", Size: 99},
		}
		x.Prompt = &PromptDraft{Item: "p1", Index: 1, Chosen: [][]string{{"OAuth"}, {}}, Own: []string{"", ""}}
		return x
	})
	d.Update("n1/sessions/b", func(x Draft) Draft { x.Text = "另一个"; return x })

	reloaded := NewDrafts(area)
	a := reloaded.Of("n1/sessions/a")
	// The upload that had not finished does not outlive the page.
	want := []*Attachment{{Key: "k1", Name: "shot.png", MimeType: "image/png", Size: 10, Uploaded: uploaded}}
	if a.Text != "还没写完" || !reflect.DeepEqual(a.Attachments, want) || a.Prompt.Item != "p1" || a.Prompt.Index != 1 || !reflect.DeepEqual(a.Prompt.Chosen, [][]string{{"OAuth"}, {}}) {
		t.Errorf("draft %+v, attachments %+v, prompt %+v", a, a.Attachments, a.Prompt)
	}
	if b := reloaded.Of("n1/sessions/b"); b.Text != "另一个" {
		t.Errorf("b %q", b.Text)
	}
}

func TestDraftsForgetADraftOnceItIsEmpty(t *testing.T) {
	area := new(store.Memory)
	d := NewDrafts(area)
	d.Update("s", func(x Draft) Draft { x.Text = "x"; return x })
	d.Update("s", func(x Draft) Draft { x.Text = ""; return x })
	if _, ok := area.Get("trizano:draft:s"); ok {
		t.Error("the empty draft is stored")
	}
}

func TestDraftsReadNothingOfAnotherShape(t *testing.T) {
	area := new(store.Memory)
	area.Set("trizano:draft:s", `{"text":3}`)
	area.Set("trizano:draft:t", "not json")
	d := NewDrafts(area)
	if s, u := d.Of("s"), d.Of("t"); !reflect.DeepEqual(s, Draft{}) || !reflect.DeepEqual(u, Draft{}) {
		t.Errorf("read %+v and %+v", s, u)
	}
}

func TestDraftsSaveAndRestoreTheDraftAcrossEditing(t *testing.T) {
	area := new(store.Memory)
	d := NewDrafts(area)
	saved := &Attachment{Key: "k1", Name: "shot.png", MimeType: "image/png", Size: 10, Uploaded: uploaded}
	d.Update("n1/sessions/a", func(x Draft) Draft { x.Text, x.Attachments = "未发草稿", []*Attachment{saved}; return x })
	msg1 := &nodev1.UserMessage{Text: "第一轮消息", Attachments: []*nodev1.Attachment{{Id: "att-1", Name: "a.txt", MimeType: "text/plain", Size: 42}}}
	d.EnterEdit("n1/sessions/a", "u1", 1, msg1)
	x := d.Of("n1/sessions/a")
	if x.Text != "第一轮消息" || len(x.Attachments) != 1 || *x.Attachments[0].Uploaded != (Uploaded{"att-1", "a.txt", "text/plain", 42}) ||
		x.Edit.Item != "u1" || x.Edit.TurnIndex != 1 || x.Edit.SavedText != "未发草稿" || !reflect.DeepEqual(x.Edit.SavedAttachments, []*Attachment{saved}) {
		t.Fatalf("editing %+v, edit %+v", x, x.Edit)
	}

	// Another message opened keeps the draft saved at first.
	d.EnterEdit("n1/sessions/a", "u2", 2, &nodev1.UserMessage{Text: "第二轮消息"})
	reloaded := NewDrafts(area)
	x = reloaded.Of("n1/sessions/a")
	if x.Text != "第二轮消息" || len(x.Attachments) != 0 || x.Edit.Item != "u2" || x.Edit.TurnIndex != 2 || x.Edit.SavedText != "未发草稿" ||
		!reflect.DeepEqual(x.Edit.SavedAttachments, []*Attachment{saved}) {
		t.Fatalf("retargeted %+v, edit %+v", x, x.Edit)
	}

	reloaded.ExitEdit("n1/sessions/a")
	if x = reloaded.Of("n1/sessions/a"); !reflect.DeepEqual(x, Draft{Text: "未发草稿", Attachments: []*Attachment{saved}}) {
		t.Errorf("restored %+v", x)
	}
}

func TestDraftsPrependAWithdrawnMessage(t *testing.T) {
	d := NewDrafts(new(store.Memory))
	existing := &Attachment{Key: "k1", Name: "shot.png", MimeType: "image/png", Size: 10, Uploaded: uploaded}
	d.Update("n1/sessions/a", func(x Draft) Draft { x.Text, x.Attachments = "已经打了一半", []*Attachment{existing}; return x })
	d.PrependWithdrawn("n1/sessions/a", &nodev1.UserMessage{Text: "撤回的提问", Attachments: []*nodev1.Attachment{{Id: "att-w", Name: "log.txt", MimeType: "text/plain", Size: 8}}})
	x := d.Of("n1/sessions/a")
	var ids []string
	for _, a := range x.Attachments {
		ids = append(ids, a.Uploaded.ID)
	}
	if x.Edit != nil || x.Text != "撤回的提问\n已经打了一半" || !slices.Equal(ids, []string{"att-w", "a1"}) {
		t.Errorf("draft %+v, ids %q", x, ids)
	}
}

func TestUnsentTextKeepsWhatWasTypedWhileTheMessageWasOnItsWay(t *testing.T) {
	for _, c := range [][3]string{{"修一下", "修一下", ""}, {"修一下\n再跑测试", "修一下", "再跑测试"}, {"改过了", "修一下", "改过了"}} {
		if got := unsentText(c[0], c[1]); got != c[2] {
			t.Errorf("unsentText(%q, %q) = %q", c[0], c[1], got)
		}
	}
}
