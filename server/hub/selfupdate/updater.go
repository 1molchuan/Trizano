// Package selfupdate checks GitHub Releases for newer hub versions and
// upgrades the hub's installation directory atomically in place.
package selfupdate

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/internal/version"
)

const (
	DefaultRepo     = "1molchuan/Trizano"
	DefaultAPI      = "https://api.github.com"
	DefaultDownload = "https://github.com"

	initialCheckDelay = time.Minute
	checkInterval     = 6 * time.Hour
	checkTimeout      = 30 * time.Second
	progressInterval  = time.Second
)

// Config configures the hub self-updater.
type Config struct {
	Repo       string
	API        string
	Download   string
	AppDir     string
	NodeBin    string
	NodeDist   string
	Restart    func()
	OnChange   func(*hubv1.HubUpdate)
	BeforeSwap func(ctx context.Context, targetVersion string)
}

// Updater is the single owner of HubUpdate state.
type Updater struct {
	repo       string
	api        string
	download   string
	appDir     string
	current    string
	restart    func()
	onChange   func(*hubv1.HubUpdate)
	beforeSwap func(ctx context.Context, targetVersion string)
	client     *http.Client

	mu    sync.Mutex
	ctx   context.Context
	state hubv1.HubUpdate
}

// New constructs an Updater and evaluates whether this installation can
// self-upgrade. Call Start to begin periodic release checks.
func New(cfg Config) *Updater {
	appDir := filepath.Clean(cfg.AppDir)
	current := version.Version
	reason := computeUnsupportedReason(current, appDir, cfg.NodeBin, cfg.NodeDist)
	return &Updater{
		repo:       cmp.Or(cfg.Repo, DefaultRepo),
		api:        strings.TrimRight(cmp.Or(cfg.API, DefaultAPI), "/"),
		download:   strings.TrimRight(cmp.Or(cfg.Download, DefaultDownload), "/"),
		appDir:     appDir,
		current:    current,
		restart:    cfg.Restart,
		onChange:   cfg.OnChange,
		beforeSwap: cfg.BeforeSwap,
		client:     &http.Client{},
		ctx:        context.Background(),
		state: hubv1.HubUpdate{
			CurrentVersion:    current,
			UnsupportedReason: reason,
		},
	}
}

func computeUnsupportedReason(current, appDir, nodeBin, nodeDist string) string {
	if !version.IsRelease(current) {
		return "开发构建不自动升级"
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return "这个平台没有 Hub 安装包"
	}
	entries, err := os.ReadDir(appDir)
	if err != nil {
		return fmt.Sprintf("无法读取安装目录 %s：%v", appDir, err)
	}
	for _, e := range entries {
		switch e.Name() {
		case "trizano-carbon", "trizano-h3", "dist":
		default:
			return fmt.Sprintf("安装目录 %s 里还有其他文件，不能整体替换", appDir)
		}
	}
	if !samePath(nodeBin, filepath.Join(appDir, "trizano-h3")) ||
		!samePath(nodeDist, filepath.Join(appDir, "dist")) {
		return "--node-bin 或 --node-dist 指向安装目录以外，升级后节点程序不会跟着更新"
	}
	return ""
}

// samePath reports whether got, empty for the default, names want.
func samePath(got, want string) bool {
	if got == "" {
		return true
	}
	abs, err := filepath.Abs(got)
	return err == nil && abs == want
}

// Start binds ctx to background checks and upgrades and begins periodic checks.
func (u *Updater) Start(ctx context.Context) {
	u.mu.Lock()
	u.ctx = ctx
	u.mu.Unlock()

	if !version.IsRelease(u.current) {
		return
	}
	go func() {
		timer := time.NewTimer(initialCheckDelay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				_, _ = u.Check(ctx)
				timer.Reset(checkInterval)
			}
		}
	}()
}

// State returns a snapshot of the current HubUpdate state.
func (u *Updater) State() *hubv1.HubUpdate {
	u.mu.Lock()
	defer u.mu.Unlock()
	return proto.CloneOf(&u.state)
}

func (u *Updater) update(fn func(*hubv1.HubUpdate)) *hubv1.HubUpdate {
	u.mu.Lock()
	fn(&u.state)
	snap := proto.CloneOf(&u.state)
	u.mu.Unlock()
	u.notify(snap)
	return snap
}

func (u *Updater) notify(snap *hubv1.HubUpdate) {
	if u.onChange != nil {
		u.onChange(snap)
	}
}

// Check queries GitHub Releases for the latest release and updates state.
func (u *Updater) Check(ctx context.Context) (*hubv1.HubUpdate, error) {
	if !version.IsRelease(u.current) {
		return u.State(), nil
	}
	rel, err := u.latestRelease(ctx)
	if err != nil {
		u.update(func(s *hubv1.HubUpdate) { s.CheckError = err.Error() })
		return nil, err
	}
	var available, notes, releaseURL string
	if ver := strings.TrimPrefix(rel.TagName, "v"); version.IsRelease(ver) && version.Compare(ver, u.current) > 0 {
		available, notes, releaseURL = ver, rel.Body, rel.HTMLURL
		slog.Info("hub update available", "current", u.current, "available", available)
	}
	return u.update(func(s *hubv1.HubUpdate) {
		s.AvailableVersion = available
		s.Notes = notes
		s.ReleaseUrl = releaseURL
		s.CheckedAt = time.Now().UnixMilli()
		s.CheckError = ""
	}), nil
}

type release struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
}

func (u *Updater) latestRelease(ctx context.Context) (*release, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	resp, err := u.get(ctx, u.api+"/repos/"+u.repo+"/releases/latest", "最新版本信息")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// ReleaseBaseURL returns the base URL of the download assets of the GitHub
// Release tagged tag: v<version> for the hub, notify-v<version> for the
// notification plugins of the same version.
func ReleaseBaseURL(download, repo, tag string) string {
	return fmt.Sprintf("%s/%s/releases/download/%s",
		strings.TrimRight(cmp.Or(download, DefaultDownload), "/"),
		cmp.Or(repo, DefaultRepo),
		tag,
	)
}

// httpGet fetches url and fails unless the response is 200; name says what it is in the error.
func httpGet(ctx context.Context, client *http.Client, url, userAgent, name string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("下载 %s 失败：HTTP %s", name, resp.Status)
	}
	return resp, nil
}

func (u *Updater) get(ctx context.Context, url, name string) (*http.Response, error) {
	return httpGet(ctx, u.client, url, "trizano-carbon/"+u.current, name)
}

// Upgrade starts upgrading the hub to target in the background.
func (u *Updater) Upgrade(target string) error {
	u.mu.Lock()
	switch {
	case u.state.UnsupportedReason != "":
		reason := u.state.UnsupportedReason
		u.mu.Unlock()
		return connect.NewError(connect.CodeFailedPrecondition, reason)
	case u.state.Upgrading:
		u.mu.Unlock()
		return connect.NewError(connect.CodeFailedPrecondition, "Hub 正在升级中")
	case target == "" || target != u.state.AvailableVersion:
		u.mu.Unlock()
		return connect.Errorf(connect.CodeFailedPrecondition, "版本 %s 不是当前可升级的版本", target)
	}
	u.state.Upgrading = true
	u.state.DownloadedBytes = 0
	u.state.TotalBytes = 0
	u.state.UpgradeError = ""
	ctx := u.ctx
	snap := proto.CloneOf(&u.state)
	u.mu.Unlock()

	u.notify(snap)
	slog.Info("hub upgrade starting", "from", u.current, "to", target)
	go u.runUpgrade(ctx, target)
	return nil
}

func (u *Updater) runUpgrade(ctx context.Context, target string) {
	nextDir := u.appDir + ".next"
	if err := u.stageAndSwap(ctx, target, nextDir); err != nil {
		os.RemoveAll(nextDir)
		slog.Error("hub upgrade failed", "to", target, "err", err)
		u.update(func(s *hubv1.HubUpdate) {
			s.Upgrading = false
			s.UpgradeError = err.Error()
		})
		return
	}
	prevDir := u.appDir + ".prev"
	if err := os.RemoveAll(prevDir); err != nil {
		slog.Warn("remove previous app dir", "path", prevDir, "err", err)
	} else if err := os.Rename(nextDir, prevDir); err != nil {
		slog.Warn("save previous app dir", "from", nextDir, "to", prevDir, "err", err)
	}
	slog.Info("hub upgrade complete, restarting", "from", u.current, "to", target)
	if u.restart != nil {
		u.restart()
	}
}

func (u *Updater) stageAndSwap(ctx context.Context, target, nextDir string) error {
	archiveName := fmt.Sprintf("trizano_%s_%s_%s.tar.gz", target, runtime.GOOS, runtime.GOARCH)
	baseURL := ReleaseBaseURL(u.download, u.repo, "v"+target)

	archivePath, err := DownloadVerified(ctx, u.client, baseURL, archiveName, "trizano-carbon/"+u.current, filepath.Dir(u.appDir), func(downloaded, total int64) {
		u.update(func(s *hubv1.HubUpdate) { s.DownloadedBytes, s.TotalBytes = downloaded, total })
	})
	if err != nil {
		return err
	}
	defer os.Remove(archivePath)

	if err := os.RemoveAll(nextDir); err != nil {
		return err
	}
	topDir := fmt.Sprintf("trizano_%s_%s", runtime.GOOS, runtime.GOARCH)
	if err := extractArchive(archivePath, nextDir, topDir); err != nil {
		return err
	}

	out, err := exec.CommandContext(ctx, filepath.Join(nextDir, "trizano-carbon"), "version").Output()
	if err != nil {
		return fmt.Errorf("校验新版本失败：%w", err)
	}
	if got := strings.TrimSpace(string(out)); got != target {
		return fmt.Errorf("新版本输出 %q，期望 %q", got, target)
	}

	if u.beforeSwap != nil {
		u.beforeSwap(ctx, target)
	}

	return swapDirs(nextDir, u.appDir)
}

func fetchBytes(ctx context.Context, client *http.Client, url, userAgent, name string) ([]byte, error) {
	resp, err := httpGet(ctx, client, url, userAgent, name)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// DownloadVerified fetches SHA256SUMS and filename from baseURL into a
// temporary file in dstDir, verifies its SHA-256 and returns the temp path.
// The caller owns the returned file and is responsible for renaming or removing it.
func DownloadVerified(ctx context.Context, client *http.Client, baseURL, filename, userAgent, dstDir string, onProgress func(downloaded, total int64)) (string, error) {
	sums, err := fetchBytes(ctx, client, baseURL+"/SHA256SUMS", userAgent, "SHA256SUMS")
	if err != nil {
		return "", err
	}
	expectedSum, err := LookupSHA256(sums, filename)
	if err != nil {
		return "", err
	}

	resp, err := httpGet(ctx, client, baseURL+"/"+filename, userAgent, filename)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	tmp, err := os.CreateTemp(dstDir, ".trizano-dl-*")
	if err != nil {
		return "", err
	}
	defer tmp.Close()

	total := max(resp.ContentLength, 0)
	hasher := sha256.New()
	var dst io.Writer = io.MultiWriter(tmp, hasher)
	var pw *progressWriter
	if onProgress != nil {
		pw = &progressWriter{onProgress: onProgress, total: total}
		onProgress(0, total)
		dst = io.MultiWriter(tmp, hasher, pw)
	}
	if _, err := io.Copy(dst, resp.Body); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	if pw != nil {
		onProgress(pw.n, cmp.Or(total, pw.n))
	}
	if hex.EncodeToString(hasher.Sum(nil)) != expectedSum {
		os.Remove(tmp.Name())
		return "", fmt.Errorf("%s 的 SHA-256 与 SHA256SUMS 不一致", filename)
	}
	return tmp.Name(), nil
}

type progressWriter struct {
	onProgress func(downloaded, total int64)
	total, n   int64
	last       time.Time
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	if time.Since(w.last) >= progressInterval {
		w.last = time.Now()
		w.onProgress(w.n, w.total)
	}
	return len(p), nil
}

// LookupSHA256 finds filename's hex SHA-256 digest in a SHA256SUMS file.
func LookupSHA256(sums []byte, filename string) (string, error) {
	for line := range strings.SplitSeq(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(fields[1], "*"), "./")
		if name == filename {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS 里没有 %s", filename)
}

func extractArchive(archivePath, dstDir, topDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		clean := path.Clean(hdr.Name)
		if clean == "." || clean == topDir {
			continue
		}
		rel, ok := strings.CutPrefix(clean, topDir+"/")
		if !ok || !filepath.IsLocal(rel) {
			return fmt.Errorf("压缩包包含越界路径 %q", hdr.Name)
		}
		dst := filepath.Join(dstDir, filepath.FromSlash(rel))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, os.FileMode(hdr.Mode)&0o777|0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if err := cmp.Or(copyErr, closeErr); err != nil {
				return err
			}
		default:
			return fmt.Errorf("压缩包包含不支持的条目 %q", hdr.Name)
		}
	}
}
