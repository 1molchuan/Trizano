package fixture

import (
	"context"
	"math"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// HubURL is where the fixture's hub is reached: over Tailscale.
const HubURL = "https://hub.example.ts.net"

// System is the SystemService of a node of the fixture's, served in process.
// GetHealth answers the node's sample; WatchHealth sends the history, the
// sample and, if asked, the detail, and then ends: the fixture's scopes run a
// call to its end before Do returns.
type System struct {
	nodev1connect.UnimplementedSystemServiceHandler
	// Watches are the WatchHealth requests, in order, and Polls counts the
	// GetHealth calls.
	Watches []*nodev1.WatchHealthRequest
	Polls   int
	// Fail is what WatchHealth fails with, nil to answer.
	Fail error
	// Health, History and Detail are what the node tells.
	Health  *nodev1.NodeHealth
	History []*nodev1.NodeHealth
	Detail  *nodev1.NodeHealthDetail

	client nodev1connect.SystemServiceClient
}

func newSystem(health *nodev1.NodeHealth, history []*nodev1.NodeHealth, detail *nodev1.NodeHealthDetail) *System {
	sys := &System{Health: health, History: history, Detail: detail}
	server := connect.NewServer()
	nodev1connect.RegisterSystemServiceHandler(server, sys)
	sys.client = nodev1connect.NewSystemServiceClient(connect.NewClient(connectinprocess.New(server)))
	return sys
}

func (sys *System) GetHealth(context.Context, *nodev1.GetHealthRequest) (*nodev1.GetHealthResponse, error) {
	sys.Polls++
	return &nodev1.GetHealthResponse{Health: sys.Health}, nil
}

func (sys *System) WatchHealth(_ context.Context, req *nodev1.WatchHealthRequest, st nodev1connect.SystemServiceWatchHealthServerStream) error {
	sys.Watches = append(sys.Watches, req)
	if sys.Fail != nil {
		return sys.Fail
	}
	res := &nodev1.WatchHealthResponse{Health: sys.Health, History: sys.History}
	if req.Detail {
		res.Detail = sys.Detail
	}
	return st.Send(res)
}

// SystemOf is the SystemService of a node of the fixture's actions.
func SystemOf(act state.Actions, node string) *System { return act.(*actions).systems[node] }

// gib is a GiB in bytes.
const gib = 1 << 30

// sample is a node's health: CPU and memory in percent of 16 GiB.
func sample(cpu, mem float64, uptime uint64) *nodev1.NodeHealth {
	return &nodev1.NodeHealth{
		CpuPercent: cpu, MemTotalBytes: 16 * gib, MemUsedBytes: uint64(mem / 100 * 16 * gib), UptimeSeconds: uptime,
	}
}

// history is 150 samples of a node that works in waves, the last the one
// given, and every one carrying what the charts draw.
func history(last *nodev1.NodeHealth, cpu, mem, rx, tx float64) []*nodev1.NodeHealth {
	var out []*nodev1.NodeHealth
	for i := range 149 {
		f := float64(i)
		out = append(out, &nodev1.NodeHealth{
			CpuPercent:   max(0, cpu+cpu*0.6*math.Sin(f/9)+cpu*0.3*math.Sin(f/2.3)),
			MemUsedBytes: uint64((mem + 4*math.Sin(f/23)) / 100 * float64(last.MemTotalBytes)), MemTotalBytes: last.MemTotalBytes,
			NetRxBytesPerSec: max(0, rx+rx*0.8*math.Sin(f/5)), NetTxBytesPerSec: max(0, tx+tx*0.7*math.Cos(f/7)),
		})
	}
	return append(out, last)
}

// machines gives the nodes their kinds, their machines and what their
// SystemService tells: the hub's Mac (local), a VPS over SSH waiting for an
// update, a reverse node at home that is offline, and a Windows PC over SSH
// with a WSL distribution of it, both connecting.
func (a *actions) machines(mac, vps, home *state.Node, now time.Time) []*state.Node {
	macHealth := sample(23.4, 61.2, 21*86400+22*3600+39*60)
	macHealth.Load_1M, macHealth.Load_5M, macHealth.Load_15M = 2.31, 2.08, 1.97
	macHealth.SwapTotalBytes, macHealth.SwapUsedBytes = 4*gib, gib+gib/2
	macHealth.ProcessCount = 612
	macHealth.CpuCorePercents = []float64{41, 35.5, 28, 22, 18.4, 12, 9, 6.5, 3, 0}
	macHealth.NetRxBytesPerSec, macHealth.NetTxBytesPerSec = 90316.8, 14745.6
	macHealth.MemAvailableBytes, macHealth.MemCachedBytes = 6*gib+gib/5, 3*gib+gib/2
	macHealth.DiskTotalBytes, macHealth.DiskUsedBytes = 460*gib, 226*gib
	vpsHealth := sample(91.6, 78.3, 86400*3+3600*5)
	vpsHealth.MemTotalBytes, vpsHealth.MemUsedBytes = 4*gib, 783*4*gib/1000
	vpsHealth.Load_1M, vpsHealth.Load_5M, vpsHealth.Load_15M = 3.62, 3.4, 2.95
	vpsHealth.ProcessCount = 143
	vpsHealth.CpuCorePercents = []float64{96, 92.5, 89, 88.9}
	vpsHealth.NetRxBytesPerSec, vpsHealth.NetTxBytesPerSec = 1468006, 524288
	vpsHealth.MemAvailableBytes, vpsHealth.MemBuffersBytes, vpsHealth.MemCachedBytes = 870*1024*1024, 96*1024*1024, 562*1024*1024
	vpsHealth.DiskTotalBytes, vpsHealth.DiskUsedBytes = 80*gib, 52*gib
	a.systems = map[string]*System{
		"mac-mini": newSystem(macHealth, history(macHealth, 23, 61, 90000, 15000), &nodev1.NodeHealthDetail{
			NetInterfaces: []*nodev1.NetInterface{{Name: "en0", RxBytesPerSec: 88473.6, TxBytesPerSec: 14336}, {Name: "utun4", RxBytesPerSec: 1843.2, TxBytesPerSec: 409.6}},
			Disks:         []*nodev1.DiskUsage{{Mount: "/", UsedBytes: 226 * gib, AvailBytes: 234 * gib, TotalBytes: 460 * gib}, {Mount: "/Volumes/Backup", UsedBytes: 1700 * gib, AvailBytes: 162 * gib, TotalBytes: 1862 * gib}},
			TopCpu:        []*nodev1.ProcessUsage{{Name: "claude", Count: 3, CpuPercent: 12.4, RssBytes: 812 * 1024 * 1024}, {Name: "trizano-h3", Count: 1, CpuPercent: 3.1, RssBytes: 96 * 1024 * 1024}, {Name: "WindowServer", Count: 1, CpuPercent: 2.6, RssBytes: 410 * 1024 * 1024}},
			TopMem:        []*nodev1.ProcessUsage{{Name: "claude", Count: 3, CpuPercent: 12.4, RssBytes: 812 * 1024 * 1024}, {Name: "Safari", Count: 7, CpuPercent: 1.2, RssBytes: 1536 * 1024 * 1024}},
		}),
		"vps": newSystem(vpsHealth, history(vpsHealth, 80, 75, 1400000, 500000), &nodev1.NodeHealthDetail{
			NetInterfaces: []*nodev1.NetInterface{{Name: "eth0", RxBytesPerSec: 1468006, TxBytesPerSec: 524288}},
			Disks:         []*nodev1.DiskUsage{{Mount: "/", UsedBytes: 52 * gib, AvailBytes: 28 * gib, TotalBytes: 80 * gib}},
			TopCpu:        []*nodev1.ProcessUsage{{Name: "node", Count: 4, CpuPercent: 61.2, RssBytes: 1200 * 1024 * 1024}, {Name: "postgres", Count: 9, CpuPercent: 18.7, RssBytes: 640 * 1024 * 1024}},
			TopMem:        []*nodev1.ProcessUsage{{Name: "node", Count: 4, CpuPercent: 61.2, RssBytes: 1200 * 1024 * 1024}, {Name: "postgres", Count: 9, CpuPercent: 18.7, RssBytes: 640 * 1024 * 1024}},
		}),
		"home":   newSystem(nil, nil, nil),
		"win":    newSystem(nil, nil, nil),
		"ubuntu": newSystem(nil, nil, nil),
	}

	mac.Info.Set(&hubv1.Node{
		Name: "nodes/mac-mini", Title: "Mac mini", State: hubv1.NodeState_NODE_STATE_ONLINE, Kind: hubv1.NodeKind_NODE_KIND_LOCAL, Transport: "local", EntryHost: true,
		Info: &nodev1.NodeInfo{
			Version: "0.13.0", Hostname: "mac-mini.local", Os: "darwin", Arch: "arm64", User: "me", Kernel: "Darwin 25.1.0", OsName: "macOS 26.1",
			CpuModel: "Apple M4", CpuCores: 10, Health: macHealth,
		},
	})
	vps.Info.Set(&hubv1.Node{
		Name: "nodes/vps", Title: "VPS", State: hubv1.NodeState_NODE_STATE_ONLINE, Kind: hubv1.NodeKind_NODE_KIND_SSH, Transport: "ssh vps", SshHost: "vps",
		PendingBuild: "3f2a9c1d0e4b",
		Info: &nodev1.NodeInfo{
			Version: "0.12.0", Hostname: "vps-hk", Os: "linux", Arch: "amd64", User: "root", Kernel: "Linux 6.12.48+deb13-amd64", OsName: "Debian GNU/Linux 13",
			CpuModel: "AMD EPYC 9B45 128-Core Processor", CpuCores: 4, Health: vpsHealth,
		},
	})
	home.Info.Set(&hubv1.Node{
		Name: "nodes/home", Title: "家里电脑", State: hubv1.NodeState_NODE_STATE_OFFLINE, Kind: hubv1.NodeKind_NODE_KIND_REVERSE, Transport: "reverse",
		KeyFingerprint: "sha256:9f2c41d07ab3", LastSeenTime: timestamppb.New(now.Add(-3 * time.Hour)),
	})
	// Neither is online, so that the views of the other packages see the
	// machines online they did.
	win := state.NewNode("win", &hubv1.Node{
		Name: "nodes/win", Title: "Windows 台式机", State: hubv1.NodeState_NODE_STATE_CONNECTING, Kind: hubv1.NodeKind_NODE_KIND_SSH,
		Transport: "ssh win-pc", SshHost: "win-pc", Phase: "正在探测 Windows",
	})
	ubuntu := state.NewNode("ubuntu", &hubv1.Node{
		Name: "nodes/ubuntu", Title: "Ubuntu (WSL)", State: hubv1.NodeState_NODE_STATE_CONNECTING, Kind: hubv1.NodeKind_NODE_KIND_SSH,
		Transport: "ssh win-pc wsl Ubuntu-24.04", SshHost: "win-pc", WslDistro: "Ubuntu-24.04", Phase: "正在安装节点程序",
	})
	return []*state.Node{win, ubuntu}
}
