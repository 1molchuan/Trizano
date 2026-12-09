package snippets

import (
	"context"
	"path"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Store is a window's snippets: the user's, which it parses as the document
// changes, and the workspaces', which it reads from the nodes when asked.
// It belongs to the main thread.
type Store struct {
	act  state.Actions
	set  *settings.Settings
	user struct {
		text  string
		snips []Snippet
	}
	spaces map[string]*space
}

// space is a workspace's snippets.
type space struct {
	snips  []Snippet
	cancel func()
}

var (
	storesMu sync.Mutex
	stores   = map[*state.App]*Store{}
)

// Of returns the store of the window whose view is being made, made as it
// is first asked for, until the window closes.
func Of(m *state.App, act state.Actions) *Store {
	storesMu.Lock()
	defer storesMu.Unlock()
	if st, ok := stores[m]; ok {
		return st
	}
	st := &Store{act: act, set: settings.Use(), spaces: map[string]*space{}}
	stores[m] = st
	screen.OnClose(ui.Current(), func() {
		storesMu.Lock()
		defer storesMu.Unlock()
		delete(stores, m)
	})
	return st
}

// Reload reads the workspace's snippet files again, in the scope sc, and
// the snippets are those of them once it did. A workspace without the folder
// has none.
func (st *Store) Reload(sc state.Scope, wsKey, node, workspace string) {
	sp := st.spaces[wsKey]
	if sp == nil {
		sp = &space{cancel: func() {}}
		st.spaces[wsKey] = sp
	}
	sp.cancel()
	sp.cancel = sc.Do(func(ctx context.Context) error {
		files := st.act.Node(node).Files
		list, err := files.ListDirectory(ctx, &nodev1.ListDirectoryRequest{Workspace: workspace, Path: Dir})
		if connect.CodeOf(err) == connect.CodeNotFound {
			list, err = &nodev1.ListDirectoryResponse{}, nil
		}
		if err != nil {
			return err
		}
		var found []Snippet
		for _, f := range list.GetEntries() {
			if f.GetDirectory() || path.Ext(f.GetPath()) != Ext {
				continue
			}
			res, err := files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: workspace, Path: f.GetPath()})
			if err != nil {
				return err
			}
			// The file's problems show over its editor.
			snips, _ := ParseFile(res.GetText(), f.GetPath(), Workspace)
			found = append(found, snips...)
		}
		sc.Post(func() { sp.snips = found })
		return nil
	}, nil)
}

// Loaded reports whether the workspace's snippets were asked for.
func (st *Store) Loaded(wsKey string) bool { return st.spaces[wsKey] != nil }

// Applies reports whether a path is a workspace's snippet file, which the
// store reads again as it is saved.
func Applies(file string) bool {
	return strings.HasPrefix(file, Dir+"/") && path.Ext(file) == Ext
}

// For are the snippets of a language, by the editor's id of it, that the
// workspace and the user offer: the workspace's first.
func (st *Store) For(wsKey, language string) []Snippet {
	var out []Snippet
	if sp := st.spaces[wsKey]; sp != nil {
		for _, sn := range sp.snips {
			if sn.AppliesTo(language) {
				out = append(out, sn)
			}
		}
	}
	for _, sn := range st.userSnippets() {
		if sn.AppliesTo(language) {
			out = append(out, sn)
		}
	}
	return out
}

// userSnippets are the user's, parsed again when their document changed.
func (st *Store) userSnippets() []Snippet {
	if text := st.set.UserSnippets(); text != st.user.text {
		st.user.text = text
		st.user.snips, _ = ParseFile(text, settings.SnippetsPath, User)
	}
	return st.user.snips
}
