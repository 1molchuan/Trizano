package review

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/store"
)

// Move is what a person's file operation did to a file or directory, as
// paths relative to the directory, slash-separated: it moved From to To, made
// To when From is empty, or removed From when To is empty.
type Move struct{ From, To string }

// Human runs a file operation a person asked for, which is no change to
// review, through the directory's owner. from are the files and directories it
// takes, run does it and tells what it did. The files it moves take their
// baseline along, and the files it removes (that matched their baseline) or
// makes (that the baseline lacks) leave nothing awaiting review, as a file
// saved by a person does (see WriteFile); what an agent changed and awaits
// review stays so, in its new place. moving is that from are moved, not
// removed.
func (m *Manager) Human(ctx context.Context, workspace, dir string, from []string, moving bool, run func() ([]Move, error)) error {
	_, err := call(ctx, m, workspace, dir, func(a *dirActor, ctx context.Context) (struct{}, error) {
		return struct{}{}, a.human(ctx, from, moving, run)
	})
	return err
}

// carried is a file the operation starts with and the baseline it had.
type carried struct {
	path string
	// base is the sha256 of its baseline, "" when the baseline lacks it.
	base string
	// clean is that the file on disk is its baseline.
	clean bool
}

func (a *dirActor) human(ctx context.Context, from []string, moving bool, run func() ([]Move, error)) error {
	if a.tooLarge {
		_, err := run()
		return err
	}
	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	var diff map[string]*diffEntry
	if a.mode == modeGit && len(from) > 0 {
		if diff, err = gitDiff(ctx, a.dir, a.baseCommit); err != nil {
			return err
		}
	}
	before := make(map[string][]carried, len(from))
	for _, f := range from {
		if before[f], err = a.carry(ctx, root, diff, f, moving); err != nil {
			return err
		}
	}
	// What was done before a failure is still done.
	moves, runErr := run()
	var ovs []store.ReviewOverride
	for _, mv := range moves {
		switch {
		case mv.From == "":
			made, err := a.made(ctx, root, mv.To)
			if err != nil {
				return err
			}
			ovs = append(ovs, made...)
		case mv.To == "":
			for _, c := range before[mv.From] {
				if c.clean {
					ovs = append(ovs, store.ReviewOverride{Path: c.path})
				}
			}
		default:
			for _, c := range before[mv.From] {
				o := a.overrides[c.path]
				if c.base != "" || o.HumanOverlap {
					o.Path = mv.To + strings.TrimPrefix(c.path, mv.From)
					o.Present, o.BlobSHA = c.base != "", c.base
					ovs = append(ovs, o, store.ReviewOverride{Path: c.path})
				}
			}
		}
	}
	err = a.putOverrides(ovs...)
	if err == nil {
		_, err = a.check(ctx)
	}
	if runErr != nil {
		return runErr
	}
	return err
}

// under reports whether p is rel or lies in it.
func under(p, rel string) bool { return p == rel || strings.HasPrefix(p, rel+"/") }

// carry finds the regular files of from that have a baseline, or a
// baseline that says they have none, with what it is. A moved file's baseline
// is put in the blob store, a removed file's only compared.
func (a *dirActor) carry(ctx context.Context, root *os.Root, diff map[string]*diffEntry, from string, moving bool) ([]carried, error) {
	cands := map[string]bool{}
	for p := range a.overrides {
		if under(p, from) {
			cands[p] = true
		}
	}
	if a.mode == modeGit && a.baseCommit != "" {
		out, err := runGit(ctx, a.dir, "ls-tree", "-r", "--name-only", "-z", a.baseCommit, "--", from)
		if err != nil {
			return nil, err
		}
		for p := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
			if p != "" {
				cands[p] = true
			}
		}
	}
	var out []carried
	for _, p := range slices.Sorted(maps.Keys(cands)) {
		disk, onDisk, regular, err := readDisk(root, filepath.FromSlash(p), whole)
		if err != nil {
			return nil, err
		}
		if !onDisk || !regular {
			continue
		}
		c := carried{path: p}
		o, hasOv := a.overrides[p]
		switch {
		case hasOv:
			c.base = o.BlobSHA
		case diff[p] == nil:
			// Tracked and unchanged: what is on disk is the baseline.
			c.base = files.SHA256(disk)
			if moving {
				if _, err := a.mgr.blobs.put(disk); err != nil {
					return nil, err
				}
			}
		default:
			base, ok, err := catFile(ctx, a.dir, a.baseCommit, p, whole)
			if err != nil {
				return nil, err
			}
			if ok {
				c.base = files.SHA256(base)
				if moving {
					if _, err := a.mgr.blobs.put(base); err != nil {
						return nil, err
					}
				}
			}
		}
		c.clean = c.base != "" && c.base == files.SHA256(disk)
		out = append(out, c)
	}
	return out, nil
}

// made takes the files that lie at to, which a person made or restored, as
// the baseline of those the baseline lacks. Those git ignores are no part of
// it.
func (a *dirActor) made(ctx context.Context, root *os.Root, to string) ([]store.ReviewOverride, error) {
	cands := map[string]bool{}
	switch a.mode {
	case modeGit:
		untracked, err := gitUntracked(ctx, a.dir)
		if err != nil {
			return nil, err
		}
		for _, p := range untracked {
			cands[p] = true
		}
		for p, o := range a.overrides {
			cands[p] = o.BlobSHA == ""
		}
	default:
		snap, err := walkSnapshot(a.dir, nil)
		if errors.Is(err, errTooLarge) {
			a.setTooLarge()
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		for p := range snap {
			cands[p] = true
		}
	}
	var ovs []store.ReviewOverride
	for _, p := range slices.Sorted(maps.Keys(cands)) {
		if !under(p, to) || !cands[p] || a.overrides[p].BlobSHA != "" {
			continue
		}
		disk, onDisk, regular, err := readDisk(root, filepath.FromSlash(p), whole)
		if err != nil {
			return nil, err
		}
		if !onDisk || !regular {
			continue
		}
		sha, err := a.mgr.blobs.put(disk)
		if err != nil {
			return nil, err
		}
		ovs = append(ovs, store.ReviewOverride{Path: p, Present: true, BlobSHA: sha})
	}
	return ovs, nil
}
