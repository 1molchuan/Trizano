//go:build !js

package markdown

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// On desktops a diagram is rendered by a child process, this program run
// with MermaidSubcommand: the first web view a process makes stays in its
// memory, a hundred megabytes and more, until it ends. The child loads
// mermaid in a web view it never shows and answers requests on its
// standard output, one JSON line each, as they come; this process closes
// its input after a moment without requests, and it ends.
//
// What it rendered, or what mermaid said is wrong with a diagram, stays in
// the user's cache directory, by the hash of the theme and the source, so
// that a session opened again renders nothing; both themes are rendered at
// once, so that switching the theme needs no child.

// MermaidSubcommand is the subcommand of this program that serves
// ServeMermaid, which trizano-native sets: in programs without one (tests,
// screenshots), diagrams fail.
var MermaidSubcommand string

const (
	// idleFor is how long the child outlives its last answer: the diagrams
	// of a reply, and the other theme's, come within it.
	idleFor = 3 * time.Second
	// maxCached is how many files the cache keeps, the last written: some
	// 250 diagrams in both themes, megabytes at most.
	maxCached = 512
)

// mermaidRequest is a diagram the child is asked for, with mermaid's
// configuration, and mermaidReply its answer: the SVG, or what failed.
type mermaidRequest struct {
	ID     int             `json:"id"`
	Code   string          `json:"code"`
	Config json.RawMessage `json:"config"`
}

type mermaidReply struct {
	ID    int    `json:"id"`
	SVG   string `json:"svg"`
	Error string `json:"error"`
	// lost says the child ended before it answered: no answer to keep.
	lost bool
}

// helper is the child running now, if any.
var helper struct {
	sync.Mutex
	p    *proc
	next int
}

// proc is a child: its input, and the requests it has yet to answer.
type proc struct {
	in      io.WriteCloser
	waiting map[int]chan mermaidReply
	idle    *time.Timer
}

// render renders a diagram from the cache, or in the child, with the other
// theme's beside it.
var render = func(code string, dark bool) (string, error) {
	p := cachePath(code, dark)
	if svg, err := os.ReadFile(p + ".svg"); err == nil {
		return string(svg), nil
	}
	if why, err := os.ReadFile(p + ".err"); err == nil {
		return "", errors.New(string(why))
	}
	mine, err := ask(code, dark)
	if err != nil {
		return "", err
	}
	other, err := ask(code, !dark)
	if err != nil {
		return "", err
	}
	go keep(code, !dark, <-other)
	r := <-mine
	keep(code, dark, r)
	if r.Error != "" {
		return "", errors.New(r.Error)
	}
	return r.SVG, nil
}

// cachePath is the file of a diagram in the cache, but its extension: .svg
// for the diagram, .err for what is wrong with it.
func cachePath(code string, dark bool) string {
	dir, _ := os.UserCacheDir()
	sum := sha256.Sum256([]byte(themeName(dark) + "\n" + code))
	return filepath.Join(dir, "top.onemolchuan.code.native", "mermaid", hex.EncodeToString(sum[:]))
}

// keep writes a diagram rendered into the cache, whole or not at all: one
// it could not write is rendered again next time.
func keep(code string, dark bool, r mermaidReply) {
	if r.lost {
		return
	}
	p, text := cachePath(code, dark)+".svg", r.SVG
	if r.Error != "" {
		p, text = cachePath(code, dark)+".err", r.Error
	}
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, []byte(text), 0o644) != nil || os.Rename(tmp, p) != nil {
		return
	}
	// Past maxCached the files written longest ago go.
	files, _ := os.ReadDir(filepath.Dir(p))
	if len(files) <= maxCached {
		return
	}
	age := func(f os.DirEntry) time.Time {
		info, err := f.Info()
		if err != nil {
			return time.Time{}
		}
		return info.ModTime()
	}
	slices.SortFunc(files, func(a, b os.DirEntry) int { return age(a).Compare(age(b)) })
	for _, f := range files[:len(files)-maxCached] {
		os.Remove(filepath.Join(filepath.Dir(p), f.Name()))
	}
}

// ask sends a request to the child, starting one if none runs, and returns
// where its answer comes.
func ask(code string, dark bool) (chan mermaidReply, error) {
	helper.Lock()
	defer helper.Unlock()
	if helper.p == nil {
		p, err := start()
		if err != nil {
			return nil, err
		}
		helper.p = p
	}
	p := helper.p
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	helper.next++
	ch := make(chan mermaidReply, 1)
	p.waiting[helper.next] = ch
	cfg, _ := json.Marshal(configOf(dark))
	line, _ := json.Marshal(mermaidRequest{helper.next, code, cfg})
	if _, err := p.in.Write(append(line, '\n')); err != nil {
		delete(p.waiting, helper.next)
		return nil, err
	}
	return ch, nil
}

// start starts a child and reads its answers. Called with helper locked.
func start() (*proc, error) {
	if MermaidSubcommand == "" {
		return nil, errors.New("这个程序不能渲染图表")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, MermaidSubcommand)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &proc{in: in, waiting: map[int]chan mermaidReply{}}
	go p.read(cmd, out)
	return p, nil
}

// read hands the child's answers to their requests until it ends, and then
// fails those it did not answer.
func (p *proc) read(cmd *exec.Cmd, out io.Reader) {
	sc := bufio.NewScanner(out)
	// A diagram is a line: room for large ones.
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		var r mermaidReply
		// What is no answer, as a library's print, is not ours.
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			continue
		}
		helper.Lock()
		ch := p.waiting[r.ID]
		delete(p.waiting, r.ID)
		if len(p.waiting) == 0 && helper.p == p {
			p.idle = time.AfterFunc(idleFor, func() { p.stop() })
		}
		helper.Unlock()
		ch <- r
	}
	err := cmd.Wait()
	if err == nil {
		err = errors.New("出图进程意外退出")
	}
	helper.Lock()
	defer helper.Unlock()
	for id, ch := range p.waiting {
		ch <- mermaidReply{ID: id, Error: err.Error(), lost: true}
	}
	if helper.p == p {
		helper.p = nil
	}
}

// stop ends the child unless a request came meanwhile: closed, its input
// ends it.
func (p *proc) stop() {
	helper.Lock()
	defer helper.Unlock()
	if helper.p == p && len(p.waiting) == 0 {
		helper.p = nil
		p.in.Close()
	}
}

// ServeMermaid answers the requests of in on out, one after the other,
// until in ends, rendering each with render, given its source and
// mermaid's configuration as JSON: the child's side, which
// MermaidSubcommand runs.
func ServeMermaid(in io.Reader, out io.Writer, render func(code string, config []byte) (string, error)) {
	enc := json.NewEncoder(out)
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		var req mermaidRequest
		json.Unmarshal(sc.Bytes(), &req)
		svg, err := render(req.Code, req.Config)
		r := mermaidReply{ID: req.ID, SVG: svg}
		if err != nil {
			r.Error = err.Error()
		}
		enc.Encode(r)
	}
}
