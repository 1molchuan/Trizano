package toast

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
)

// window has a button asking to delete, whose answers it records, and one
// archiving, which offers to undo; Ctrl+B runs sidebar.toggle.
func window(t *testing.T) (tt *ui.Tester, answers *[]bool, undone, toggled *int) {
	answers, undone, toggled = new([]bool), new(int), new(int)
	tt = ui.NewTester(func() {
		theme.Use()
		c := ui.Current()
		keys.Handle(keys.SidebarToggle, func() { *toggled++ })
		ui.Button("删除会话").OnClick(func() {
			Confirm(c, Request{Title: "删除这个会话？", Description: "删除后无法恢复。", Action: "删除", Destructive: true}, func(yes bool) {
				*answers = append(*answers, yes)
			})
		})
		ui.Button("归档会话").OnClick(func() {
			Show(c, Toast{Title: "已归档", Action: "撤销", OnAction: func() { *undone++ }})
		})
		Viewport()
		Host()
		keys.Root()
	}, 900, 600)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	return
}

func click(t *testing.T, tt *ui.Tester, label string) {
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAnswersWithTheButtonOrEscapeAndHoldsTheShortcuts(t *testing.T) {
	tt, answers, _, toggled := window(t)
	click(t, tt, "删除会话")
	tt.Key(ui.Ctrl, ui.KeyB)
	if *toggled != 0 || !tt.HasText("删除后无法恢复。") {
		t.Fatalf("toggled %d under the dialog, texts %q", *toggled, tt.Texts())
	}
	click(t, tt, "删除")
	click(t, tt, "删除会话")
	click(t, tt, "取消")
	click(t, tt, "删除会话")
	tt.Key(0, ui.KeyEscape)
	if got := *answers; len(got) != 3 || !got[0] || got[1] || got[2] || tt.HasText("删除后无法恢复。") {
		t.Fatalf("answers %v, texts %q", got, tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyB)
	if *toggled != 1 {
		t.Errorf("toggled %d with the dialog gone", *toggled)
	}
}

func TestConfirmTellsWhetherItsOptionWasTicked(t *testing.T) {
	var got [][2]bool
	tt := ui.NewTester(func() {
		theme.Use()
		c := ui.Current()
		ui.Button("删除会话").OnClick(func() {
			r := Request{Title: "删除这个会话？", Action: "删除", Destructive: true, Option: &Option{Label: "同时清理 Git Worktree 目录", Description: "仅在无未提交改动时安全移除"}}
			ConfirmWithOption(c, r, func(yes, checked bool) { got = append(got, [2]bool{yes, checked}) })
		})
		Host()
		keys.Root()
	}, 900, 600)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	// Unticked as it shows; ticked by a click; and a ticked one canceled is
	// no choice made.
	click(t, tt, "删除会话")
	if !tt.HasText("仅在无未提交改动时安全移除") {
		t.Fatalf("no option in %q", tt.Texts())
	}
	click(t, tt, "删除")
	click(t, tt, "删除会话")
	click(t, tt, "同时清理 Git Worktree 目录")
	click(t, tt, "删除")
	click(t, tt, "删除会话")
	click(t, tt, "同时清理 Git Worktree 目录")
	click(t, tt, "取消")
	if want := [][2]bool{{true, false}, {true, true}, {false, false}}; len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("answers %v, want %v", got, want)
	}
}

func TestToastActionRunsAndCloses(t *testing.T) {
	tt, _, undone, _ := window(t)
	click(t, tt, "归档会话")
	if !tt.HasText("已归档") {
		t.Fatalf("texts %q", tt.Texts())
	}
	click(t, tt, "撤销")
	if *undone != 1 || tt.HasText("已归档") {
		t.Errorf("undone %d, texts %q", *undone, tt.Texts())
	}
}
