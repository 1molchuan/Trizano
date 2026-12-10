package files

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// streamAll runs a streamed search, returning its batches.
func streamAll(t *testing.T, dir string, opts GrepOptions) ([][]*nodev1.ContentMatchGroup, bool) {
	t.Helper()
	var x Index
	var batches [][]*nodev1.ContentMatchGroup
	truncated, err := x.StreamContent(context.Background(), dir, opts, func(b []*nodev1.ContentMatchGroup) error {
		batches = append(batches, b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return batches, truncated
}

func TestStreamContentBatchesInPathOrder(t *testing.T) {
	files := make(map[string]string, 250)
	for i := range 250 {
		files[fmt.Sprintf("d%d/f%03d.txt", i%5, i)] = "needle\n"
	}
	batches, truncated := streamAll(t, workspace(t, files), GrepOptions{Query: "needle", MaxMatches: 1000})
	var paths []string
	for _, b := range batches {
		for _, g := range b {
			paths = append(paths, g.Path)
		}
	}
	if len(paths) != 250 || !slices.IsSorted(paths) || truncated {
		t.Errorf("%d files, sorted %v, truncated %v", len(paths), slices.IsSorted(paths), truncated)
	}
	if len(batches) < 3 {
		t.Errorf("%d batches, want 250 files sent in pieces of at most %d", len(batches), batchFiles)
	}
}

func TestStreamContentTruncatesAtLimit(t *testing.T) {
	dir := workspace(t, map[string]string{
		"a.txt": strings.Repeat("hit\n", 30),
		"b.txt": "hit\n",
	})
	batches, truncated := streamAll(t, dir, GrepOptions{Query: "hit", MaxMatches: 20})
	count := 0
	for _, b := range batches {
		for _, g := range b {
			count += rangeCount(g)
		}
	}
	if count != 20 || !truncated {
		t.Errorf("count %d truncated %v, want 20 and true", count, truncated)
	}
	// Exactly the limit is not truncated.
	if _, truncated := streamAll(t, dir, GrepOptions{Query: "hit", MaxMatches: 31}); truncated {
		t.Error("31 matches under a limit of 31 are truncated")
	}
}

func TestStreamContentStopsWhenCanceled(t *testing.T) {
	files := make(map[string]string, 3000)
	for i := range 3000 {
		files[fmt.Sprintf("f%04d.txt", i)] = "needle\n"
	}
	dir := workspace(t, files)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sent := 0
	var x Index
	_, err := x.StreamContent(ctx, dir, GrepOptions{Query: "needle", MaxMatches: 10_000}, func(b []*nodev1.ContentMatchGroup) error {
		sent += len(b)
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || sent >= 3000 {
		t.Errorf("err %v after %d of 3000 files sent", err, sent)
	}
}

func TestStreamContentFileSizeLimit(t *testing.T) {
	big := strings.Repeat("a", 2<<20) + " needle\n"
	dir := workspace(t, map[string]string{"big.txt": big})
	if batches, _ := streamAll(t, dir, GrepOptions{Query: "needle"}); len(batches) != 0 {
		t.Error("a file over MaxText is searched by default")
	}
	if batches, _ := streamAll(t, dir, GrepOptions{Query: "needle", MaxFileBytes: 16 << 20}); len(batches) != 1 {
		t.Errorf("a 2 MiB file is not found within 16 MiB: %v", batches)
	}
	if batches, _ := streamAll(t, dir, GrepOptions{Query: "needle", MaxFileBytes: 1 << 20}); len(batches) != 0 {
		t.Error("a file over the limit is searched")
	}
}

func TestStreamContentCutsLongLines(t *testing.T) {
	line := strings.Repeat("x", 3000) + "needle" + strings.Repeat("y", 3000) + "needle"
	batches, _ := streamAll(t, workspace(t, map[string]string{"min.js": "short needle\n" + line + "\n"}), GrepOptions{Query: "needle", CaseSensitive: true})
	m := batches[0][0].Matches
	if m[0].Text != "short needle" || m[0].TextOffset != 0 {
		t.Errorf("a short line is cut: %+v", m[0])
	}
	cut := m[1]
	if len(cut.Text) > 2*200+6+2*len("…") || !strings.HasPrefix(cut.Text, "…") || !strings.HasSuffix(cut.Text, "…") {
		t.Fatalf("long line text is %d bytes: %.20q…", len(cut.Text), cut.Text)
	}
	// The second match is far from the first, and so is not in what is kept.
	if len(cut.Ranges) != 1 {
		t.Fatalf("ranges %v", cut.Ranges)
	}
	r := cut.Ranges[0]
	if cut.Text[r.Start:r.End] != "needle" || int(r.Start+cut.TextOffset) != 3000 {
		t.Errorf("range %v of %q, text offset %d: column %d, want 3000", r, cut.Text[r.Start:r.End], cut.TextOffset, r.Start+cut.TextOffset)
	}
}
