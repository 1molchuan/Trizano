// Package review tracks per-directory file changes since the last accepted
// baseline. Each directory has a single owner goroutine through which every
// read, write, git operation and lifecycle hook is serialized.
package review

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/files"
	"github.com/1molchuan/1molchuan-code/server/node/store"
)

const (
	modeGit      = "git"
	modeSnapshot = "snapshot"
)

// notifyDebounce coalesces FileChange tool completions in the same directory.
var notifyDebounce = 300 * time.Millisecond

var errClosed = connect.NewError(connect.CodeUnavailable, "审阅引擎已关闭")

// Manager owns the per-directory review actors of a node.
type Manager struct {
	store   *store.Store
	blobs   *blobStore
	publish func(*nodev1.Event)

	mu     sync.Mutex
	dirs   map[string]*dirActor
	closed bool
}

// NewManager creates a review Manager backed by st and blobsDir.
func NewManager(st *store.Store, blobsDir string, publish func(*nodev1.Event)) *Manager {
	return &Manager{
		store:   st,
		blobs:   &blobStore{dir: blobsDir},
		publish: publish,
		dirs:    make(map[string]*dirActor),
	}
}

// Close stops the directories' owners, waiting for the requests they serve.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	actors := slices.Collect(maps.Values(m.dirs))
	m.mu.Unlock()
	for _, a := range actors {
		close(a.quit)
		<-a.stopped
	}
}

func (m *Manager) actor(dir string) (*dirActor, error) {
	clean := filepath.Clean(dir)
	key := filepath.ToSlash(clean)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errClosed
	}
	a := m.dirs[key]
	if a == nil {
		a = &dirActor{
			mgr:       m,
			dir:       clean,
			key:       key,
			cmds:      make(chan func()),
			quit:      make(chan struct{}),
			stopped:   make(chan struct{}),
			overrides: make(map[string]store.ReviewOverride),
		}
		m.dirs[key] = a
		go a.run()
	}
	return a, nil
}

type result[T any] struct {
	v   T
	err error
}

// call runs f on the owner of dir, the directory of workspace, and gives what
// f gives. f's result comes back through a channel of its own, so a caller
// that stops waiting shares nothing with f.
func call[T any](ctx context.Context, m *Manager, workspace, dir string, f func(*dirActor, context.Context) (T, error)) (T, error) {
	var zero T
	a, err := m.actor(dir)
	if err != nil {
		return zero, err
	}
	done := make(chan result[T], 1)
	cmd := func() {
		a.workspace = workspace
		v, err := f(a, ctx)
		done <- result[T]{v, err}
	}
	select {
	case a.cmds <- cmd:
	case <-a.stopped:
		return zero, errClosed
	case <-ctx.Done():
		return zero, ctx.Err()
	}
	select {
	case r := <-done:
		return r.v, r.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// GetReview returns the pending review summary for workspace at dir.
func (m *Manager) GetReview(ctx context.Context, workspace, dir string) (*nodev1.Review, error) {
	return call(ctx, m, workspace, dir, (*dirActor).computeReview)
}

// GetReviewFile returns both the baseline and current disk text of path.
func (m *Manager) GetReviewFile(ctx context.Context, workspace, dir, filePath string) (*nodev1.GetReviewFileResponse, error) {
	rel, err := resolveFile(dir, filePath)
	if err != nil {
		return nil, err
	}
	return call(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.GetReviewFileResponse, error) {
		return a.getReviewFile(ctx, rel)
	})
}

// AcceptFiles makes the disk state of paths (or every pending file when empty)
// their new baseline.
func (m *Manager) AcceptFiles(ctx context.Context, workspace, dir string, paths []string) (*nodev1.Review, error) {
	rels, err := resolveFiles(dir, paths)
	if err != nil {
		return nil, err
	}
	return call(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.Review, error) {
		return a.acceptFiles(ctx, rels)
	})
}

// RejectFiles restores paths (or every pending file when empty) to their
// baseline state, removing newly created files.
func (m *Manager) RejectFiles(ctx context.Context, workspace, dir string, paths []string) (*nodev1.Review, error) {
	rels, err := resolveFiles(dir, paths)
	if err != nil {
		return nil, err
	}
	return call(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.Review, error) {
		return a.rejectFiles(ctx, rels)
	})
}

// SetReviewBase sets one file's baseline text after verifying expectedBaseSHA.
func (m *Manager) SetReviewBase(ctx context.Context, workspace, dir, filePath, baseText, expectedBaseSHA string) (*nodev1.SetReviewBaseResponse, error) {
	rel, err := resolveFile(dir, filePath)
	if err != nil {
		return nil, err
	}
	return call(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.SetReviewBaseResponse, error) {
		return a.setReviewBase(ctx, rel, baseText, expectedBaseSHA)
	})
}

// ResetReview rebuilds the directory's baseline from the current disk state.
func (m *Manager) ResetReview(ctx context.Context, workspace, dir string) (*nodev1.Review, error) {
	return call(ctx, m, workspace, dir, (*dirActor).resetReview)
}

// WriteFile writes a file through the directory's owner. If the file matched
// its baseline before the write, its baseline moves to the new content so user
// edits do not appear as pending review.
func (m *Manager) WriteFile(ctx context.Context, workspace, dir, filePath, text, expectedSHA string, force bool) (*nodev1.WriteFileResponse, error) {
	rel, err := resolveFile(dir, filePath)
	if err != nil {
		return nil, err
	}
	return call(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.WriteFileResponse, error) {
		return a.writeFile(ctx, rel, text, expectedSHA, force)
	})
}

// OnTurnStart initializes or advances the baseline if nothing awaits review.
func (m *Manager) OnTurnStart(ctx context.Context, workspace, dir string) {
	if _, err := call(ctx, m, workspace, dir, (*dirActor).onTurnStart); err != nil {
		slog.Warn("review on turn start", "dir", dir, "err", err)
	}
}

// NotifyFileChange checks dir notifyDebounce after a tool with FileChanges
// completes, once for all the tools completing meanwhile.
func (m *Manager) NotifyFileChange(workspace, dir string) {
	a, err := m.actor(dir)
	if err != nil {
		return
	}
	if a.checkDue.CompareAndSwap(false, true) {
		time.AfterFunc(notifyDebounce, func() {
			a.checkDue.Store(false)
			m.OnTurnEnd(workspace, dir)
		})
	}
}

// OnTurnEnd checks the directory immediately when a turn ends and emits
// ReviewChanged if anything changed.
func (m *Manager) OnTurnEnd(workspace, dir string) {
	if _, err := call(context.Background(), m, workspace, dir, (*dirActor).check); err != nil {
		slog.Warn("review check", "dir", dir, "err", err)
	}
}

// RunGitOp runs a mutating git operation through the directory owner. When
// nothing awaited review before fn, the baseline advances to the post-op state;
// otherwise the existing baseline is kept and ReviewChanged is emitted if
// anything changed.
func (m *Manager) RunGitOp(ctx context.Context, workspace, dir string, fn func() error) error {
	_, err := call(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.Review, error) {
		before, err := a.computeReview(ctx)
		if err != nil {
			return nil, err
		}
		if err := fn(); err != nil {
			return nil, err
		}
		if len(before.Files) == 0 && !before.HeadDrifted {
			if err := a.buildBaseline(ctx); err != nil {
				return nil, err
			}
		}
		return a.check(ctx)
	})
	return err
}

func resolveFile(dir, p string) (string, error) {
	rel, err := files.Resolve(dir, p)
	if err != nil {
		return "", err
	}
	if rel == "" {
		return "", connect.NewError(connect.CodeInvalidArgument, "文件路径不能为空")
	}
	return rel, nil
}

func resolveFiles(dir string, paths []string) ([]string, error) {
	rels := make([]string, len(paths))
	for i, p := range paths {
		rel, err := resolveFile(dir, p)
		if err != nil {
			return nil, err
		}
		rels[i] = rel
	}
	return rels, nil
}

// dirActor is the single owner of one directory's review state.
type dirActor struct {
	mgr       *Manager
	dir       string
	key       string
	workspace string

	cmds    chan func()
	quit    chan struct{}
	stopped chan struct{}
	// checkDue is set while a check NotifyFileChange asked for waits.
	checkDue atomic.Bool

	loaded         bool
	mode           string
	baseCommit     string
	overrides      map[string]store.ReviewOverride
	tooLarge       bool
	rev            uint64
	lastFP         string
	lastEmittedRev uint64
}

func (a *dirActor) run() {
	defer close(a.stopped)
	for {
		select {
		case f := <-a.cmds:
			f()
		case <-a.quit:
			return
		}
	}
}

// check computes the review and emits ReviewChanged if it changed.
func (a *dirActor) check(ctx context.Context) (*nodev1.Review, error) {
	rev, err := a.computeReview(ctx)
	if err != nil {
		return nil, err
	}
	a.emitIfChanged(rev)
	return rev, nil
}

func (a *dirActor) ensureBaseline(ctx context.Context) error {
	if a.loaded {
		return nil
	}
	b, ok, err := a.mgr.store.ReviewBaseline(a.key)
	if err != nil {
		return err
	}
	if ok {
		ovs, err := a.mgr.store.ReviewOverrides(a.key)
		if err != nil {
			return err
		}
		a.mode = b.Mode
		a.baseCommit = b.BaseCommit
		a.overrides = make(map[string]store.ReviewOverride, len(ovs))
		for _, o := range ovs {
			a.overrides[o.Path] = o
		}
		a.tooLarge = false
		a.loaded = true
		return nil
	}
	if err := a.buildBaseline(ctx); err != nil {
		return err
	}
	a.loaded = true
	return nil
}

func (a *dirActor) buildBaseline(ctx context.Context) error {
	gt, isGit, err := findGit(ctx, a.dir)
	if err != nil {
		return err
	}
	if isGit {
		return a.buildGitBaseline(ctx, gt)
	}
	return a.buildSnapshotBaseline()
}

func (a *dirActor) buildGitBaseline(ctx context.Context, gt gitTree) error {
	dirty, err := gitStatusPaths(ctx, a.dir, gt)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return err
	}
	defer root.Close()

	ovs := make([]store.ReviewOverride, 0, len(dirty))
	ovMap := make(map[string]store.ReviewOverride, len(dirty))
	for _, rel := range dirty {
		data, exists, regular, err := readDisk(root, rel)
		if err != nil {
			return err
		}
		if exists && !regular {
			continue
		}
		var o store.ReviewOverride
		if exists {
			sha, err := a.mgr.blobs.put(data)
			if err != nil {
				return err
			}
			o = store.ReviewOverride{Path: rel, Present: true, BlobSHA: sha}
		} else {
			o = store.ReviewOverride{Path: rel, Present: false}
		}
		ovs = append(ovs, o)
		ovMap[rel] = o
	}
	b := store.ReviewBaseline{Dir: a.key, Mode: modeGit, BaseCommit: gt.head}
	if err := a.mgr.store.PutReviewBaseline(b, ovs); err != nil {
		return err
	}
	a.mode = modeGit
	a.baseCommit = gt.head
	a.overrides = ovMap
	a.tooLarge = false
	return nil
}

func (a *dirActor) buildSnapshotBaseline() error {
	snap, err := walkSnapshot(a.dir)
	if errors.Is(err, errTooLarge) {
		a.mode = modeSnapshot
		a.baseCommit = ""
		a.overrides = make(map[string]store.ReviewOverride)
		a.tooLarge = true
		return nil
	}
	if err != nil {
		return err
	}
	ovs := make([]store.ReviewOverride, 0, len(snap))
	ovMap := make(map[string]store.ReviewOverride, len(snap))
	for rel, data := range snap {
		sha, err := a.mgr.blobs.put(data)
		if err != nil {
			return err
		}
		o := store.ReviewOverride{Path: rel, Present: true, BlobSHA: sha}
		ovs = append(ovs, o)
		ovMap[rel] = o
	}
	b := store.ReviewBaseline{Dir: a.key, Mode: modeSnapshot}
	if err := a.mgr.store.PutReviewBaseline(b, ovs); err != nil {
		return err
	}
	a.mode = modeSnapshot
	a.baseCommit = ""
	a.overrides = ovMap
	a.tooLarge = false
	return nil
}

func (a *dirActor) computeReview(ctx context.Context) (*nodev1.Review, error) {
	if err := a.ensureBaseline(ctx); err != nil {
		return nil, err
	}
	var (
		avail       nodev1.ReviewAvailability
		reviewFiles []*nodev1.ReviewFile
		headDrifted bool
		fp          string
		err         error
	)
	if a.mode == modeGit {
		avail, reviewFiles, headDrifted, fp, err = a.computeGitReview(ctx)
	} else {
		avail, reviewFiles, fp, err = a.computeSnapshotReview()
	}
	if err != nil {
		return nil, err
	}
	if fp != a.lastFP {
		if a.lastFP != "" || len(reviewFiles) > 0 || headDrifted || avail != nodev1.ReviewAvailability_REVIEW_AVAILABILITY_AVAILABLE {
			a.rev++
		}
		a.lastFP = fp
	}
	return &nodev1.Review{
		Workspace:    a.workspace,
		Rev:          a.rev,
		Availability: avail,
		Files:        reviewFiles,
		HeadDrifted:  headDrifted,
	}, nil
}

func (a *dirActor) computeGitReview(ctx context.Context) (nodev1.ReviewAvailability, []*nodev1.ReviewFile, bool, string, error) {
	gt, isGit, err := findGit(ctx, a.dir)
	if err != nil {
		return 0, nil, false, "", err
	}
	if !isGit {
		// Directory is no longer a git repo (or git was removed); fall back to snapshot.
		if err := a.buildSnapshotBaseline(); err != nil {
			return 0, nil, false, "", err
		}
		avail, rf, fp, err := a.computeSnapshotReview()
		return avail, rf, false, fp, err
	}
	if !commitExists(ctx, gt.root, a.baseCommit) {
		slog.Warn("review baseline commit missing, rebuilding", "dir", a.dir, "commit", a.baseCommit)
		if err := a.buildGitBaseline(ctx, gt); err != nil {
			return 0, nil, false, "", err
		}
	}
	headDrifted := gt.head != a.baseCommit

	rawDiff, err := gitDiffRaw(ctx, a.dir, gt, a.baseCommit)
	if err != nil {
		return 0, nil, false, "", err
	}
	numstats, err := gitDiffNumstat(ctx, a.dir, gt, a.baseCommit)
	if err != nil {
		return 0, nil, false, "", err
	}
	untracked, err := gitUntracked(ctx, a.dir, gt)
	if err != nil {
		return 0, nil, false, "", err
	}

	candSet := make(map[string]struct{}, len(rawDiff)+len(untracked)+len(a.overrides))
	for p := range rawDiff {
		candSet[p] = struct{}{}
	}
	for _, p := range untracked {
		candSet[p] = struct{}{}
	}
	for p := range a.overrides {
		candSet[p] = struct{}{}
	}
	cands := slices.Sorted(maps.Keys(candSet))

	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return 0, nil, false, "", err
	}
	defer root.Close()

	var (
		out []*nodev1.ReviewFile
		fp  strings.Builder
	)
	fmt.Fprintf(&fp, "avail=1;drift=%t\n", headDrifted)

	for _, p := range cands {
		if o, hasOv := a.overrides[p]; hasOv {
			diskBytes, diskExists, regular, err := readDisk(root, p)
			if err != nil {
				return 0, nil, false, "", err
			}
			if diskExists && !regular {
				continue
			}
			if !o.Present {
				if !diskExists {
					continue
				}
				kind, added, removed, binary := diffStats(nil, false, diskBytes, true)
				out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
				fmt.Fprintf(&fp, "%s|%d|%d|%d|%t||%s\n", p, kind, added, removed, binary, files.SHA256(diskBytes))
				continue
			}
			if !diskExists {
				baseBytes, err := a.mgr.blobs.get(o.BlobSHA)
				if err != nil {
					return 0, nil, false, "", err
				}
				kind, added, removed, binary := diffStats(baseBytes, true, nil, false)
				out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
				fmt.Fprintf(&fp, "%s|%d|%d|%d|%t|%s|\n", p, kind, added, removed, binary, o.BlobSHA)
				continue
			}
			diskSHA := files.SHA256(diskBytes)
			if diskSHA == o.BlobSHA {
				continue
			}
			baseBytes, err := a.mgr.blobs.get(o.BlobSHA)
			if err != nil {
				return 0, nil, false, "", err
			}
			kind, added, removed, binary := diffStats(baseBytes, true, diskBytes, true)
			out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
			fmt.Fprintf(&fp, "%s|%d|%d|%d|%t|%s|%s\n", p, kind, added, removed, binary, o.BlobSHA, diskSHA)
			continue
		}

		raw, inDiff := rawDiff[p]
		if !inDiff {
			// Untracked file absent from baseCommit.
			diskBytes, diskExists, regular, err := readDisk(root, p)
			if err != nil {
				return 0, nil, false, "", err
			}
			if !diskExists || !regular {
				continue
			}
			kind, added, removed, binary := diffStats(nil, false, diskBytes, true)
			out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
			fmt.Fprintf(&fp, "%s|%d|%d|%d|%t||%s\n", p, kind, added, removed, binary, files.SHA256(diskBytes))
			continue
		}

		// File in git diff against baseCommit (and no override).
		if raw.status == 'D' {
			// Check for `git rm --cached`: removed from index, still on disk.
			if diskBytes, diskExists, regular, err := readDisk(root, p); err == nil && diskExists && regular {
				baseBytes, baseExists, err := gitCatFile(ctx, gt, a.baseCommit, p)
				if err != nil {
					return 0, nil, false, "", err
				}
				if baseExists && bytes.Equal(baseBytes, diskBytes) {
					continue
				}
				kind, added, removed, binary := diffStats(baseBytes, baseExists, diskBytes, true)
				out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
				fmt.Fprintf(&fp, "%s|%d|%d|%d|%t|%s|%s\n", p, kind, added, removed, binary, raw.srcOID, files.SHA256(diskBytes))
				continue
			}
		}

		var kind nodev1.FileChangeKind
		switch {
		case raw.srcMode == "000000":
			kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
		case raw.dstMode == "000000":
			kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE
		default:
			kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE
		}
		ns := numstats[p]
		var diskSHA string
		if kind != nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE {
			var err error
			diskSHA, err = hashDisk(root, p)
			if err != nil {
				return 0, nil, false, "", err
			}
		}
		out = append(out, &nodev1.ReviewFile{
			Path:    p,
			Kind:    kind,
			Added:   ns.added,
			Removed: ns.removed,
			Binary:  ns.binary,
		})
		fmt.Fprintf(&fp, "%s|%d|%d|%d|%t|%s|%s\n", p, kind, ns.added, ns.removed, ns.binary, raw.srcOID, diskSHA)
	}

	return nodev1.ReviewAvailability_REVIEW_AVAILABILITY_AVAILABLE, out, headDrifted, fp.String(), nil
}

func (a *dirActor) computeSnapshotReview() (nodev1.ReviewAvailability, []*nodev1.ReviewFile, string, error) {
	if a.tooLarge {
		return nodev1.ReviewAvailability_REVIEW_AVAILABILITY_TOO_LARGE, nil, "avail=2", nil
	}
	snap, err := walkSnapshot(a.dir)
	if errors.Is(err, errTooLarge) {
		a.tooLarge = true
		return nodev1.ReviewAvailability_REVIEW_AVAILABILITY_TOO_LARGE, nil, "avail=2", nil
	}
	if err != nil {
		return 0, nil, "", err
	}

	candSet := make(map[string]struct{}, len(snap)+len(a.overrides))
	for p := range snap {
		candSet[p] = struct{}{}
	}
	for p := range a.overrides {
		candSet[p] = struct{}{}
	}
	cands := slices.Sorted(maps.Keys(candSet))

	var (
		out []*nodev1.ReviewFile
		fp  strings.Builder
	)
	fp.WriteString("avail=1;drift=false\n")

	for _, p := range cands {
		diskBytes, diskExists := snap[p]
		o, hasBase := a.overrides[p]
		baseExists := hasBase && o.Present
		switch {
		case !baseExists && !diskExists:
			continue
		case !baseExists && diskExists:
			kind, added, removed, binary := diffStats(nil, false, diskBytes, true)
			out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
			fmt.Fprintf(&fp, "%s|%d|%d|%d|%t||%s\n", p, kind, added, removed, binary, files.SHA256(diskBytes))
		case baseExists && !diskExists:
			baseBytes, err := a.mgr.blobs.get(o.BlobSHA)
			if err != nil {
				return 0, nil, "", err
			}
			kind, added, removed, binary := diffStats(baseBytes, true, nil, false)
			out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
			fmt.Fprintf(&fp, "%s|%d|%d|%d|%t|%s|\n", p, kind, added, removed, binary, o.BlobSHA)
		default:
			diskSHA := files.SHA256(diskBytes)
			if diskSHA == o.BlobSHA {
				continue
			}
			baseBytes, err := a.mgr.blobs.get(o.BlobSHA)
			if err != nil {
				return 0, nil, "", err
			}
			kind, added, removed, binary := diffStats(baseBytes, true, diskBytes, true)
			out = append(out, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
			fmt.Fprintf(&fp, "%s|%d|%d|%d|%t|%s|%s\n", p, kind, added, removed, binary, o.BlobSHA, diskSHA)
		}
	}

	return nodev1.ReviewAvailability_REVIEW_AVAILABILITY_AVAILABLE, out, fp.String(), nil
}

func (a *dirActor) readBaseCapped(ctx context.Context, rel string, limit int) ([]byte, bool, error) {
	if a.tooLarge {
		return nil, false, nil
	}
	if o, ok := a.overrides[rel]; ok {
		if !o.Present {
			return nil, false, nil
		}
		return a.mgr.blobs.getCapped(o.BlobSHA, limit)
	}
	if a.mode != modeGit {
		return nil, false, nil
	}
	gt, isGit, err := findGit(ctx, a.dir)
	if err != nil || !isGit {
		return nil, false, err
	}
	return gitCatFileCapped(ctx, gt, a.baseCommit, rel, limit)
}

func (a *dirActor) readBaseFull(ctx context.Context, rel string) ([]byte, bool, error) {
	if a.tooLarge {
		return nil, false, nil
	}
	if o, ok := a.overrides[rel]; ok {
		if !o.Present {
			return nil, false, nil
		}
		data, err := a.mgr.blobs.get(o.BlobSHA)
		return data, err == nil, err
	}
	if a.mode != modeGit {
		return nil, false, nil
	}
	gt, isGit, err := findGit(ctx, a.dir)
	if err != nil || !isGit {
		return nil, false, err
	}
	return gitCatFile(ctx, gt, a.baseCommit, rel)
}

func (a *dirActor) getReviewFile(ctx context.Context, rel string) (*nodev1.GetReviewFileResponse, error) {
	if err := a.ensureBaseline(ctx); err != nil {
		return nil, err
	}
	baseBytes, baseExists, err := a.readBaseCapped(ctx, rel, files.MaxText)
	if err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	diskBytes, diskExists, regular, err := readDiskCapped(root, rel, files.MaxText)
	if err != nil {
		return nil, err
	}
	if diskExists && !regular {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 不是普通文件", rel)
	}

	res := &nodev1.GetReviewFileResponse{
		BaseExists: baseExists,
		Exists:     diskExists,
	}
	if len(baseBytes) > files.MaxText || len(diskBytes) > files.MaxText {
		res.Truncated = true
		return res, nil
	}
	if (baseExists && files.IsBinary(baseBytes, false)) || (diskExists && files.IsBinary(diskBytes, false)) {
		res.Binary = true
		return res, nil
	}
	if baseExists {
		res.BaseText = string(baseBytes)
		res.BaseSha256 = files.SHA256(baseBytes)
	}
	if diskExists {
		res.Text = string(diskBytes)
		res.Sha256 = files.SHA256(diskBytes)
	}
	return res, nil
}

func (a *dirActor) acceptFiles(ctx context.Context, rels []string) (*nodev1.Review, error) {
	if err := a.ensureBaseline(ctx); err != nil {
		return nil, err
	}
	if a.tooLarge {
		return a.computeReview(ctx)
	}
	if len(rels) == 0 {
		cur, err := a.computeReview(ctx)
		if err != nil {
			return nil, err
		}
		for _, f := range cur.Files {
			rels = append(rels, f.Path)
		}
	}

	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	var upserts []store.ReviewOverride
	var deletes []string
	for _, rel := range rels {
		data, exists, regular, err := readDisk(root, rel)
		if err != nil {
			return nil, err
		}
		if exists && !regular {
			continue
		}
		if exists {
			sha, err := a.mgr.blobs.put(data)
			if err != nil {
				return nil, err
			}
			o := store.ReviewOverride{Path: rel, Present: true, BlobSHA: sha}
			a.overrides[rel] = o
			upserts = append(upserts, o)
		} else if a.mode == modeSnapshot {
			delete(a.overrides, rel)
			deletes = append(deletes, rel)
		} else {
			o := store.ReviewOverride{Path: rel, Present: false}
			a.overrides[rel] = o
			upserts = append(upserts, o)
		}
	}
	if err := a.mgr.store.UpdateReviewOverrides(a.key, upserts, deletes); err != nil {
		return nil, err
	}

	rev, err := a.computeReview(ctx)
	if err != nil {
		return nil, err
	}
	if a.mode == modeGit && len(rev.Files) == 0 {
		if gt, isGit, err := findGit(ctx, a.dir); err == nil && isGit {
			if err := a.buildGitBaseline(ctx, gt); err != nil {
				return nil, err
			}
			rev, err = a.computeReview(ctx)
			if err != nil {
				return nil, err
			}
		}
	}
	a.emitIfChanged(rev)
	return rev, nil
}

func (a *dirActor) rejectFiles(ctx context.Context, rels []string) (*nodev1.Review, error) {
	if err := a.ensureBaseline(ctx); err != nil {
		return nil, err
	}
	if a.tooLarge {
		return a.computeReview(ctx)
	}
	if len(rels) == 0 {
		cur, err := a.computeReview(ctx)
		if err != nil {
			return nil, err
		}
		for _, f := range cur.Files {
			rels = append(rels, f.Path)
		}
	}

	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	for _, rel := range rels {
		baseBytes, baseExists, err := a.readBaseFull(ctx, rel)
		if err != nil {
			return nil, err
		}
		osRel := filepath.FromSlash(rel)
		if !baseExists {
			if err := root.Remove(osRel); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			continue
		}
		perm := fs.FileMode(0o644)
		preservePerm := false
		if info, err := root.Lstat(osRel); err == nil && info.Mode().IsRegular() {
			perm = info.Mode().Perm()
			preservePerm = true
		}
		if err := files.WriteBytes(root, osRel, baseBytes, perm, preservePerm); err != nil {
			return nil, err
		}
	}

	rev, err := a.computeReview(ctx)
	if err != nil {
		return nil, err
	}
	a.emitIfChanged(rev)
	return rev, nil
}

func (a *dirActor) setReviewBase(ctx context.Context, rel, baseText, expectedBaseSHA string) (*nodev1.SetReviewBaseResponse, error) {
	if err := a.ensureBaseline(ctx); err != nil {
		return nil, err
	}
	if a.tooLarge {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "此目录无法审阅")
	}
	curBytes, curExists, err := a.readBaseFull(ctx, rel)
	if err != nil {
		return nil, err
	}
	var curSHA string
	if curExists {
		curSHA = files.SHA256(curBytes)
	}
	if curSHA != expectedBaseSHA {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "审阅基线已变化，请重新加载")
	}

	newSHA, err := a.mgr.blobs.put([]byte(baseText))
	if err != nil {
		return nil, err
	}
	o := store.ReviewOverride{Path: rel, Present: true, BlobSHA: newSHA}
	a.overrides[rel] = o
	if err := a.mgr.store.UpdateReviewOverrides(a.key, []store.ReviewOverride{o}, nil); err != nil {
		return nil, err
	}

	rev, err := a.computeReview(ctx)
	if err != nil {
		return nil, err
	}
	if a.mode == modeGit && len(rev.Files) == 0 {
		if gt, isGit, err := findGit(ctx, a.dir); err == nil && isGit {
			if err := a.buildGitBaseline(ctx, gt); err != nil {
				return nil, err
			}
			rev, err = a.computeReview(ctx)
			if err != nil {
				return nil, err
			}
		}
	}
	a.emitIfChanged(rev)
	return &nodev1.SetReviewBaseResponse{Review: rev, BaseSha256: newSHA}, nil
}

func (a *dirActor) resetReview(ctx context.Context) (*nodev1.Review, error) {
	if err := a.buildBaseline(ctx); err != nil {
		return nil, err
	}
	a.loaded = true
	rev, err := a.computeReview(ctx)
	if err != nil {
		return nil, err
	}
	a.emitIfChanged(rev)
	return rev, nil
}

func (a *dirActor) writeFile(ctx context.Context, rel, text, expectedSHA string, force bool) (*nodev1.WriteFileResponse, error) {
	if err := a.ensureBaseline(ctx); err != nil {
		return nil, err
	}
	matchedBefore := false
	if !a.tooLarge {
		baseBytes, baseExists, err := a.readBaseFull(ctx, rel)
		if err != nil {
			return nil, err
		}
		root, err := os.OpenRoot(a.dir)
		if err != nil {
			return nil, err
		}
		diskBytes, diskExists, regular, err := readDisk(root, rel)
		root.Close()
		if err == nil && (!diskExists || regular) {
			matchedBefore = (!baseExists && !diskExists) || (baseExists && diskExists && bytes.Equal(baseBytes, diskBytes))
		}
	}

	res, err := files.Write(a.dir, rel, text, expectedSHA, force)
	if err != nil {
		return nil, err
	}

	if !a.tooLarge && matchedBefore {
		track := true
		if a.mode == modeSnapshot {
			track = !isSnapshotPathIgnored(a.dir, rel)
		}
		if track {
			if _, err := a.mgr.blobs.put([]byte(text)); err != nil {
				return nil, err
			}
			o := store.ReviewOverride{Path: rel, Present: true, BlobSHA: res.Sha256}
			a.overrides[rel] = o
			if err := a.mgr.store.UpdateReviewOverrides(a.key, []store.ReviewOverride{o}, nil); err != nil {
				return nil, err
			}
		}
	}

	rev, err := a.computeReview(ctx)
	if err != nil {
		return nil, err
	}
	a.emitIfChanged(rev)
	return res, nil
}

func (a *dirActor) onTurnStart(ctx context.Context) (*nodev1.Review, error) {
	rev, err := a.computeReview(ctx)
	if err != nil || len(rev.Files) > 0 {
		return rev, err
	}
	if err := a.buildBaseline(ctx); err != nil {
		return nil, err
	}
	return a.computeReview(ctx)
}

func (a *dirActor) emitIfChanged(rev *nodev1.Review) {
	if rev.Rev == a.lastEmittedRev {
		return
	}
	a.lastEmittedRev = rev.Rev
	var added, removed int32
	for _, f := range rev.Files {
		added += f.Added
		removed += f.Removed
	}
	a.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Review{Review: &nodev1.ReviewChanged{
		Workspace: rev.Workspace,
		Rev:       rev.Rev,
		Files:     int32(len(rev.Files)),
		Added:     added,
		Removed:   removed,
	}}})
}

func readDisk(root *os.Root, rel string) (data []byte, exists, regular bool, err error) {
	osRel := filepath.FromSlash(rel)
	info, err := root.Lstat(osRel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, true, false, nil
	}
	data, err = root.ReadFile(osRel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, false, nil
	}
	return data, err == nil, true, err
}

func readDiskCapped(root *os.Root, rel string, limit int) (data []byte, exists, regular bool, err error) {
	osRel := filepath.FromSlash(rel)
	info, err := root.Lstat(osRel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, true, false, nil
	}
	f, err := root.Open(osRel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, int64(limit)+1))
	return data, err == nil, true, err
}

func hashDisk(root *os.Root, rel string) (string, error) {
	osRel := filepath.FromSlash(rel)
	f, err := root.Open(osRel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// isSnapshotPathIgnored checks whether rel lies inside a builtinIgnored
// directory or matches a .gitignore rule in an ancestor directory.
func isSnapshotPathIgnored(dir, rel string) bool {
	for seg := range strings.SplitSeq(rel, "/") {
		if builtinIgnored[seg] {
			return true
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	rulesByDir := make(map[string][]ignoreRule)
	for d := path.Dir(rel); ; d = path.Dir(d) {
		giPath := ".gitignore"
		if d != "." {
			giPath = filepath.FromSlash(d + "/.gitignore")
		}
		if gi, err := root.ReadFile(giPath); err == nil {
			rulesByDir[d] = parseGitignore(gi)
		}
		if d == "." {
			break
		}
	}
	return isIgnored(rulesByDir, rel, false)
}
