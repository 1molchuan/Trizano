package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	"github.com/1molchuan/trizano/server/hub"
	"github.com/1molchuan/trizano/server/internal/cliui"
	"github.com/1molchuan/trizano/server/internal/nodeauth"
	"github.com/1molchuan/trizano/server/internal/service"
	"github.com/1molchuan/trizano/server/internal/version"
)

type setupConfig struct {
	Role   string `json:"role"`
	Listen string `json:"listen"`
	Origin string `json:"origin,omitempty"`
}

func setupConfigPath(dataDir string) string {
	return filepath.Join(dataDir, "setup.json")
}

func loadSetupConfig(dataDir string) (setupConfig, bool) {
	data, err := os.ReadFile(setupConfigPath(dataDir))
	if err != nil {
		return setupConfig{}, false
	}
	var cfg setupConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return setupConfig{}, false
	}
	return cfg, true
}

func saveSetupConfig(dataDir string, cfg setupConfig) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return nodeauth.WriteFileAtomic(setupConfigPath(dataDir), data, 0o600)
}

func runSetup(defaultData string, args []string) error {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	roleFlag := fs.String("role", "", "role: hub, entry, or join")
	originFlag := fs.String("origin", "", "public https origin (e.g. https://code.example.com)")
	joinURLFlag := fs.String("join-url", "", "existing hub URL when --role=join")
	listenFlag := fs.String("listen", "127.0.0.1:47900", "local listen address")
	dataDir := fs.String("data", defaultData, "hub state directory")
	yes := fs.Bool("yes", false, "non-interactive mode using flags and defaults")
	fs.Parse(args)

	interactive := !*yes && cliui.Interactive()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if _, _, err := net.SplitHostPort(*listenFlag); err != nil {
		return fmt.Errorf("无效的 --listen 地址 %q: %w", *listenFlag, err)
	}

	cliui.Intro("Trizano Hub 配置向导", version.Version)

	// 1. Environment detection.
	cliui.Step("探测环境")
	hostname, _ := os.Hostname()
	cliui.Info("系统:     %s (%s/%s) · 主机 %s", osPrettyName(), runtime.GOOS, runtime.GOARCH, hostname)

	svcSt, svcErr := service.Query("trizano-carbon")
	if svcErr == nil {
		stateText := "未安装"
		if svcSt.Running {
			stateText = cliui.Green("运行中")
		} else if svcSt.Installed {
			stateText = "已安装（未运行）"
		}
		cliui.Info("服务管理: %s", stateText)
		if runtime.GOOS == "linux" && !svcSt.Linger {
			cliui.Warn("loginctl linger 未开启：退出 SSH 后后台服务可能停止")
			cliui.Warn("  建议安装后执行: sudo loginctl enable-linger %s", currentUsername())
		}
	} else {
		cliui.Warn("服务管理暂不可用: %v", svcErr)
	}

	tsDNS := detectTailscaleDNS(ctx)
	if tsDNS != "" {
		cliui.Info("Tailscale: %s %s", cliui.Green("已登录"), cliui.Dim("("+tsDNS+")"))
	} else {
		cliui.Info("Tailscale: %s", cliui.Dim("未登录或未安装"))
	}

	prevCfg, hasPrevCfg := loadSetupConfig(*dataDir)
	hasDB := fileExists(filepath.Join(*dataDir, "hub.db"))
	existing := hasPrevCfg || hasDB || (svcErr == nil && svcSt.Installed)
	if existing {
		cliui.Info("已有安装: %s", *dataDir)
	} else {
		cliui.Info("已有安装: %s", cliui.Dim("未检测到 "+*dataDir))
	}
	cliui.Blank()

	if existing && interactive {
		choice, err := cliui.Select("检测到已有安装，如何处理？", []cliui.Option{
			{Label: "更新并保留配置（默认）", Hint: "升级程序并重启服务，不改动域名、设备与节点"},
			{Label: "重新配置", Hint: "重新选择角色和 HTTPS 入口"},
			{Label: "退出"},
		}, 0)
		if err != nil {
			return err
		}
		switch choice {
		case 0:
			cfg := prevCfg
			if cfg.Role == "" {
				cfg.Role = "hub"
			}
			if cfg.Listen == "" {
				cfg.Listen = *listenFlag
			}
			return installAndVerifyHub(ctx, defaultData, *dataDir, cfg, interactive)
		case 2:
			cliui.Outro("已退出")
			return nil
		}
	}

	// 2. Role selection.
	roleVal := strings.TrimSpace(*roleFlag)
	if roleVal == "" {
		if interactive {
			idx, err := cliui.Select("这台机器要承担什么角色？", []cliui.Option{
				{Label: "Hub + 本机节点（推荐）", Hint: "管理网页与所有机器，本机也作为节点"},
				{Label: "纯入口", Hint: "仅运行管理入口，不启用本机节点"},
				{Label: "加入已有 Hub 作为备用入口", Hint: "多入口高可用，接入现有名册"},
			}, 0)
			if err != nil {
				return err
			}
			roleVal = []string{"hub", "entry", "join"}[idx]
		} else {
			roleVal = "hub"
		}
	}
	if roleVal != "hub" && roleVal != "entry" && roleVal != "join" {
		return fmt.Errorf("无效的角色 %q（可选: hub、entry、join）", roleVal)
	}

	// 3. HTTPS / origin configuration.
	_, port, _ := net.SplitHostPort(*listenFlag)
	originVal, err := resolveOrigin(ctx, *originFlag, port, tsDNS, interactive)
	if err != nil {
		return err
	}

	// 4. Join existing hub when role=join.
	if roleVal == "join" {
		joinURL := strings.TrimSpace(*joinURLFlag)
		if joinURL == "" {
			if !interactive {
				return errors.New("--role join 必须指定 --join-url")
			}
			joinURL, err = cliui.Input("输入已有 Hub 的地址", "", "https://hub.example.com", func(s string) error {
				_, err := nodeauth.NormalizeOrigin(s, false)
				return err
			})
			if err != nil {
				return err
			}
		}
		cliui.Step("加入已有 Hub 名册")
		if err := hub.JoinEntry(ctx, *dataDir, joinURL, originVal, os.Stdout); err != nil {
			return err
		}
		cliui.Blank()
	}

	cfg := setupConfig{Role: roleVal, Listen: *listenFlag, Origin: originVal}
	return installAndVerifyHub(ctx, defaultData, *dataDir, cfg, interactive)
}

func resolveOrigin(ctx context.Context, flagOrigin, port, tsDNS string, interactive bool) (string, error) {
	cliui.Step("HTTPS 入口配置")
	if strings.TrimSpace(flagOrigin) != "" {
		norm, err := nodeauth.NormalizeOrigin(flagOrigin, false)
		if err != nil {
			return "", err
		}
		cliui.Info("入口地址: %s", cliui.URL(norm))
		cliui.Blank()
		return norm, nil
	}
	if !interactive {
		cliui.Info("入口地址: http://localhost:%s %s", port, cliui.Dim("(未指定 --origin，仅本机访问)"))
		cliui.Blank()
		return "", nil
	}

	for {
		var opts []cliui.Option
		if tsDNS != "" {
			opts = append(opts, cliui.Option{Label: "自动配置 Tailscale Serve（推荐）", Hint: "https://" + tsDNS})
		}
		opts = append(opts,
			cliui.Option{Label: "手动填写已有 HTTPS 域名"},
			cliui.Option{Label: fmt.Sprintf("稍后再配（仅本机 http://localhost:%s）", port)},
		)
		idx, err := cliui.Select("选择 HTTPS 配置方式", opts, 0)
		if err != nil {
			return "", err
		}
		if tsDNS != "" && idx == 0 {
			cmd := exec.CommandContext(ctx, "tailscale", "serve", "--bg", "http://127.0.0.1:"+port)
			out, err := cmd.CombinedOutput()
			if err != nil {
				cliui.Fail("tailscale serve --bg http://127.0.0.1:%s 执行失败", port)
				if msg := strings.TrimSpace(string(out)); msg != "" {
					cliui.Info("%s", cliui.Dim(msg))
				}
				cliui.Warn("可在另一终端授权后重试: sudo tailscale set --operator=%s", currentUsername())
				cliui.Info("若 Tailnet 尚未开启 Serve: %s", cliui.URL("https://login.tailscale.com/f/serve"))
				cliui.Blank()
				continue
			}
			origin := "https://" + tsDNS
			cliui.Done("已执行 %s", cliui.Dim("tailscale serve --bg http://127.0.0.1:"+port))
			cliui.Info("入口地址: %s", cliui.URL(origin))
			cliui.Blank()
			return origin, nil
		}
		manualIdx := 0
		if tsDNS != "" {
			manualIdx = 1
		}
		if idx == manualIdx {
			raw, err := cliui.Input("输入对外 HTTPS 地址", "", "https://code.example.com", validateHTTPSOrigin)
			if err != nil {
				return "", err
			}
			norm, _ := nodeauth.NormalizeOrigin(raw, false)
			cliui.Info("入口地址: %s", cliui.URL(norm))
			cliui.Blank()
			return norm, nil
		}
		cliui.Info("入口地址: http://localhost:%s %s", port, cliui.Dim("(仅本机)"))
		cliui.Blank()
		return "", nil
	}
}

func validateHTTPSOrigin(raw string) error {
	norm, err := nodeauth.NormalizeOrigin(raw, false)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(norm, "https://") {
		return errors.New("必须为 https:// 开头的来源地址（不含路径，不支持明文 http）")
	}
	return nil
}

func installAndVerifyHub(ctx context.Context, defaultData, dataDir string, cfg setupConfig, interactive bool) error {
	cliui.Step("注册常驻服务")
	if err := saveSetupConfig(dataDir, cfg); err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	cliui.Done("配置已写入 %s", setupConfigPath(dataDir))

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	svcArgs := []string{"--listen", cfg.Listen}
	if dataDir != defaultData {
		svcArgs = append(svcArgs, "--data", dataDir)
	}
	if cfg.Origin != "" {
		svcArgs = append(svcArgs, "--origin", cfg.Origin)
	}
	if cfg.Role == "entry" || cfg.Role == "join" {
		svcArgs = append(svcArgs, "--no-local-node")
	}
	if err := service.Install(service.Unit{Name: "trizano-carbon", Exe: exe, Args: svcArgs}); err != nil {
		return err
	}
	cliui.Done("常驻服务已注册并启动")
	cliui.Blank()

	// Health checks.
	cliui.Step("健康检查")
	localURL := "http://" + cfg.Listen
	lat, _, err := waitProbeHub(ctx, localURL, 10*time.Second)
	if err != nil {
		return fmt.Errorf("本机端口 %s 健康检查失败: %w", localURL, err)
	}
	cliui.Done("本机监听  %s  %s %s", localURL, cliui.Green("200 OK"), cliui.Dim(fmt.Sprintf("(%d ms)", lat.Milliseconds())))

	_, port, _ := net.SplitHostPort(cfg.Listen)
	if cfg.Origin != "" && cfg.Origin != localURL && cfg.Origin != "http://localhost:"+port {
		lat, _, err := probeHub(ctx, cfg.Origin)
		if err != nil {
			cliui.Warn("外部入口 %s 暂不可达: %v", cfg.Origin, err)
		} else {
			cliui.Done("外部入口  %s  %s %s", cfg.Origin, cliui.Green("200 OK"), cliui.Dim(fmt.Sprintf("(%d ms)", lat.Milliseconds())))
		}
	}
	cliui.Blank()

	// First-device bootstrap pairing when the hub has 0 paired devices.
	devices, _ := adminClients(dataDir)
	list, err := waitListDevices(ctx, devices, 5*time.Second)
	if err != nil {
		return fmt.Errorf("读取设备列表失败: %w", err)
	}
	if len(list.Devices) == 0 {
		if err := bootstrapFirstDevice(ctx, devices, port, interactive); err != nil {
			return err
		}
	}

	cliui.Outro(cliui.Green("Hub 安装完成！") + "常用命令：")
	fmt.Printf("     查看巡检  %s\n", cliui.Bold("trizano-carbon status"))
	fmt.Printf("     查看日志  %s\n", cliui.Bold("trizano-carbon logs"))
	fmt.Printf("     卸载服务  %s %s\n", cliui.Bold("trizano-carbon service uninstall"), cliui.Dim("(保留 "+dataDir+" 数据)"))
	fmt.Printf("     %s\n", cliui.Dim("提示：之后配对新设备也可以走 6 位码批准。"))
	return nil
}

func adminClients(dataDir string) (hubv1connect.DeviceServiceClient, hubv1connect.NodeServiceClient) {
	socket := hub.AdminSocket(dataDir)
	httpClient := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}}
	c := connect.NewClient(connecthttp.NewTransport(httpClient, "http://hub"))
	return hubv1connect.NewDeviceServiceClient(c), hubv1connect.NewNodeServiceClient(c)
}

func waitListDevices(ctx context.Context, devices hubv1connect.DeviceServiceClient, timeout time.Duration) (*hubv1.ListDevicesResponse, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		res, err := devices.ListDevices(callCtx, &hubv1.ListDevicesRequest{})
		cancel()
		if err == nil {
			return res, nil
		}
		lastErr = err
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, lastErr
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func waitProbeHub(ctx context.Context, baseURL string, timeout time.Duration) (time.Duration, time.Time, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		lat, exp, err := probeHub(ctx, baseURL)
		if err == nil {
			return lat, exp, nil
		}
		lastErr = err
		if time.Now().After(deadline) || ctx.Err() != nil {
			return 0, time.Time{}, lastErr
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// probeHub calls public AuthService.Hello to verify reachability, latency, and
// TLS certificate expiry.
func probeHub(ctx context.Context, baseURL string) (time.Duration, time.Time, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	endpoint := strings.TrimRight(baseURL, "/") + "/" + hubv1connect.AuthServiceHelloProcedure
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, strings.NewReader("{}"))
	if err != nil {
		return 0, time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, time.Time{}, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()
	lat := time.Since(start)
	if resp.StatusCode != http.StatusOK {
		return lat, time.Time{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var expiry time.Time
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		expiry = resp.TLS.PeerCertificates[0].NotAfter
	}
	return lat, expiry, nil
}

func detectTailscaleDNS(ctx context.Context) string {
	tctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(tctx, "tailscale", "status", "--json").Output()
	if err != nil {
		return ""
	}
	var st struct {
		BackendState string `json:"BackendState"`
		Self         struct {
			DNSName string `json:"DNSName"`
		} `json:"Self"`
	}
	if err := json.Unmarshal(out, &st); err != nil || st.BackendState != "Running" {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSpace(st.Self.DNSName), ".")
}

func osPrettyName() string {
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/etc/os-release"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if val, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
					return strings.Trim(val, `"`)
				}
			}
		}
	}
	return runtime.GOOS
}

func currentUsername() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "$USER"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
