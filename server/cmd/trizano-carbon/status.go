package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/internal/cliui"
	"github.com/1molchuan/trizano/server/internal/service"
	"github.com/1molchuan/trizano/server/internal/version"
)

type statusReport struct {
	Version        string         `json:"version"`
	DataDir        string         `json:"data_dir"`
	Role           string         `json:"role,omitempty"`
	Service        serviceReport  `json:"service"`
	Origin         string         `json:"origin,omitempty"`
	Listen         string         `json:"listen,omitempty"`
	HTTPSReachable *probeReport   `json:"https_reachable,omitempty"`
	PairedDevices  int            `json:"paired_devices"`
	DeviceTitles   []string       `json:"device_titles,omitempty"`
	Nodes          []nodeReport   `json:"nodes"`
	Warnings       []warningItem  `json:"warnings,omitempty"`
	RecentErrors   []errorItem    `json:"recent_errors,omitempty"`
}

type serviceReport struct {
	Installed     bool   `json:"installed"`
	Active        bool   `json:"active"`
	Path          string `json:"path,omitempty"`
	PID           int    `json:"pid,omitempty"`
	LingerEnabled bool   `json:"linger_enabled"`
	Error         string `json:"error,omitempty"`
}

type probeReport struct {
	OK         bool   `json:"ok"`
	LatencyMS  int64  `json:"latency_ms,omitempty"`
	TLSExpires string `json:"tls_expires,omitempty"`
	Error      string `json:"error,omitempty"`
}

type nodeReport struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	OS      string `json:"os,omitempty"`
	Arch    string `json:"arch,omitempty"`
	Version string `json:"version,omitempty"`
	Online  bool   `json:"online"`
	SeenAgo int64  `json:"seen_ago,omitempty"`
	Error   string `json:"error,omitempty"`
}

type warningItem struct {
	Code   string `json:"code"`
	Action string `json:"action,omitempty"`
}

type errorItem struct {
	Node string `json:"node,omitempty"`
	Msg  string `json:"msg"`
}

func runStatus(defaultData string, args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	dataDir := fs.String("data", defaultData, "hub state directory")
	asJSON := fs.Bool("json", false, "output JSON")
	fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, _ := loadSetupConfig(*dataDir)
	rep := statusReport{
		Version: version.Version,
		DataDir: *dataDir,
		Role:    cfg.Role,
		Origin:  cfg.Origin,
		Listen:  cfg.Listen,
		Nodes:   []nodeReport{},
	}
	if rep.Listen == "" {
		rep.Listen = "127.0.0.1:47900"
	}

	if b, err := os.ReadFile(filepath.Join(*dataDir, "hub.pid")); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			rep.Service.PID = pid
		}
	}

	if svcSt, err := service.Query("trizano-carbon"); err == nil {
		rep.Service.Installed = svcSt.Installed
		rep.Service.Active = svcSt.Running
		rep.Service.Path = svcSt.Path
		rep.Service.LingerEnabled = svcSt.Linger
		if runtime.GOOS == "linux" && !svcSt.Linger {
			rep.Warnings = append(rep.Warnings, warningItem{
				Code:   "LINGER_DISABLED",
				Action: "sudo loginctl enable-linger " + currentUsername(),
			})
		}
	} else {
		rep.Service.Error = err.Error()
	}

	devices, nodesClient := adminClients(*dataDir)
	var latestSeen time.Time
	if devRes, err := devices.ListDevices(ctx, &hubv1.ListDevicesRequest{}); err == nil {
		rep.Service.Active = true
		rep.PairedDevices = len(devRes.Devices)
		for _, d := range devRes.Devices {
			rep.DeviceTitles = append(rep.DeviceTitles, d.Title)
			if d.LastSeenTime != nil {
				if t := d.LastSeenTime.AsTime(); t.After(latestSeen) {
					latestSeen = t
				}
			}
		}
		if rep.Origin == "" {
			if entriesRes, err := devices.ListEntries(ctx, &hubv1.ListEntriesRequest{}); err == nil && len(entriesRes.Entries) > 0 {
				rep.Origin = entriesRes.Entries[0].Origin
			}
		}
		if nodeRes, err := nodesClient.ListNodes(ctx, &hubv1.ListNodesRequest{}); err == nil {
			for _, n := range nodeRes.Nodes {
				nr := nodeReport{
					Name:   n.Name,
					Title:  n.Title,
					Kind:   nodeKindString(n),
					Online: n.State == hubv1.NodeState_NODE_STATE_ONLINE,
					Error:  n.Error,
				}
				if n.Info != nil {
					nr.OS = n.Info.Os
					nr.Arch = n.Info.Arch
					nr.Version = n.Info.Version
				}
				if !nr.Online && n.LastSeenTime != nil {
					nr.SeenAgo = int64(time.Since(n.LastSeenTime.AsTime()).Seconds())
				}
				rep.Nodes = append(rep.Nodes, nr)
				if n.Error != "" {
					rep.RecentErrors = append(rep.RecentErrors, errorItem{Node: n.Title, Msg: n.Error})
				}
			}
		}
	} else {
		rep.RecentErrors = append(rep.RecentErrors, errorItem{Msg: "无法连接 hub admin.sock: " + err.Error()})
	}

	probeTarget := rep.Origin
	if probeTarget == "" && rep.Service.Active {
		probeTarget = "http://" + rep.Listen
	}
	if probeTarget != "" {
		lat, exp, err := probeHub(ctx, probeTarget)
		pr := &probeReport{OK: err == nil, LatencyMS: lat.Milliseconds()}
		if err != nil {
			pr.Error = err.Error()
		}
		if !exp.IsZero() {
			pr.TLSExpires = exp.Format("2006-01-02")
		}
		rep.HTTPSReachable = pr
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}

	printStatusHuman(rep, latestSeen)
	return nil
}

func printStatusHuman(rep statusReport, latestSeen time.Time) {
	fmt.Printf("\n%s  %s\n", cliui.Bold("Trizano Hub "+rep.Version), cliui.Dim("数据目录 "+rep.DataDir))
	fmt.Println(cliui.Dim(strings.Repeat("─", 72)))

	svcLine := cliui.Red("○ 未运行")
	if rep.Service.Active {
		svcLine = cliui.Green("● 运行中")
	}
	var svcMeta []string
	if rep.Service.PID > 0 && rep.Service.Active {
		svcMeta = append(svcMeta, fmt.Sprintf("pid %d", rep.Service.PID))
	}
	if rep.Service.Path != "" {
		svcMeta = append(svcMeta, rep.Service.Path)
	}
	if rep.Service.LingerEnabled && runtime.GOOS == "linux" {
		svcMeta = append(svcMeta, "linger 已开启")
	}
	if rep.Service.Error != "" && !rep.Service.Active {
		svcMeta = append(svcMeta, rep.Service.Error)
	}
	fmt.Printf("  %-10s %s  %s\n", "服务状态", svcLine, cliui.Dim(strings.Join(svcMeta, " · ")))
	for _, w := range rep.Warnings {
		fmt.Printf("  %-10s %s\n", "", cliui.Yellow(fmt.Sprintf("▲ [%s] 退出 SSH 后可能停止 → %s", w.Code, w.Action)))
	}

	if rep.Origin != "" {
		fmt.Printf("  %-10s %s  %s\n", "入口地址", cliui.URL(rep.Origin), cliui.Dim("→ "+rep.Listen))
	} else {
		fmt.Printf("  %-10s http://%s  %s\n", "入口地址", rep.Listen, cliui.Dim("(仅本机)"))
	}

	if rep.HTTPSReachable != nil {
		if rep.HTTPSReachable.OK {
			extra := fmt.Sprintf("%d ms", rep.HTTPSReachable.LatencyMS)
			if rep.HTTPSReachable.TLSExpires != "" {
				extra += " · TLS 证书有效至 " + rep.HTTPSReachable.TLSExpires
			}
			fmt.Printf("  %-10s %s  %s\n", "入口可达", cliui.Green("✓ 200 OK"), cliui.Dim(extra))
		} else {
			fmt.Printf("  %-10s %s\n", "入口可达", cliui.Red("✗ "+rep.HTTPSReachable.Error))
		}
	}

	devExtra := ""
	if len(rep.DeviceTitles) > 0 {
		parts := strings.Join(rep.DeviceTitles, " · ")
		if !latestSeen.IsZero() {
			parts += " · 最近活跃 " + formatAgo(time.Since(latestSeen))
		}
		devExtra = cliui.Dim("(" + parts + ")")
	}
	fmt.Printf("  %-10s %s  %s\n", "已配对设备", cliui.Bold(fmt.Sprintf("%d 台", rep.PairedDevices)), devExtra)

	online := 0
	for _, n := range rep.Nodes {
		if n.Online {
			online++
		}
	}
	fmt.Printf("\n%s %s\n", cliui.Bold("机器节点"), cliui.Dim(fmt.Sprintf("(%d/%d 在线)", online, len(rep.Nodes))))
	if len(rep.Nodes) == 0 {
		fmt.Printf("  %s\n", cliui.Dim("暂无节点"))
	} else {
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "  节点\t类型\t平台\t版本\t状态")
		for _, n := range rep.Nodes {
			dot := cliui.Dim("○")
			st := cliui.Red("离线")
			if n.Online {
				dot = cliui.Green("●")
				st = cliui.Green("在线")
			} else if n.SeenAgo > 0 {
				st = cliui.Red("离线 (" + formatAgo(time.Duration(n.SeenAgo)*time.Second) + ")")
			}
			plat := "—"
			if n.OS != "" {
				plat = n.OS + "/" + n.Arch
			}
			ver := n.Version
			if ver == "" {
				ver = "—"
			}
			fmt.Fprintf(tw, "  %s %s\t%s\t%s\t%s\t%s\n", dot, n.Title, nodeKindZH(n.Kind), plat, ver, st)
		}
		_ = tw.Flush()
	}

	fmt.Printf("\n%s\n", cliui.Bold("最近错误"))
	if len(rep.RecentErrors) == 0 {
		fmt.Printf("  %s\n", cliui.Green("无错误"))
	} else {
		for _, e := range rep.RecentErrors {
			if e.Node != "" {
				fmt.Printf("  %s  %s\n", cliui.Red("[node/"+e.Node+"]"), e.Msg)
			} else {
				fmt.Printf("  %s\n", cliui.Red(e.Msg))
			}
		}
	}
	fmt.Printf("\n%s\n", cliui.Dim("提示: 实时日志 trizano-carbon logs · JSON 输出加 --json"))
}

func nodeKindString(n *hubv1.Node) string {
	switch n.Kind {
	case hubv1.NodeKind_NODE_KIND_LOCAL:
		return "local"
	case hubv1.NodeKind_NODE_KIND_REVERSE:
		return "reverse"
	case hubv1.NodeKind_NODE_KIND_SSH:
		return "ssh"
	default:
		if n.EntryHost {
			return "local"
		}
		return "ssh"
	}
}

func nodeKindZH(k string) string {
	switch k {
	case "local":
		return "本机节点"
	case "reverse":
		return "反向节点"
	default:
		return "SSH 节点"
	}
}

func formatAgo(d time.Duration) string {
	if d < time.Minute {
		return "刚刚"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	}
	return fmt.Sprintf("%d 天前", int(d.Hours()/24))
}
