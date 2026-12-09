// Package discard is what the windows do around DiscardFiles, whose node keeps
// a backup of the files it discards for some days: the question asked first,
// the message after it with its way back, and the dialog that lists the
// backups to restore files from. The Git pane and the IDE's source control
// view share it.
package discard

import (
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TooOld is what is said of a node that does not know the backups.
const TooOld = "这台机器的节点版本过旧，升级节点后可用"

// Env is where discards happen: a window's work tree, and the queue of git
// writes of the view that discards.
type Env struct {
	C   *ui.Context
	M   *state.App
	Act state.Actions
	G   *git.Git
	Key git.Key
	// Run queues a git write, as gitpane.Writes.Run does.
	Run func(func(state.Scope))
	// Changed is told when a restore put files on disk; nil when nothing
	// shows them other than the status.
	Changed func()
}

// Days is how many days the node keeps what it discards, 0 when it keeps
// none, or is too old to say: a node always says in its settings.
func Days(m *state.App, node string) int {
	for _, n := range m.Nodes.Peek() {
		if n.ID == node {
			return int(n.Settings.Peek().GetDiscardBackupDays())
		}
	}
	return 0
}

// Words ends what a question about discarding says: with how the files come
// back when the node keeps a backup, else with what is lost. backedUp and
// notBacked say what happens to the files, for either case.
func (e Env) Words(backedUp, notBacked string) string {
	if d := Days(e.M, e.Key.Node); d > 0 {
		return fmt.Sprintf("%s，会先备份，%d 天内可在“恢复已丢弃的文件”里找回。", backedUp, d)
	}
	return notBacked + "，无法恢复。"
}

// Discard discards the files and says what it did, with a way back when the
// node kept a backup; changed is told once they are gone.
func (e Env) Discard(paths []string, changed func()) {
	e.Run(func(sc state.Scope) {
		e.G.DiscardFiles(sc, e.Key, paths, func(res git.Result) {
			if changed != nil {
				changed()
			}
			t := toast.Toast{Title: fmt.Sprintf("已丢弃 %d 个文件的更改", len(paths)), Tone: toast.Success}
			b := res.Backup
			if n := len(b.GetUnbacked()); n > 0 {
				t.Description = fmt.Sprintf("其中 %d 个太大，未备份", n)
			}
			if b.GetId() != "" {
				t.Action, t.OnAction = "撤销", func() { e.Restore(b.GetId(), nil) }
			}
			toast.Show(e.C, t)
		})
	})
}

// Restore puts the files of a backup back, all of them when paths is empty,
// and tells with toasts what it did and what it left alone.
func (e Env) Restore(id string, paths []string) {
	e.RestoreQuietly(id, paths, func(r *nodev1.RestoreDiscardBackupResponse, err error) {
		if err == nil {
			e.restored(r)
		}
	})
}

// RestoreQuietly restores and tells the node's answer to done, with the error
// if it failed, and nothing else: whoever asks shows it.
func (e Env) RestoreQuietly(id string, paths []string, done func(*nodev1.RestoreDiscardBackupResponse, error)) {
	e.Run(func(sc state.Scope) {
		e.G.RestoreDiscardBackup(sc, e.Key, id, paths, func(r *nodev1.RestoreDiscardBackupResponse, err error) {
			if len(r.GetRestored()) > 0 && e.Changed != nil {
				e.Changed()
			}
			done(r, err)
		})
	})
}

func (e Env) restored(r *nodev1.RestoreDiscardBackupResponse) {
	if len(r.GetRestored()) > 0 || len(r.GetSkipped()) == 0 {
		toast.Show(e.C, toast.Toast{Title: fmt.Sprintf("已恢复 %d 个文件", len(r.GetRestored())), Tone: toast.Success})
	}
	if len(r.GetSkipped()) > 0 {
		toast.Show(e.C, toast.Toast{Title: fmt.Sprintf("有 %d 个文件没有恢复", len(r.GetSkipped())), Description: Skipped(r.GetSkipped()), Tone: toast.Warning})
	}
}

// Skipped says which files were left alone and why, a line each.
func Skipped(notes []*nodev1.DiscardFileNote) string {
	lines := make([]string, len(notes))
	for i, n := range notes {
		lines[i] = n.GetPath() + "：" + n.GetReason()
	}
	return strings.Join(lines, "\n")
}

// OldNode tells that the node does not know the backups.
func (e Env) OldNode() {
	toast.Show(e.C, toast.Toast{Title: TooOld, Tone: toast.Warning})
}

// Unimplemented says an error is a node too old for the call.
func Unimplemented(err error) bool { return connect.CodeOf(err) == connect.CodeUnimplemented }
