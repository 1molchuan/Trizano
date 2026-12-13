package files

import (
	"cmp"
	"context"
	"io"
	"os"
	"runtime"
	"slices"
	"sync"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files/grep"
)

const (
	// batchFiles and batchMatches cut a batch of a stream when that much has
	// piled up, so a search of a workspace full of matches still sends in
	// pieces a client can take at a time.
	batchFiles   = 100
	batchMatches = 500
	// lookahead is how many files per worker are scanned ahead of the one
	// being sent, which bounds the results held while a slow client reads.
	lookahead = 8
)

// GrepOptions configures Index.SearchContent and Index.StreamContent.
type GrepOptions struct {
	Query         string
	Regex         bool
	CaseSensitive bool
	WholeWord     bool
	IncludeGlob   string
	ExcludeGlob   string
	// Accept filters paths before reading files. FirstPerFile counts only
	// the first match in each file against MaxMatches.
	Accept       func(path string) bool
	FirstPerFile bool
	// MaxMatches is 500 when 0.
	MaxMatches int
	// MaxFileBytes is how large a file may be to be searched, MaxText when 0.
	MaxFileBytes int64
}

// SearchContent searches text files in the workspace at dir for lines matching
// opts.Query, whatever encoding the files are in; the lines come back as
// UTF-8. Binary files, files over opts.MaxFileBytes, and files git ignores are
// skipped.
func (x *Index) SearchContent(ctx context.Context, dir string, opts GrepOptions) (*nodev1.SearchContentResponse, error) {
	var out []*nodev1.ContentMatchGroup
	truncated, err := x.StreamContent(ctx, dir, opts, func(batch []*nodev1.ContentMatchGroup) error {
		out = append(out, batch...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &nodev1.SearchContentResponse{Files: out, Truncated: truncated}, nil
}

// StreamContent searches as SearchContent does, handing the files with
// matches to send in batches, in path order, as they are found. It stops
// scanning when ctx ends or send fails, and reports whether more matches exist
// beyond opts.MaxMatches.
func (x *Index) StreamContent(ctx context.Context, dir string, opts GrepOptions, send func([]*nodev1.ContentMatchGroup) error) (bool, error) {
	if opts.Query == "" {
		return false, nil
	}
	matcher, err := grep.NewMatcher(grep.Options{Query: opts.Query, Regex: opts.Regex, CaseSensitive: opts.CaseSensitive, WholeWord: opts.WholeWord})
	if err != nil {
		return false, err
	}
	includes, err := grep.ParseGlobs(opts.IncludeGlob)
	if err != nil {
		return false, err
	}
	excludes, err := grep.ParseGlobs(opts.ExcludeGlob)
	if err != nil {
		return false, err
	}

	targets, err := x.textPaths(ctx, dir, func(path string) bool {
		return (opts.Accept == nil || opts.Accept(path)) &&
			(len(includes) == 0 || includes.Match(path)) &&
			(len(excludes) == 0 || !excludes.Match(path))
	})
	if err != nil {
		return false, err
	}
	if len(targets) == 0 {
		return false, nil
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return false, fileError(err)
	}
	defer root.Close()

	maxMatches := cmp.Or(opts.MaxMatches, 500)
	perFile := maxMatches + 1
	if opts.FirstPerFile {
		perFile = 1
	}
	maxFile := cmp.Or(opts.MaxFileBytes, MaxText)
	workers := min(runtime.GOMAXPROCS(0), len(targets))
	type job struct {
		rel  string
		slot chan *nodev1.ContentMatchGroup
	}
	jobs := make(chan job)
	// order holds the slots of the files in the order of their paths, so that
	// what is sent is sorted however the workers finish.
	order := make(chan chan *nodev1.ContentMatchGroup, workers*lookahead)

	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()
	for range workers {
		wg.Go(func() {
			var buf []byte
			scanner := matcher.Scanner()
			for j := range jobs {
				var group *nodev1.ContentMatchGroup
				if data, ok := readTextFile(root, j.rel, &buf, maxFile); ok {
					if matches, _ := scanner.Scan(data, perFile); len(matches) > 0 {
						if opts.FirstPerFile {
							matches[0].Ranges = matches[0].Ranges[:1]
						}
						group = &nodev1.ContentMatchGroup{Path: j.rel, Matches: matches}
					}
				}
				// Keeping a large file's buffers would hold their memory for as
				// long as the search lasts.
				if len(buf) > MaxText {
					buf, scanner = nil, matcher.Scanner()
				}
				j.slot <- group
			}
		})
	}
	wg.Go(func() {
		defer close(order)
		defer close(jobs)
		for _, rel := range targets {
			slot := make(chan *nodev1.ContentMatchGroup, 1)
			select {
			case order <- slot:
			case <-ctx.Done():
				return
			}
			select {
			case jobs <- job{rel, slot}:
			case <-ctx.Done():
				return
			}
		}
	})

	var batch []*nodev1.ContentMatchGroup
	batched, total := 0, 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := send(batch)
		batch, batched = nil, 0
		return err
	}
	for slot := range order {
		var group *nodev1.ContentMatchGroup
		select {
		case group = <-slot:
		default:
			// Nothing to go on with: send what is held rather than wait with it.
			if err := flush(); err != nil {
				return false, err
			}
			select {
			case group = <-slot:
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}
		if group == nil {
			continue
		}
		kept, used := takeMatches(group, maxMatches-total)
		total += used
		if len(kept.Matches) > 0 {
			batch = append(batch, kept)
			batched += used
		}
		if used < rangeCount(group) {
			return true, flush()
		}
		if len(batch) >= batchFiles || batched >= batchMatches {
			if err := flush(); err != nil {
				return false, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return false, flush()
}

// takeMatches is group cut to the matches that fit in room ranges, and how
// many ranges it holds.
func takeMatches(group *nodev1.ContentMatchGroup, room int) (*nodev1.ContentMatchGroup, int) {
	var kept []*nodev1.LineMatch
	used := 0
	for _, m := range group.Matches {
		if used == room {
			break
		}
		if over := len(m.Ranges) - (room - used); over > 0 {
			m.Ranges = m.Ranges[:room-used]
		}
		kept = append(kept, m)
		used += len(m.Ranges)
	}
	return &nodev1.ContentMatchGroup{Path: group.Path, Matches: kept}, used
}

func rangeCount(group *nodev1.ContentMatchGroup) (n int) {
	for _, m := range group.Matches {
		n += len(m.Ranges)
	}
	return n
}

func (x *Index) textPaths(ctx context.Context, dir string, accept func(string) bool) ([]string, error) {
	cands, err := x.candidates(ctx, dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, c := range cands {
		if !c.directory && accept(c.path) {
			paths = append(paths, c.path)
		}
	}
	slices.Sort(paths)
	return paths, nil
}

// VisitText visits searchable files in path order until visit returns false.
// The UTF-8 bytes are valid only during the call.
func (x *Index) VisitText(ctx context.Context, dir string, accept func(string) bool, visit func(string, []byte) (bool, error)) error {
	paths, err := x.textPaths(ctx, dir, accept)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fileError(err)
	}
	defer root.Close()

	var buf []byte
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		if data, ok := readTextFile(root, path, &buf, MaxText); ok {
			if next, err := visit(path, data); err != nil || !next {
				return err
			}
		}
	}
	return ctx.Err()
}

// readTextFile reads rel from root into *buf, returning its text as UTF-8 and
// false when rel is missing, outside root, not a regular file, larger than
// maxFile, or binary.
func readTextFile(root *os.Root, rel string, buf *[]byte, maxFile int64) ([]byte, bool) {
	info, err := root.Stat(rel)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil, false
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, false
	}
	// One byte more than the file has tells a file that grew past maxFile.
	*buf = slices.Grow((*buf)[:0], int(info.Size())+1)[:info.Size()+1]
	n, err := io.ReadFull(f, *buf)
	f.Close()
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, false
	}
	if int64(n) > maxFile {
		return nil, false
	}
	data := (*buf)[:n]
	if IsBinary(data) {
		return nil, false
	}
	// Only a file that is not UTF-8 is worth finding out the encoding of.
	if bom, size := bomOf(data); bom == UTF8BOM {
		return data[size:], true
	}
	return Text(data), true
}
