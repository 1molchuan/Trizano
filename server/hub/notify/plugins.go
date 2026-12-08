package notify

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/hub/selfupdate"
	"github.com/1molchuan/trizano/server/hub/store"
	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/notify/plugin"
)

const pluginDescribeTimeout = 15 * time.Second

type officialMeta struct {
	name        string
	title       string
	description string
}

var officialCatalog = []officialMeta{
	{name: "telegram", title: "Telegram", description: "通过 Telegram 机器人接收通知、点击按钮审批并引用回复。"},
	{name: "lark", title: "飞书", description: "通过飞书自建应用长连接接收通知、卡片按钮审批并引用回复。"},
	{name: "webhook", title: "Webhook", description: "推送通知到 Server酱、飞书或企业微信群机器人、钉钉、ntfy 或自定义 HTTP 接口。"},
	{name: "weixin", title: "微信", description: "通过个人微信 ClawBot（iLink）扫码绑定并收发通知。"},
}

var exeSuffix = map[bool]string{true: ".exe"}[runtime.GOOS == "windows"]

func isOfficial(name string) bool {
	return slices.ContainsFunc(officialCatalog, func(m officialMeta) bool { return m.name == name })
}

func officialBinName(name string) string {
	return "trizano-notify-" + name + exeSuffix
}

func officialAssetName(name string) string {
	return fmt.Sprintf("trizano-notify-%s_%s_%s%s", name, runtime.GOOS, runtime.GOARCH, exeSuffix)
}

func (m *Manager) officialDir(ver string) string {
	if m.cfg.PluginDir != "" {
		return m.cfg.PluginDir
	}
	return filepath.Join(m.cfg.DataDir, "plugins", ver)
}

func findOfficialBinary(dir, name string) (string, bool) {
	for _, candidate := range []string{officialBinName(name), officialAssetName(name)} {
		p := filepath.Join(dir, candidate)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, true
		}
	}
	return "", false
}

func (m *Manager) pluginPathLocked(name string) (string, bool) {
	if isOfficial(name) {
		return findOfficialBinary(m.officialDir(version.Version), name)
	}
	tp, ok := m.thirdParty[name]
	if !ok {
		return "", false
	}
	return tp.Path, true
}

func (m *Manager) describeCached(ctx context.Context, name, path string) (plugin.Info, error) {
	m.mu.Lock()
	if info, ok := m.infoCache[name]; ok {
		m.mu.Unlock()
		return info, nil
	}
	m.mu.Unlock()

	descCtx, cancel := context.WithTimeout(ctx, pluginDescribeTimeout)
	defer cancel()
	info, err := plugin.Describe(descCtx, path, func(line string) {
		slog.Info("notify plugin", "plugin", name, "msg", line)
	})
	if err != nil {
		return plugin.Info{}, err
	}
	m.mu.Lock()
	m.infoCache[name] = info
	m.mu.Unlock()
	return info, nil
}

func (m *Manager) resolvePlugin(ctx context.Context, name string) (string, plugin.Info, error) {
	m.mu.Lock()
	path, ok := m.pluginPathLocked(name)
	m.mu.Unlock()
	if !ok {
		return "", plugin.Info{}, connect.Errorf(connect.CodeFailedPrecondition, "插件 %q 未安装", name)
	}
	info, err := m.describeCached(ctx, name, path)
	if err != nil {
		return "", plugin.Info{}, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	return path, info, nil
}

func (m *Manager) downloadOfficial(ctx context.Context, name, ver string) (string, error) {
	dir := filepath.Join(m.cfg.DataDir, "plugins", ver)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	baseURL := selfupdate.ReleaseBaseURL(m.cfg.ReleaseDownload, m.cfg.ReleaseRepo, "notify-v"+ver)
	tmp, err := selfupdate.DownloadVerified(ctx, m.httpClient, baseURL, officialAssetName(name), "trizano-carbon/"+version.Version, dir, nil)
	if err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmp, 0o755); err != nil {
			os.Remove(tmp)
			return "", err
		}
	}
	dst := filepath.Join(dir, officialBinName(name))
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return dst, nil
}

// PrefetchPlugins downloads every official plugin currently used by configured
// channels into <DataDir>/plugins/<targetVersion>/ before a hub self-upgrade.
// Failures are logged and do not block the upgrade.
func (m *Manager) PrefetchPlugins(ctx context.Context, targetVersion string) {
	if m.cfg.PluginDir != "" || !version.IsRelease(targetVersion) {
		return
	}
	used := m.usedOfficialPlugins()
	targetDir := filepath.Join(m.cfg.DataDir, "plugins", targetVersion)
	for _, name := range used {
		if _, ok := findOfficialBinary(targetDir, name); ok {
			continue
		}
		if _, err := m.downloadOfficial(ctx, name, targetVersion); err != nil {
			slog.Warn("prefetch notify plugin", "plugin", name, "version", targetVersion, "err", err)
		}
	}
}

func (m *Manager) usedOfficialPlugins() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.usedOfficialPluginsLocked()
}

func (m *Manager) usedOfficialPluginsLocked() []string {
	var used []string
	for _, id := range m.order {
		name := m.channels[id].row.Plugin
		if isOfficial(name) && !slices.Contains(used, name) {
			used = append(used, name)
		}
	}
	return used
}

// ensureAndPrunePlugins ensures every official plugin used by existing
// channels is present for the running release version, then removes directories
// left behind by older versions.
func (m *Manager) ensureAndPrunePlugins() {
	if m.cfg.PluginDir != "" || !version.IsRelease(version.Version) {
		return
	}
	curDir := m.officialDir(version.Version)
	var missing []string
	for _, name := range m.usedOfficialPlugins() {
		if _, ok := findOfficialBinary(curDir, name); !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		m.pruneOldPluginDirs()
		return
	}
	m.wg.Go(func() {
		allReady := true
		for _, name := range missing {
			if _, err := m.downloadOfficial(m.ctx, name, version.Version); err != nil {
				slog.Warn("download notify plugin on startup", "plugin", name, "err", err)
				allReady = false
				continue
			}
			m.startWaitingChannels(name)
		}
		if allReady {
			m.pruneOldPluginDirs()
		}
	})
}

func (m *Manager) startWaitingChannels(pluginName string) {
	type target struct {
		id  string
		gen uint64
	}
	m.mu.Lock()
	var targets []target
	for _, id := range m.order {
		mc := m.channels[id]
		if mc.row.Plugin == pluginName && mc.row.Enabled && mc.run == nil {
			targets = append(targets, target{id: id, gen: mc.gen})
		}
	}
	m.mu.Unlock()
	for _, t := range targets {
		_, _ = m.startChannel(m.ctx, t.id, t.gen, startBackground)
	}
}

func (m *Manager) pruneOldPluginDirs() {
	if m.cfg.PluginDir != "" || !version.IsRelease(version.Version) {
		return
	}
	root := filepath.Join(m.cfg.DataDir, "plugins")
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == version.Version {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
			slog.Warn("remove old notify plugin dir", "dir", e.Name(), "err", err)
		}
	}
}

func (m *Manager) maybePruneOldPluginDirs() {
	if m.cfg.PluginDir != "" || !version.IsRelease(version.Version) {
		return
	}
	curDir := m.officialDir(version.Version)
	for _, name := range m.usedOfficialPlugins() {
		if _, ok := findOfficialBinary(curDir, name); !ok {
			return
		}
	}
	m.pruneOldPluginDirs()
}

// --- Plugin RPCs ---

func (m *Manager) ListPlugins(ctx context.Context, _ *hubv1.ListPluginsRequest) (*hubv1.ListPluginsResponse, error) {
	m.mu.Lock()
	third := make([]store.NotifyPluginRow, 0, len(m.thirdOrder))
	for _, name := range m.thirdOrder {
		third = append(third, m.thirdParty[name])
	}
	m.mu.Unlock()

	curDir := m.officialDir(version.Version)
	out := make([]*hubv1.NotifyPlugin, 0, len(officialCatalog)+len(third))
	for _, meta := range officialCatalog {
		if path, ok := findOfficialBinary(curDir, meta.name); ok {
			if info, err := m.describeCached(ctx, meta.name, path); err == nil {
				out = append(out, pluginToProto(info, true, true, ""))
				continue
			} else {
				slog.Warn("describe official plugin", "plugin", meta.name, "path", path, "err", err)
			}
		}
		out = append(out, &hubv1.NotifyPlugin{
			Name:        meta.name,
			Title:       meta.title,
			Description: meta.description,
			Official:    true,
			Installed:   false,
		})
	}
	for _, tp := range third {
		if info, err := m.describeCached(ctx, tp.Name, tp.Path); err == nil {
			out = append(out, pluginToProto(info, false, true, tp.Path))
		} else {
			slog.Warn("describe third-party plugin", "plugin", tp.Name, "path", tp.Path, "err", err)
			out = append(out, &hubv1.NotifyPlugin{
				Name:      tp.Name,
				Title:     tp.Name,
				Official:  false,
				Installed: true,
				Path:      tp.Path,
			})
		}
	}
	return &hubv1.ListPluginsResponse{Plugins: out}, nil
}

func (m *Manager) InstallPlugin(ctx context.Context, req *hubv1.InstallPluginRequest) (*hubv1.InstallPluginResponse, error) {
	switch src := req.Source.(type) {
	case *hubv1.InstallPluginRequest_Name:
		name := src.Name
		if !isOfficial(name) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "未知的官方插件 %q", name)
		}
		var (
			binPath    string
			downloaded bool
			err        error
		)
		if m.cfg.PluginDir != "" {
			var ok bool
			binPath, ok = findOfficialBinary(m.cfg.PluginDir, name)
			if !ok {
				return nil, connect.Errorf(connect.CodeFailedPrecondition, "插件目录 %s 里没有 %s", m.cfg.PluginDir, officialBinName(name))
			}
		} else if !version.IsRelease(version.Version) {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "开发构建请用 --notify-plugins 指定插件目录")
		} else {
			binPath, err = m.downloadOfficial(ctx, name, version.Version)
			if err != nil {
				return nil, connect.NewError(connect.CodeInternal, err.Error())
			}
			downloaded = true
		}

		descCtx, cancel := context.WithTimeout(ctx, pluginDescribeTimeout)
		defer cancel()
		info, err := plugin.Describe(descCtx, binPath, func(line string) {
			slog.Info("notify plugin", "plugin", name, "msg", line)
		})
		if err != nil {
			if downloaded {
				os.Remove(binPath)
			}
			return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		m.mu.Lock()
		m.infoCache[name] = info
		m.mu.Unlock()
		m.maybePruneOldPluginDirs()
		return &hubv1.InstallPluginResponse{Plugin: pluginToProto(info, true, true, "")}, nil

	case *hubv1.InstallPluginRequest_Path:
		p := strings.TrimSpace(src.Path)
		if p == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "请填写插件路径")
		}
		p = filepath.Clean(p)
		descCtx, cancel := context.WithTimeout(ctx, pluginDescribeTimeout)
		defer cancel()
		info, err := plugin.Describe(descCtx, p, func(line string) {
			slog.Info("notify plugin", "path", p, "msg", line)
		})
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		info.Name = strings.TrimSpace(info.Name)
		if info.Name == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "插件没有声明名称")
		}
		if isOfficial(info.Name) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "插件名 %q 与官方插件重名", info.Name)
		}
		m.mu.Lock()
		if _, exists := m.thirdParty[info.Name]; exists {
			m.mu.Unlock()
			return nil, connect.Errorf(connect.CodeAlreadyExists, "已添加名为 %q 的插件", info.Name)
		}
		if err := m.store.AddNotifyPlugin(info.Name, p); err != nil {
			m.mu.Unlock()
			return nil, err
		}
		m.thirdParty[info.Name] = store.NotifyPluginRow{Name: info.Name, Path: p, Added: time.Now()}
		m.thirdOrder = append(m.thirdOrder, info.Name)
		m.infoCache[info.Name] = info
		m.mu.Unlock()
		return &hubv1.InstallPluginResponse{Plugin: pluginToProto(info, false, true, p)}, nil

	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "请指定要安装的插件")
	}
}

func (m *Manager) RemovePlugin(_ context.Context, req *hubv1.RemovePluginRequest) (*hubv1.RemovePluginResponse, error) {
	if isOfficial(req.Name) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "不能移除官方插件")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.thirdParty[req.Name]; !ok {
		return nil, connect.Errorf(connect.CodeNotFound, "找不到插件 %q", req.Name)
	}
	for _, mc := range m.channels {
		if mc.row.Plugin == req.Name {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "还有渠道在使用这个插件")
		}
	}
	if _, err := m.store.DeleteNotifyPlugin(req.Name); err != nil {
		return nil, err
	}
	delete(m.thirdParty, req.Name)
	m.thirdOrder = slices.DeleteFunc(m.thirdOrder, func(s string) bool { return s == req.Name })
	delete(m.infoCache, req.Name)
	return &hubv1.RemovePluginResponse{}, nil
}

func pluginToProto(info plugin.Info, official, installed bool, path string) *hubv1.NotifyPlugin {
	out := &hubv1.NotifyPlugin{
		Name:        info.Name,
		Title:       info.Title,
		Description: info.Description,
		Official:    official,
		Installed:   installed,
		Path:        path,
		Version:     info.Version,
		Capabilities: &hubv1.NotifyCapabilities{
			Receive: info.Caps.Receive,
			Edit:    info.Caps.Edit,
			BindQr:  info.Caps.BindQR,
			Window:  info.Caps.Window,
		},
	}
	for _, f := range info.Fields {
		pf := &hubv1.NotifyField{
			Key:          f.Key,
			Label:        f.Label,
			Type:         fieldTypeToProto(f.Type),
			Placeholder:  f.Placeholder,
			Help:         f.Help,
			DefaultValue: f.Default,
			Required:     f.Required,
			Advanced:     f.Advanced,
			ShowIfKey:    f.ShowIfKey,
			ShowIfValues: slices.Clone(f.ShowIfValues),
		}
		for _, opt := range f.Options {
			pf.Options = append(pf.Options, &hubv1.NotifyFieldOption{
				Value: opt.Value,
				Label: opt.Label,
			})
		}
		out.Fields = append(out.Fields, pf)
	}
	return out
}

func fieldTypeToProto(t plugin.FieldType) hubv1.NotifyFieldType {
	switch t {
	case plugin.FieldString:
		return hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_STRING
	case plugin.FieldSecret:
		return hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SECRET
	case plugin.FieldSelect:
		return hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SELECT
	case plugin.FieldText:
		return hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_TEXT
	default:
		return hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_UNSPECIFIED
	}
}
