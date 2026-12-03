// Package ports discovers listening development servers on the node and stops them.
package ports

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

const (
	defaultScanInterval = 3 * time.Second
	probeTimeout        = time.Second
	maxProbeBytes       = 64 << 10
	maxTitleRunes       = 64
)

// rawPort is one listening TCP socket collected by a platform scanner.
type rawPort struct {
	Port    uint32
	PID     uint32
	Process string
	Cmdline string
	Cwd     string
}

// Watcher scans listening ports only while at least one subscriber is active.
type Watcher struct {
	workspaces  func() []*nodev1.Workspace
	excludePIDs func() map[int]bool
	interval    time.Duration
	client      *http.Client

	mu     sync.Mutex
	subs   map[chan []*nodev1.ListeningPort]struct{}
	latest []*nodev1.ListeningPort
	has    bool
	cancel context.CancelFunc
	done   chan struct{}
}

// NewWatcher creates a port watcher using the given workspace list and excluded
// process set (typically the node itself and its managed Chromium processes).
func NewWatcher(workspaces func() []*nodev1.Workspace, excludePIDs func() map[int]bool) *Watcher {
	return &Watcher{
		workspaces:  workspaces,
		excludePIDs: excludePIDs,
		interval:    defaultScanInterval,
		client:      &http.Client{Timeout: probeTimeout},
		subs:        make(map[chan []*nodev1.ListeningPort]struct{}),
	}
}

// Subscribe registers a listener and starts scanning when the first listener joins.
// The returned channel receives the initial snapshot and subsequent updates only
// when the port list changes. Call the returned unsubscribe func when done.
func (w *Watcher) Subscribe() (<-chan []*nodev1.ListeningPort, func()) {
	ch := make(chan []*nodev1.ListeningPort, 1)
	w.mu.Lock()
	w.subs[ch] = struct{}{}
	if w.has {
		ch <- clonePorts(w.latest)
	}
	if w.cancel == nil {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		w.cancel = cancel
		w.done = done
		go w.loop(ctx, done)
	}
	w.mu.Unlock()

	unsub := func() {
		w.mu.Lock()
		delete(w.subs, ch)
		var cancel context.CancelFunc
		var done chan struct{}
		if len(w.subs) == 0 && w.cancel != nil {
			cancel = w.cancel
			done = w.done
			w.cancel = nil
			w.done = nil
			w.latest = nil
			w.has = false
		}
		w.mu.Unlock()
		if cancel != nil {
			cancel()
			<-done
		}
	}
	return ch, unsub
}

// Close stops any active scan loop.
func (w *Watcher) Close() {
	w.mu.Lock()
	cancel := w.cancel
	done := w.done
	w.cancel = nil
	w.done = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func (w *Watcher) loop(ctx context.Context, done chan struct{}) {
	defer close(done)
	w.scanAndPublish(ctx)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.scanAndPublish(ctx)
		}
	}
}

func (w *Watcher) scanAndPublish(ctx context.Context) {
	ports := w.Scan(ctx)
	w.mu.Lock()
	if w.has && portsEqual(w.latest, ports) {
		w.mu.Unlock()
		return
	}
	w.latest = ports
	w.has = true
	for ch := range w.subs {
		cp := clonePorts(ports)
		select {
		case ch <- cp:
		default:
			select {
			case <-ch:
			default:
			}
			ch <- cp
		}
	}
	w.mu.Unlock()
}

// Scan performs a single scan of listening ports, enriches them with workspace
// attribution and display names, and returns them sorted by port then pid.
func (w *Watcher) Scan(ctx context.Context) []*nodev1.ListeningPort {
	raw, err := scanListeningPorts(ctx)
	if err != nil {
		return nil
	}
	var excluded map[int]bool
	if w.excludePIDs != nil {
		excluded = w.excludePIDs()
	}
	var wsList []*nodev1.Workspace
	if w.workspaces != nil {
		wsList = w.workspaces()
	}

	// Filter excluded PIDs and deduplicate by (port, pid).
	type key struct {
		port uint32
		pid  uint32
	}
	seen := make(map[key]bool, len(raw))
	filtered := make([]rawPort, 0, len(raw))
	for _, r := range raw {
		if r.Port == 0 {
			continue
		}
		if excluded[int(r.PID)] {
			continue
		}
		k := key{r.Port, r.PID}
		if seen[k] {
			continue
		}
		seen[k] = true
		filtered = append(filtered, r)
	}

	out := make([]*nodev1.ListeningPort, len(filtered))
	var wg sync.WaitGroup
	for i, r := range filtered {
		wg.Go(func() {
			cwd := sanitizeUTF8(filepath.ToSlash(strings.TrimRight(r.Cwd, `/\`)))
			cmdline := sanitizeUTF8(r.Cmdline)
			proc := sanitizeUTF8(r.Process)
			ws := matchWorkspace(wsList, cwd, cmdline)
			wsName := ""
			wsTitle := ""
			if ws != nil {
				wsName = ws.Name
				wsTitle = ws.Title
			}
			name := resolveName(ctx, w.client, r.Port, proc, cmdline, cwd, wsTitle)
			out[i] = &nodev1.ListeningPort{
				Port:      r.Port,
				Pid:       r.PID,
				Process:   proc,
				Cmdline:   cmdline,
				Cwd:       cwd,
				Workspace: wsName,
				Name:      sanitizeUTF8(name),
			}
		})
	}
	wg.Wait()

	slices.SortFunc(out, func(a, b *nodev1.ListeningPort) int {
		if c := cmp.Compare(a.Port, b.Port); c != 0 {
			return c
		}
		return cmp.Compare(a.Pid, b.Pid)
	})
	return out
}

func matchWorkspace(wsList []*nodev1.Workspace, cwd, cmdline string) *nodev1.Workspace {
	var best *nodev1.Workspace
	bestLen := -1
	if cwd != "" {
		for _, ws := range wsList {
			p := strings.TrimRight(filepath.ToSlash(ws.Path), "/")
			if p == "" {
				continue
			}
			if pathHasPrefix(cwd, p) && len(p) > bestLen {
				best = ws
				bestLen = len(p)
			}
		}
		if best != nil {
			return best
		}
	}
	if cmdline != "" {
		normCmd := strings.ReplaceAll(cmdline, `\`, "/")
		for _, ws := range wsList {
			p := strings.TrimRight(filepath.ToSlash(ws.Path), "/")
			if p == "" {
				continue
			}
			if cmdContainsPath(normCmd, p) && len(p) > bestLen {
				best = ws
				bestLen = len(p)
			}
		}
	}
	return best
}

func pathHasPrefix(target, prefix string) bool {
	if target == prefix {
		return true
	}
	return strings.HasPrefix(target, prefix+"/")
}

func cmdContainsPath(cmd, p string) bool {
	idx := 0
	for {
		pos := strings.Index(cmd[idx:], p)
		if pos < 0 {
			return false
		}
		start := idx + pos
		end := start + len(p)
		leftOK := start == 0 || isPathBoundary(cmd[start-1])
		rightOK := end == len(cmd) || isPathBoundary(cmd[end]) || cmd[end] == '/'
		if leftOK && rightOK {
			return true
		}
		idx = start + 1
	}
}

func isPathBoundary(b byte) bool {
	return b == ' ' || b == '\t' || b == '"' || b == '\'' || b == '=' || b == ':' || b == ';'
}

func resolveName(ctx context.Context, client *http.Client, port uint32, proc, cmdline, cwd, wsTitle string) string {
	// 1. HTML <title> from http://127.0.0.1:<port>/
	if title := probeHTMLTitle(ctx, client, port); title != "" {
		return title
	}
	// 2. Workspace name (or cwd basename) + framework detected from cmdline.
	if fw := detectFramework(cmdline); fw != "" {
		project := wsTitle
		if project == "" && cwd != "" {
			project = path.Base(cwd)
		}
		if project != "" && project != "." && project != "/" {
			return fmt.Sprintf("%s (%s)", project, fw)
		}
		return fw
	}
	// 3. Entry script name or process name.
	if name := scriptOrProcess(proc, cmdline); name != "" {
		return name
	}
	// 4. Fallback :port.
	return fmt.Sprintf(":%d", port)
}

var placeholderTitles = map[string]bool{
	"vite app":              true,
	"vite + react":          true,
	"vite + react + ts":     true,
	"vite + vue":            true,
	"vite + vue + ts":       true,
	"react app":             true,
	"create next app":       true,
	"document":              true,
	"untitled":              true,
	"localhost":             true,
	"index":                 true,
	"welcome":               true,
	"home":                  true,
	"app":                   true,
}

func probeHTMLTitle(ctx context.Context, client *http.Client, port uint32) string {
	reqCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "text/html")
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return ""
	}
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	if !strings.Contains(ct, "text/html") {
		return ""
	}
	title := extractHTMLTitle(io.LimitReader(res.Body, maxProbeBytes))
	title = collapseSpaces(title)
	if title == "" || placeholderTitles[strings.ToLower(title)] {
		return ""
	}
	return truncateRunes(title, maxTitleRunes)
}

func extractHTMLTitle(r io.Reader) string {
	z := html.NewTokenizer(r)
	inTitle := false
	var b strings.Builder
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return b.String()
		case html.StartTagToken:
			name, _ := z.TagName()
			if strings.EqualFold(string(name), "title") {
				inTitle = true
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if strings.EqualFold(string(name), "title") {
				return b.String()
			}
			if strings.EqualFold(string(name), "head") {
				return b.String()
			}
		case html.TextToken:
			if inTitle {
				b.Write(z.Text())
			}
		}
	}
}

var frameworks = []struct {
	token string
	label string
}{
	{"storybook", "storybook"},
	{"vite", "vite"},
	{"next", "next"},
	{"nuxt", "nuxt"},
	{"astro", "astro"},
	{"svelte-kit", "sveltekit"},
	{"remix", "remix"},
	{"webpack", "webpack"},
	{"parcel", "parcel"},
	{"rsbuild", "rsbuild"},
	{"esbuild", "esbuild"},
	{"uvicorn", "uvicorn"},
	{"gunicorn", "gunicorn"},
	{"flask", "flask"},
	{"manage.py", "django"},
	{"django", "django"},
	{"hugo", "hugo"},
	{"jekyll", "jekyll"},
}

func detectFramework(cmdline string) string {
	lower := strings.ToLower(cmdline)
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '/' || r == '\\' || r == '"' || r == '\'' || r == ':' || r == '='
	})
	for _, fw := range frameworks {
		for _, tok := range tokens {
			if tok == fw.token || tok == fw.token+".js" || tok == fw.token+".mjs" || tok == fw.token+".cjs" {
				return fw.label
			}
		}
	}
	return ""
}

var interpreters = map[string]bool{
	"node": true, "nodejs": true, "bun": true, "deno": true,
	"python": true, "python3": true, "ruby": true, "php": true,
	"tsx": true, "ts-node": true, "perl": true,
}

func scriptOrProcess(proc, cmdline string) string {
	base := strings.TrimSuffix(strings.ToLower(proc), ".exe")
	if interpreters[base] && cmdline != "" {
		args := strings.Fields(cmdline)
		for i := 1; i < len(args); i++ {
			a := strings.Trim(args[i], `"'`)
			if a == "" || strings.HasPrefix(a, "-") {
				continue
			}
			if base == "python" || base == "python3" {
				if args[i-1] == "-m" {
					return a
				}
			}
			name := path.Base(strings.ReplaceAll(a, `\`, "/"))
			if name != "" && name != "." && name != "/" {
				return name
			}
		}
	}
	return proc
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	n := 0
	for i := range s {
		if n == max {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

func sanitizeUTF8(s string) string {
	return strings.ToValidUTF8(s, "\uFFFD")
}

func clonePorts(in []*nodev1.ListeningPort) []*nodev1.ListeningPort {
	out := make([]*nodev1.ListeningPort, len(in))
	for i, p := range in {
		out[i] = proto.Clone(p).(*nodev1.ListeningPort)
	}
	return out
}

func portsEqual(a, b []*nodev1.ListeningPort) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !proto.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}
