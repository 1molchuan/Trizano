package node

import (
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/store"
)

// A workspace is at its real path: a link to it names the same workspace.
func TestWorkspaceRealPath(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w, err := loadWorkspaces(st, func(*nodev1.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	ws, err := w.create(link, "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.create(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if ws.Path != dir || again.Name != ws.Name {
		t.Errorf("created %v, then %v", ws, again)
	}
}

func TestUpdateWorkspace(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var events []*nodev1.Event
	w, err := loadWorkspaces(st, func(ev *nodev1.Event) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	ws, err := w.create(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}

	title := "网站"
	scripts := &nodev1.ProjectScripts{Scripts: []*nodev1.ProjectScript{
		{Name: "开发", Command: "npm run dev"},
		{Id: "kept", Name: "测试", Command: "npm test", Icon: nodev1.ScriptIcon_SCRIPT_ICON_TEST},
	}}
	updated, err := w.update(ws.Name, &title, scripts)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "网站" || len(updated.Scripts) != 2 || updated.Scripts[0].Id == "" || updated.Scripts[1].Id != "kept" {
		t.Errorf("updated %v", updated)
	}
	if got := events[len(events)-1].GetWorkspace().GetWorkspace(); got != updated {
		t.Errorf("published %v", got)
	}
	if sc, err := w.script(ws.Name, "kept"); err != nil || sc.Command != "npm test" {
		t.Errorf("script %v, %v", sc, err)
	}
	if _, err := w.script(ws.Name, "gone"); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("missing script: %v", err)
	}

	// Without scripts the scripts stay; an empty title is the folder's name.
	empty := ""
	if updated, err = w.update(ws.Name, &empty, nil); err != nil {
		t.Fatal(err)
	}
	if updated.Title != filepath.Base(ws.Path) || len(updated.Scripts) != 2 {
		t.Errorf("retitled %v", updated)
	}

	bad := &nodev1.ProjectScripts{Scripts: []*nodev1.ProjectScript{{Name: "空"}}}
	if _, err := w.update(ws.Name, nil, bad); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("a script without a command: %v", err)
	}

	reloaded, err := loadWorkspaces(st, func(*nodev1.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := reloaded.get(ws.Name); err != nil || len(got.Scripts) != 2 || got.Scripts[1].Icon != nodev1.ScriptIcon_SCRIPT_ICON_TEST {
		t.Errorf("reloaded %v, %v", got, err)
	}
}
