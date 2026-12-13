package review

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/store"
)

// maxCheckpointFileSize caps a single file stored in a git turn checkpoint;
// larger files are treated as outside checkpoint scope.
const maxCheckpointFileSize = 10 << 20

// RestorePreview tells what RestoreTurns would do.
type RestorePreview struct {
	Availability nodev1.CheckpointAvailability
	// Reason tells why, when Availability is not AVAILABLE.
	Reason string
	// Files are those RestoreTurns would write, each differing on disk from
	// what it is to become.
	Files []*nodev1.ReviewFile
}

type checkpointState struct {
	mode      string
	commit    string
	overrides map[string]store.ReviewOverride
}

type fileRestore struct {
	path string
	data []byte
	ok   bool
}

type restorePlan struct {
	preview RestorePreview
	writes  []fileRestore
}

// Checkpoint records the files of dir for the session's turn as it starts, or
// as it ends when end. workspace is the workspace dir belongs to, "" for a
// session's worktree: its directory then emits no ReviewChanged, so the
// workspace's review stays apart from it.
func (m *Manager) Checkpoint(ctx context.Context, workspace, dir, sessionID, turn string, end bool) error {
	_, err := do(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (struct{}, error) {
		cp, err := a.captureCheckpoint(ctx, a.mgr.blobs)
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, a.mgr.store.PutTurnCheckpoint(store.TurnCheckpoint{
			SessionID:  sessionID,
			Turn:       turn,
			End:        end,
			Dir:        a.key,
			Mode:       cp.mode,
			BaseCommit: cp.commit,
			Overrides:  slices.Collect(maps.Values(cp.overrides)),
		})
	})
	return err
}

// PreviewRestore tells which files RestoreTurns would write. turns are in
// the order they ran.
func (m *Manager) PreviewRestore(ctx context.Context, workspace, dir, sessionID string, turns []string) (RestorePreview, error) {
	return do(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (RestorePreview, error) {
		plan, err := a.planRestore(ctx, sessionID, turns)
		return plan.preview, err
	})
}

// RestoreTurns writes back the files the session's turns changed, each as it
// was when turns[0] started, and removes those that were not there then.
// turns are in the order they ran. A file changed between the turns but by
// none of them stays as it is. FAILED_PRECONDITION when the checkpoints do not
// allow it (PreviewRestore's Availability).
func (m *Manager) RestoreTurns(ctx context.Context, workspace, dir, sessionID string, turns []string) error {
	_, err := do(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (struct{}, error) {
		plan, err := a.planRestore(ctx, sessionID, turns)
		if err != nil {
			return struct{}{}, err
		}
		if plan.preview.Availability != nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE {
			return struct{}{}, connect.NewError(connect.CodeFailedPrecondition, plan.preview.Reason)
		}
		if len(plan.writes) > 0 {
			root, err := os.OpenRoot(a.dir)
			if err != nil {
				return struct{}{}, err
			}
			defer root.Close()
			for _, w := range plan.writes {
				if err := restoreFile(root, w.path, w.data, w.ok); err != nil {
					return struct{}{}, err
				}
			}
		}
		if workspace != "" {
			if err := a.prepare(ctx); err != nil {
				return struct{}{}, err
			}
			if _, err := a.check(ctx); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// DropCheckpoints removes the session's checkpoints of turns.
func (m *Manager) DropCheckpoints(sessionID string, turns []string) error {
	return m.store.DeleteTurnCheckpoints(sessionID, turns)
}

func (a *dirActor) captureCheckpoint(ctx context.Context, blobs *blobStore) (*checkpointState, error) {
	head, isGit, err := findGit(ctx, a.dir)
	if err != nil {
		return nil, err
	}
	if isGit {
		diff, err := gitDiffNames(ctx, a.dir, head)
		if err != nil {
			return nil, err
		}
		untracked, err := gitUntracked(ctx, a.dir)
		if err != nil {
			return nil, err
		}
		ovs, err := a.checkpointOverrides(diff, untracked, blobs)
		if err != nil {
			return nil, err
		}
		return &checkpointState{mode: modeGit, commit: head, overrides: ovs}, nil
	}
	snap, err := walkSnapshot(a.dir, blobs)
	if errors.Is(err, errTooLarge) {
		return &checkpointState{mode: modeTooLarge}, nil
	}
	if err != nil {
		return nil, err
	}
	ovs := make(map[string]store.ReviewOverride, len(snap))
	for p, sha := range snap {
		ovs[p] = store.ReviewOverride{Path: p, Present: true, BlobSHA: sha}
	}
	return &checkpointState{mode: modeSnapshot, overrides: ovs}, nil
}

func (a *dirActor) checkpointOverrides(tracked, untracked []string, blobs *blobStore) (map[string]store.ReviewOverride, error) {
	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	inTracked := make(map[string]bool, len(tracked))
	for _, p := range tracked {
		inTracked[p] = true
	}
	ovs := make(map[string]store.ReviewOverride, len(tracked)+len(untracked))
	for _, p := range union(tracked, untracked) {
		f, exists, err := openRegular(root, p)
		if err != nil {
			return nil, err
		}
		if f == nil {
			if !exists && inTracked[p] {
				ovs[p] = store.ReviewOverride{Path: p, Present: false}
			}
			continue
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, err
		}
		if info.Size() > maxCheckpointFileSize {
			f.Close()
			continue
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return nil, err
		}
		var sha string
		if blobs != nil {
			if sha, err = blobs.put(data); err != nil {
				return nil, err
			}
		} else {
			sha = files.SHA256(data)
		}
		ovs[p] = store.ReviewOverride{Path: p, Present: true, BlobSHA: sha}
	}
	return ovs, nil
}

func unavailablePlan(reason string) restorePlan {
	return restorePlan{preview: RestorePreview{
		Availability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_UNAVAILABLE,
		Reason:       reason,
	}}
}

func tooLargePlan() restorePlan {
	return restorePlan{preview: RestorePreview{
		Availability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_TOO_LARGE,
		Reason:       "目录超出快照大小上限，无法回退文件",
	}}
}

func (a *dirActor) planRestore(ctx context.Context, sessionID string, turns []string) (restorePlan, error) {
	rows, err := a.mgr.store.TurnCheckpoints(sessionID, turns)
	if err != nil {
		return restorePlan{}, err
	}
	starts := make(map[string]*checkpointState, len(turns))
	ends := make(map[string]*checkpointState, len(turns))
	for _, c := range rows {
		st := storedCheckpoint(c)
		if c.End {
			ends[c.Turn] = st
		} else {
			starts[c.Turn] = st
		}
	}

	type turnRange struct {
		start, end *checkpointState
	}
	ranges := make([]turnRange, 0, len(turns))
	var live *checkpointState
	var commits []string
	hasGit := false
	for _, turn := range turns {
		s := starts[turn]
		if s == nil {
			return unavailablePlan("缺少该轮次的文件检查点"), nil
		}
		if s.mode == modeTooLarge {
			return tooLargePlan(), nil
		}
		e := ends[turn]
		if e == nil {
			if live == nil {
				if live, err = a.captureCheckpoint(ctx, nil); err != nil {
					return restorePlan{}, err
				}
			}
			e = live
		}
		if e.mode == modeTooLarge {
			return tooLargePlan(), nil
		}
		for _, cp := range []*checkpointState{s, e} {
			if cp.mode == modeGit {
				hasGit = true
				if cp.commit != "" {
					commits = append(commits, cp.commit)
				}
			}
		}
		ranges = append(ranges, turnRange{start: s, end: e})
	}

	if hasGit {
		_, isGit, err := findGit(ctx, a.dir)
		if err != nil {
			return restorePlan{}, err
		}
		if !isGit {
			return unavailablePlan("目录已不再是 Git 仓库"), nil
		}
		slices.Sort(commits)
		for _, c := range slices.Compact(commits) {
			ok, err := commitExists(ctx, a.dir, c)
			if err != nil {
				return restorePlan{}, err
			}
			if !ok {
				return unavailablePlan("检查点对应的 Git 提交已不存在"), nil
			}
		}
	}

	var changed []string
	for _, r := range ranges {
		paths, err := a.diffCheckpoints(ctx, r.start, r.end)
		if err != nil {
			return restorePlan{}, err
		}
		changed = append(changed, paths...)
	}
	changed = union(changed)

	target := ranges[0].start
	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return restorePlan{}, err
	}
	defer root.Close()

	plan := restorePlan{
		preview: RestorePreview{Availability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE},
	}
	for _, p := range changed {
		want, wantOK, err := a.readCheckpoint(ctx, target, p)
		if err != nil {
			return restorePlan{}, err
		}
		disk, diskOK, regular, err := readDisk(root, p, whole)
		if err != nil {
			return restorePlan{}, err
		}
		if diskOK && !regular {
			continue
		}
		if wantOK == diskOK && (!wantOK || bytes.Equal(want, disk)) {
			continue
		}
		kind, added, removed, binary := diffStats(disk, diskOK, want, wantOK)
		plan.preview.Files = append(plan.preview.Files, &nodev1.ReviewFile{
			Path:    p,
			Kind:    kind,
			Added:   added,
			Removed: removed,
			Binary:  binary,
		})
		plan.writes = append(plan.writes, fileRestore{path: p, data: want, ok: wantOK})
	}
	return plan, nil
}

func (a *dirActor) diffCheckpoints(ctx context.Context, s, e *checkpointState) ([]string, error) {
	if s.mode == modeSnapshot && e.mode == modeSnapshot {
		var out []string
		for _, p := range union(slices.Collect(maps.Keys(s.overrides)), slices.Collect(maps.Keys(e.overrides))) {
			if s.overrides[p] != e.overrides[p] {
				out = append(out, p)
			}
		}
		return out, nil
	}
	if s.mode == modeGit && e.mode == modeGit && s.commit == e.commit {
		var out []string
		for _, p := range union(slices.Collect(maps.Keys(s.overrides)), slices.Collect(maps.Keys(e.overrides))) {
			so, hasS := s.overrides[p]
			eo, hasE := e.overrides[p]
			if hasS != hasE || so != eo {
				out = append(out, p)
			}
		}
		return out, nil
	}
	var extra []string
	var err error
	switch {
	case s.mode == modeGit && e.mode == modeGit:
		extra, err = gitDiffCommits(ctx, a.dir, s.commit, e.commit)
	case s.mode == modeGit && s.commit != "":
		extra, err = gitDiffCommits(ctx, a.dir, emptyTree, s.commit)
	case e.mode == modeGit && e.commit != "":
		extra, err = gitDiffCommits(ctx, a.dir, emptyTree, e.commit)
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range union(extra, slices.Collect(maps.Keys(s.overrides)), slices.Collect(maps.Keys(e.overrides))) {
		so, hasS := s.overrides[p]
		eo, hasE := e.overrides[p]
		if hasS && hasE {
			if so != eo {
				out = append(out, p)
			}
			continue
		}
		if !hasS && !hasE && s.mode == modeGit && e.mode == modeGit {
			out = append(out, p)
			continue
		}
		ssha, sok, err := a.checkpointSHA(ctx, s, p)
		if err != nil {
			return nil, err
		}
		esha, eok, err := a.checkpointSHA(ctx, e, p)
		if err != nil {
			return nil, err
		}
		if sok != eok || ssha != esha {
			out = append(out, p)
		}
	}
	return out, nil
}

func (a *dirActor) checkpointSHA(ctx context.Context, cp *checkpointState, rel string) (string, bool, error) {
	if o, ok := cp.overrides[rel]; ok {
		return o.BlobSHA, o.Present, nil
	}
	if cp.mode != modeGit {
		return "", false, nil
	}
	data, ok, err := catFile(ctx, a.dir, cp.commit, rel, whole)
	if err != nil || !ok {
		return "", false, err
	}
	return files.SHA256(data), true, nil
}

func (a *dirActor) readCheckpoint(ctx context.Context, cp *checkpointState, rel string) ([]byte, bool, error) {
	if o, ok := cp.overrides[rel]; ok {
		if !o.Present {
			return nil, false, nil
		}
		data, err := a.mgr.blobs.get(o.BlobSHA, whole)
		return data, err == nil, err
	}
	if cp.mode != modeGit {
		return nil, false, nil
	}
	return catFile(ctx, a.dir, cp.commit, rel, whole)
}

func storedCheckpoint(c store.TurnCheckpoint) *checkpointState {
	ovs := make(map[string]store.ReviewOverride, len(c.Overrides))
	for _, o := range c.Overrides {
		ovs[o.Path] = o
	}
	return &checkpointState{mode: c.Mode, commit: c.BaseCommit, overrides: ovs}
}

// TurnChanges reads immutable snapshots. Unlike restore, it must never use
// the current disk for a missing end checkpoint.
func (m *Manager) TurnChanges(ctx context.Context, sessionID, turn, path string) (*nodev1.GetTurnChangesResponse, error) {
	rows, err := m.store.TurnCheckpoints(sessionID, []string{turn})
	if err != nil {
		return nil, err
	}
	if len(rows) != 2 || rows[0].Dir != rows[1].Dir {
		return &nodev1.GetTurnChangesResponse{UnavailableReason: "本轮起止检查点不完整，暂时无法查看差异"}, nil
	}
	dir := filepath.FromSlash(rows[0].Dir)
	for _, row := range rows {
		if row.Mode == modeTooLarge {
			return &nodev1.GetTurnChangesResponse{UnavailableReason: "目录过大，无法记录本轮检查点"}, nil
		}
		if row.Mode == modeGit && row.BaseCommit != "" {
			ok, err := commitExists(ctx, dir, row.BaseCommit)
			if err != nil {
				return nil, err
			}
			if !ok {
				return &nodev1.GetTurnChangesResponse{UnavailableReason: "检查点对应的 Git 提交已不存在"}, nil
			}
		}
	}
	a := &dirActor{mgr: m, dir: dir}
	start, end := storedCheckpoint(rows[0]), storedCheckpoint(rows[1])
	paths, err := a.diffCheckpoints(ctx, start, end)
	if err != nil {
		return nil, err
	}
	if path != "" {
		if !slices.Contains(paths, path) {
			return nil, connect.NewError(connect.CodeNotFound, "文件不在本轮变更中")
		}
		paths = []string{path}
	}
	result := &nodev1.GetTurnChangesResponse{}
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		before, had, err := a.readCheckpoint(ctx, start, p)
		if err != nil {
			return nil, err
		}
		after, has, err := a.readCheckpoint(ctx, end, p)
		if err != nil {
			return nil, err
		}
		if path != "" {
			result.File = fileVersions(before, had, after, has)
			break
		}
		kind, added, removed, binary := diffStats(before, had, after, has)
		result.Files = append(result.Files, &nodev1.ReviewFile{Path: p, Kind: kind, Added: added, Removed: removed, Binary: binary})
	}
	return result, nil
}
