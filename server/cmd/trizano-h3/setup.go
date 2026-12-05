package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	"github.com/1molchuan/trizano/server/internal/cliui"
	"github.com/1molchuan/trizano/server/internal/nodeauth"
	"github.com/1molchuan/trizano/server/internal/service"
	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/node"
)

func runSetup(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	rootFlag := fs.String("root", "", "state directory (default ~/.trizano/node)")
	hubFlag := fs.String("hub", "", "hub origin URL (e.g. https://code.example.com)")
	titleFlag := fs.String("title", "", "display name for this node (default hostname)")
	yes := fs.Bool("yes", false, "non-interactive mode using flags and defaults")
	allowInsecureHTTP := fs.Bool("allow-insecure-http", false, "allow plain http:// URLs outside loopback")
	fs.Parse(args)

	interactive := !*yes && cliui.Interactive()

	defLayout, err := node.DefaultLayout()
	if err != nil {
		return err
	}
	layout := defLayout
	if *rootFlag != "" {
		if layout.Root, err = filepath.Abs(*rootFlag); err != nil {
			return err
		}
	}

	cliui.Intro("Trizano 反向节点配置向导", version.Version)

	existing, err := node.ReadEntries(layout)
	if err != nil {
		return fmt.Errorf("读取已有入口配置失败: %w", err)
	}

	// Handle already-bound node.
	if existing.Bootstrap.Origin != "" {
		fp := nodeauth.KeyFingerprint(existing.Bootstrap.PublicKey)
		cliui.Step("检测到已有节点绑定")
		cliui.Info("已钉住 Hub: %s %s", existing.Bootstrap.Origin, cliui.Dim("("+fp+")"))
		cliui.Info("节点 ID:    %s %s", existing.Bootstrap.NodeID, cliui.Dim("("+layout.Entries()+")"))
		cliui.Blank()

		if interactive {
			choice, err := cliui.Select("检测到已绑定 Hub，选择操作：", []cliui.Option{
				{Label: "保持绑定，仅修复并重启服务（默认）"},
				{Label: "更换 Hub（解除旧绑定并重新接入）"},
				{Label: "退出"},
			}, 0)
			if err != nil {
				return err
			}
			switch choice {
			case 0:
				return installAndWaitNode(ctx, layout, defLayout.Root)
			case 1:
				ok, err := cliui.Confirm("确认删除 "+layout.Entries()+" 并重新接入另一个 Hub？", false)
				if err != nil {
					return err
				}
				if !ok {
					cliui.Outro("已退出")
					return nil
				}
				if err := os.Remove(layout.Entries()); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			case 2:
				cliui.Outro("已退出")
				return nil
			}
		} else {
			if *hubFlag == "" {
				return installAndWaitNode(ctx, layout, defLayout.Root)
			}
			wantOrigin, err := node.ValidateHubURL(*hubFlag, *allowInsecureHTTP)
			if err != nil {
				return err
			}
			if wantOrigin == existing.Bootstrap.Origin {
				return installAndWaitNode(ctx, layout, defLayout.Root)
			}
			return fmt.Errorf("本机已绑定 Hub %s（%s）；如需更换 Hub，请先删除 %s", existing.Bootstrap.Origin, fp, layout.Entries())
		}
	}

	// Step 1: Resolve and probe Hub URL.
	origin, err := resolveAndProbeHub(ctx, *hubFlag, *allowInsecureHTTP, interactive)
	if err != nil {
		return err
	}

	// Step 2: Node title.
	hostname, err := os.Hostname()
	if err != nil {
		return fmt.Errorf("获取主机名失败: %w", err)
	}
	title := strings.TrimSpace(*titleFlag)
	if title == "" {
		if interactive {
			title, err = cliui.Input("节点显示名称", hostname, hostname, nil)
			if err != nil {
				return err
			}
		} else {
			title = hostname
		}
	}

	username := ""
	if u, err := user.Current(); err == nil {
		username = u.Username
	}

	// Step 3: Enroll with Hub (retrying on Enter if expired or denied).
	for {
		cliui.Step("正在等待 Hub 批准节点接入…")
		var spin *cliui.Spinner
		joinOut := io.Writer(os.Stdout)
		var onCode func(code, hubFP string)
		if interactive {
			joinOut = io.Discard
			onCode = func(code, hubFP string) {
				cliui.Info("Hub:      %s", origin)
				cliui.Info("Hub 指纹: %s", cliui.Yellow(hubFP))
				cliui.Info("节点名:   %s", title)
				cliui.Info("系统:     %s/%s (%s@%s)", runtime.GOOS, runtime.GOARCH, username, hostname)
				cliui.Info("验证码:   %s", cliui.Code(code))
				cliui.Blank()
				cliui.Info("请在 Web / 安卓端输入此 6 位验证码批准，或在 Hub 机器上运行：")
				cliui.Info("  %s", cliui.Bold("trizano-carbon approve "+code))
				cliui.Blank()
				spin = cliui.StartSpinner("正在等待 Hub 批准节点接入…")
			}
		}

		entries, err := node.Join(ctx, layout, node.JoinOptions{
			HubURL:            origin,
			Title:             title,
			AllowInsecureHTTP: *allowInsecureHTTP,
			Out:               joinOut,
			OnCode:            onCode,
		})
		if spin != nil {
			spin.Stop("")
		}
		if err != nil {
			if interactive && (errors.Is(err, node.ErrEnrollmentExpired) || errors.Is(err, node.ErrEnrollmentDenied)) {
				cliui.Fail("%s", err.Error())
				cliui.Blank()
				retry, werr := cliui.WaitEnterOrEsc("按 Enter 重新生成 6 位验证码，或按 Esc 退出")
				if werr != nil {
					return werr
				}
				if retry {
					cliui.Blank()
					continue
				}
				cliui.Outro("已退出")
				return nil
			}
			return err
		}

		if interactive {
			cliui.Done("注册成功！节点 ID: %s", entries.Bootstrap.NodeID)
			cliui.Done("配置已写入: %s", layout.Entries())
		}
		cliui.Blank()
		break
	}

	return installAndWaitNode(ctx, layout, defLayout.Root)
}

func resolveAndProbeHub(ctx context.Context, flagURL string, allowInsecureHTTP, interactive bool) (string, error) {
	cliui.Step("Hub 地址")
	raw := strings.TrimSpace(flagURL)
	for {
		if raw == "" {
			if !interactive {
				return "", errors.New("非交互模式必须通过 --hub 指定 Hub 地址")
			}
			var err error
			raw, err = cliui.Input("输入 Hub 地址", "", "https://code.example.com", func(s string) error {
				_, err := node.ValidateHubURL(s, allowInsecureHTTP)
				return err
			})
			if err != nil {
				return "", err
			}
		}
		origin, err := node.ValidateHubURL(raw, allowInsecureHTTP)
		if err != nil {
			if !interactive {
				return "", err
			}
			cliui.Fail("%s", err.Error())
			cliui.Blank()
			raw = ""
			continue
		}

		lat, err := probeHubHello(ctx, origin)
		if err != nil {
			if !interactive {
				return "", fmt.Errorf("无法连接 Hub %s: %w", origin, err)
			}
			cliui.Fail("无法连接 Hub %s: %v", origin, err)
			cliui.Blank()
			raw = ""
			continue
		}
		cliui.Info("%s", origin)
		cliui.Done("Hub 可达 %s", cliui.Dim(fmt.Sprintf("(%d ms)", lat.Milliseconds())))
		cliui.Blank()
		return origin, nil
	}
}

func probeHubHello(ctx context.Context, origin string) (time.Duration, error) {
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client := hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Timeout: 10 * time.Second}, origin)))
	nonce := nodeauth.RandomBytes(16)
	start := time.Now()
	res, err := client.Hello(callCtx, &hubv1.HelloRequest{Nonce: nonce})
	if err != nil {
		return 0, err
	}
	pub, err := nodeauth.ParseP256PublicKey(res.PublicKey)
	if err != nil {
		return 0, err
	}
	if !nodeauth.Verify(pub, nodeauth.HelloMessage(nonce, res.Timestamp), res.Signature) {
		return 0, errors.New("Hub 身份签名验证失败")
	}
	return time.Since(start), nil
}

func installAndWaitNode(ctx context.Context, layout node.Layout, defaultRoot string) error {
	cliui.Step("注册常驻服务并验证连回")
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	svcArgs := []string{"serve"}
	if layout.Root != defaultRoot {
		svcArgs = append(svcArgs, "--root", layout.Root)
	}
	if err := service.Install(service.Unit{Name: "trizano-h3", Exe: exe, Args: svcArgs}); err != nil {
		return err
	}
	cliui.Done("常驻服务已注册并启动")

	spin := cliui.StartSpinner("正在等待首次连回 Hub…")
	st, err := node.WaitConnected(ctx, layout, 30*time.Second)
	spin.Stop("")
	if err != nil {
		return fmt.Errorf("首次连回 Hub 失败: %w（可运行 trizano-h3 logs 排查）", err)
	}
	cliui.Done("首次连回 Hub 成功 %s", cliui.Dim("("+st.Origin+" · 节点 "+st.NodeID+")"))
	cliui.Blank()

	cliui.Outro(cliui.Green("节点已就绪！"))
	fmt.Printf("     查看日志  %s · 卸载服务  %s\n", cliui.Bold("trizano-h3 logs"), cliui.Bold("trizano-h3 service uninstall"))
	return nil
}
