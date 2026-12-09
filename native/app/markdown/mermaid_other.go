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
	"strconv"
	"sync"
	"time"
)

// On desktops a diagram, and a formula, is rendered by a child process, this
// program run with MermaidSubcommand: the first web view a process makes
// stays in its memory, a hundred megabytes and more, until it ends. The
// child loads mermaid or MathJax, as the first of each comes, in a web view
// it never shows and answers requests on its standard output, one JSON line
// each, as they come; this process closes its input after a moment without
// requests, and it ends.
//
// What it rendered, or what mermaid or MathJax said is wrong with it, stays
// in the user's cache directory, by the hash of the theme and the source
// (the display and the TeX), so that a session opened again renders
// nothing; both themes of a diagram are rendered at once, so that switching
// the theme needs no child.

// MermaidSubcommand is the subcommand of this program that serves
// ServeMermaid, which trizano-native sets: in programs without one (tests,
// screenshots), diagrams and formulas fail.
var MermaidSubcommand string

const (
	// idleFor is how long the child outlives its last answer: the diagrams
	// of a reply, and the other theme's, come within it.
	idleFor = 3 * time.Second
	// maxCached is how many files the cache keeps, the last written: some
	// 250 diagrams in both themes, megabytes at most.
	maxCached = 512
)

// The kinds of requests, the names of the functions of the child's page that
// answer them: a diagram, with mermaid's configuration, and a formula, with
// whether it is display math.
const (
	kindMermaid = "render"
	kindMath    = "typeset"
)

// childRequest is what the child is asked to render, with the
// configuration of its kind, and childReply its answer: the SVG, or what
// failed.
type childRequest struct {
	ID     int             `json:"id"`
	Kind   string          `json:"kind"`
	Code   string          `json:"code"`
	Config json.RawMessage `json:"config"`
}

type childReply struct {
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
	waiting map[int]chan childReply
	idle    *time.Timer
}

// result is what a reply says: the SVG, or what failed.
func (r childReply) result() (string, error) {
	if r.Error != "" {
		return "", errors.New(r.Error)
	}
	return r.SVG, nil
}

// render renders a diagram from the cache, or in the child, with the other
// theme's beside it.
var render = func(code string, dark bool) (string, error) {
	p := cachePath("mermaid", themeName(dark)+"\n"+code)
	if r, ok := cached(p); ok {
		return r.result()
	}
	mine, err := ask(kindMermaid, code, configOf(dark))
	if err != nil {
		return "", err
	}
	other, err := ask(kindMermaid, code, configOf(!dark))
	if err != nil {
		return "", err
	}
	go keep(cachePath("mermaid", themeName(!dark)+"\n"+code), <-other)
	r := <-mine
	keep(p, r)
	return r.result()
}

// typeset typesets a formula from the cache, or in the child.
var typeset = func(tex string, display bool) (string, error) {
	p := cachePath("math", strconv.FormatBool(display)+"\n"+tex)
	if r, ok := cached(p); ok {
		return r.result()
	}
	ch, err := ask(kindMath, tex, map[string]bool{"display": display})
	if err != nil {
		return "", err
	}
	r := <-ch
	keep(p, r)
	return r.result()
}

// cachePath is the file of what the child rendered in the cache, in the
// directory of its kind, but its extension: .svg for the SVG, .err for what
// is wrong with it. key is what it was rendered from.
func cachePath(dir, key string) string {
	cache, _ := os.UserCacheDir()
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(cache, "top.onemolchuan.code.native", dir, hex.EncodeToString(sum[:]))
}

// cached is what the cache holds of p, if it holds it.
func cached(p string) (childReply, bool) {
	if svg, err := os.ReadFile(p + ".svg"); err == nil {
		return childReply{SVG: string(svg)}, true
	}
	if why, err := os.ReadFile(p + ".err"); err == nil {
		return childReply{Error: string(why)}, true
	}
	return childReply{}, false
}

// keep writes what the child rendered into the cache, whole or not at all:
// one it could not write is rendered again next time.
func keep(path string, r childReply) {
	if r.lost {
		return
	}
	p, text := path+".svg", r.SVG
	if r.Error != "" {
		p, text = path+".err", r.Error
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
func ask(kind, code string, config any) (chan childReply, error) {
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
	ch := make(chan childReply, 1)
	p.waiting[helper.next] = ch
	cfg, _ := json.Marshal(config)
	line, _ := json.Marshal(childRequest{helper.next, kind, code, cfg})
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
	p := &proc{in: in, waiting: map[int]chan childReply{}}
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
		var r childReply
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
		ch <- childReply{ID: id, Error: err.Error(), lost: true}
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
// until in ends, rendering each with render, given its kind, its source and
// the configuration of its kind as JSON (mermaid's, or whether the formula
// is display math): the child's side, which MermaidSubcommand runs.
func ServeMermaid(in io.Reader, out io.Writer, render func(kind, code string, config []byte) (string, error)) {
	enc := json.NewEncoder(out)
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		var req childRequest
		json.Unmarshal(sc.Bytes(), &req)
		svg, err := render(req.Kind, req.Code, req.Config)
		r := childReply{ID: req.ID, SVG: svg}
		if err != nil {
			r.Error = err.Error()
		}
		enc.Encode(r)
	}
}
