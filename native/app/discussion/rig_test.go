package discussion

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// asked is what the setup asked of the node, and the failures it is made to
// meet.
type asked struct {
	lists    int
	previews []*nodev1.PreviewDiscussionRequest
	creates  []*nodev1.CreateDiscussionModeRequest
	deletes  []*nodev1.DeleteDiscussionModeRequest
	// accepted are the paths the setup accepted for review.
	accepted [][]string
	// failPreview and failCreate are what those calls answer, while set.
	failPreview, failCreate error
}

// recorder answers through the fixture, remembering the calls of the setup.
type recorder struct {
	state.Actions
	asked *asked
}

func (r *recorder) Node(id string) *state.NodeClients {
	n := r.Actions.Node(id)
	n.Sessions = recordedSessions{n.Sessions, r.asked}
	n.Review = recordedReview{n.Review, r.asked}
	return n
}

type recordedReview struct {
	nodev1connect.ReviewServiceClient
	a *asked
}

func (s recordedReview) AcceptFiles(ctx context.Context, req *nodev1.AcceptFilesRequest) (*nodev1.AcceptFilesResponse, error) {
	s.a.accepted = append(s.a.accepted, req.GetPaths())
	return s.ReviewServiceClient.AcceptFiles(ctx, req)
}

type recordedSessions struct {
	nodev1connect.SessionServiceClient
	a *asked
}

func (s recordedSessions) ListDiscussionModes(ctx context.Context, req *nodev1.ListDiscussionModesRequest) (*nodev1.ListDiscussionModesResponse, error) {
	s.a.lists++
	return s.SessionServiceClient.ListDiscussionModes(ctx, req)
}

func (s recordedSessions) PreviewDiscussion(ctx context.Context, req *nodev1.PreviewDiscussionRequest) (*nodev1.PreviewDiscussionResponse, error) {
	s.a.previews = append(s.a.previews, req)
	if s.a.failPreview != nil {
		return nil, s.a.failPreview
	}
	return s.SessionServiceClient.PreviewDiscussion(ctx, req)
}

func (s recordedSessions) CreateDiscussionMode(ctx context.Context, req *nodev1.CreateDiscussionModeRequest) (*nodev1.CreateDiscussionModeResponse, error) {
	s.a.creates = append(s.a.creates, req)
	if s.a.failCreate != nil {
		return nil, s.a.failCreate
	}
	return s.SessionServiceClient.CreateDiscussionMode(ctx, req)
}

func (s recordedSessions) DeleteDiscussionMode(ctx context.Context, req *nodev1.DeleteDiscussionModeRequest) (*nodev1.DeleteDiscussionModeResponse, error) {
	s.a.deletes = append(s.a.deletes, req)
	return s.SessionServiceClient.DeleteDiscussionMode(ctx, req)
}

// rig is a window holding the setup of a discussion room over the sample
// data, on the machine and workspace the test chooses, and the dialogs that
// open over it.
type rig struct {
	t     *testing.T
	tt    *ui.Tester
	c     *ui.Context
	m     *state.App
	n     *nav.Nav
	room  *Room
	asked asked
	// hooks are what the setup asked of the IDE, and jumps the entries the
	// tree's dialog jumped to.
	hooks, jumps []string
	// node, workspace and active are what the page chooses.
	node, workspace *ui.Signal[string]
	active          *ui.Signal[bool]
	// extra is drawn under the setup, when a test sets it, and bare leaves
	// the setup out.
	extra func()
	bare  bool
}

// newRig makes the window; before changes the samples, and key is the room
// of the samples the tree dialog opens for, if any.
func newRig(t *testing.T, w, h float32, before func(r *rig)) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey} {
			st.Local.Remove(k)
		}
		r.c, r.m, r.n = ui.Current(), state.New(), nav.Use()
		r.node, r.workspace, r.active = ui.NewSignal("mac-mini"), ui.NewSignal("workspaces/trizano"), ui.NewSignal(true)
		act := &recorder{Actions: fixture.NewInstant(r.m), asked: &r.asked}
		if before != nil {
			before(r)
		}
		r.room = NewRoom(r.m, act, Env{
			Active: r.active.Get, Workspace: r.workspace.Get,
			Node: func() *state.Node {
				for _, n := range r.m.Nodes.Get() {
					if n.ID == r.node.Get() {
						return n
					}
				}
				return nil
			},
		}, Hooks{
			EditMode: func(node, ws, file string, line int, mode string) {
				r.hooks = append(r.hooks, strings.Join([]string{"edit", node, ws, file, strconv.Itoa(line), mode}, " "))
			},
			AuthorMode: func(node, ws, prompt, file string) {
				r.hooks = append(r.hooks, strings.Join([]string{"author", node, ws, file, prompt}, " "))
			},
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				if !r.bare {
					Setup(r.room)
				}
				if r.extra != nil {
					r.extra()
				}
			})
		})
		Host()
		// The tabs a deleted mode's files close are the editor's.
		editor.Host(r.m, act, editor.Hooks{ReloadScripts: func(string, string) {}, Dirty: func(bool) {}})
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := r.tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		r.tt.Close()
	})
	r.tt.Frame()
	return r
}

func (r *rig) has(text string, want bool) {
	r.t.Helper()
	if r.tt.HasExactText(text) != want {
		r.t.Fatalf("%q shown: %v, want %v; texts %q", text, !want, want, r.tt.Texts())
	}
}

func (r *rig) labelled(label string) bool {
	_, ok := r.tt.Find(label)
	return ok
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

func (r *rig) disabled(label string) bool {
	r.t.Helper()
	a, ok := r.tt.AccessNamed(label)
	if !ok {
		r.t.Fatalf("no %q in %q", label, r.tt.Texts())
	}
	return a.Disabled
}

// type_ writes text into a field, after what it holds.
func (r *rig) type_(label, text string) {
	r.t.Helper()
	if err := r.tt.Focus(label); err != nil {
		r.t.Fatal(err)
	}
	r.tt.Type(text)
	r.tt.Frame()
}

// settle lets the preview's wait pass and its answer in.
func (r *rig) settle() {
	r.tt.Advance(previewWait + time.Millisecond)
	r.tt.Frame()
}

// draft is the room as set up now.
func (r *rig) draft() *Draft { return ui.Untrack(r.room.Draft) }

// roles are the roles of the participants, in order.
func (r *rig) roles() []string { return roleIDs(r.draft()) }
