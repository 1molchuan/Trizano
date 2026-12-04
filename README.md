# Trizano

自托管的多机编码智能体工作台。一台常开的机器跑 hub，各台电脑、服务器、WSL 和 Windows 主机各跑一个节点；Claude Code、Codex、Antigravity、OpenCode、GitHub Copilot 在节点上干活，你用浏览器、安卓手机或桌面端随时随地统一指挥，各端实时同步。

名字和 Logo 取自正四面体 `CT₄` 分子：中心的碳原子代表人与中枢（hub），四周的氚原子代表分布在各处、协同工作的节点。

**完整文档见 [Wiki](https://github.com/1molchuan/Trizano/wiki)**（源文件在 [`docs/wiki/`](docs/wiki/Home.md)）。

## 能做什么

- **一处管所有机器**：本机、SSH 服务器、WSL 分发、Windows 原生主机，以及藏在 NAT 后、主动连回来的机器，都在同一个侧栏里。远端节点程序由 hub 自动安装和升级。
- **统一驾驶各家智能体**：模型、思考力度、Fast、权限模式都从各家 CLI 实时探测，不写死。也可以在终端里直接打开智能体自己的原生界面。
- **随时接手**：在电脑上发起的会话，出门后用手机继续；批准、提问、排队消息、中途插话各端同步。安卓不依赖 Google 推送，后台照样收通知、在通知里直接批准。
- **工作台**：终端（tmux 持久化）、文件与 diff、独立于 git 暂存区的审阅基线、Git worktree 视图、仿 Cursor 的 IDE 窗口、开发服务器预览与页面批注、托管浏览器、机器监控、用量与订阅额度统计。
- **多智能体协作**：智能体可以把子任务委派给本机或其他机器上的另一个智能体，完成后自动回报；讨论室让几个智能体按脚本化流程讨论同一个问题（委员会、正反方辩论、评审、淘汰赛等），流程可以自己写。
- **多入口容灾**：可以有好几台入口机器共用一份名册，家里那台关机了，客户端自动切到另一台继续用。
- **登录**：浏览器用 passkey，安卓和桌面端用设备密钥；新设备要由已登录的设备或命令行批准 6 位配对码。

## 架构一览

```mermaid
flowchart LR
    subgraph C["客户端"]
        W["浏览器"]
        A["安卓"]
        D["桌面端"]
    end
    P["HTTPS（Tailscale Serve / Cloudflare Tunnel / Caddy）"]
    H["hub：127.0.0.1:47900"]
    subgraph N["节点"]
        N1["本机"]
        N2["SSH / WSL / Windows"]
        N3["反向节点（NAT 后）"]
    end
    W --> P
    A --> P
    D --> P
    P --> H
    H -->|"attach 的 stdio"| N1
    H -->|"ssh 的 stdio"| N2
    N3 -->|"出站 WebSocket"| H
```

hub 只监听本机回环地址，负责登录授权、API、网页和事件汇总，自己不跑智能体。节点负责智能体进程、终端、文件和 git。客户端只和 hub 通信，hub 按路径前缀 `/nodes/{node}/` 把请求转给对应节点。详见 Wiki 的 [网络拓扑与数据路径](docs/wiki/Network-Topology.md) 和 [架构总览](docs/wiki/Architecture.md)。

## 快速开始

三条上手路径，按需选一条（详细步骤见 [快速开始](docs/wiki/Getting-Started.md)）：

1. **只在这台电脑上用**：从 [Releases](https://github.com/1molchuan/Trizano/releases) 下载桌面端安装包，选「本机独立端点」。它会在进程内跑 hub 和本机节点，并自动完成配对。
2. **一台常开机器做 hub，浏览器和手机随时访问**：在那台机器上部署 `trizano-carbon`（launchd / systemd 模板在 [`deploy/`](deploy/README.md)），用 Tailscale Serve 或 Cloudflare Tunnel 套上 HTTPS，并用 `--origin` 声明对外地址，然后在网页上把其他机器添加为节点。见 [部署与运维](docs/wiki/Deployment.md)。
3. **已经有 hub**：浏览器打开 hub 地址配对（本机访问要用 `localhost`，不能用 `127.0.0.1`），或安装 Releases 里的安卓 APK、用桌面端的 remote 模式。第一台设备在 hub 上运行 `trizano-carbon approve <6 位码>` 批准，之后的设备在已登录的设备上点批准即可。

智能体用的是各台机器上已安装、已登录的 `claude`、`codex`、`agy`、`opencode`、`copilot` 命令，Trizano 不代管账号。

## 仓库结构

| 目录 | 内容 |
|---|---|
| `proto/` | 唯一的契约来源（Protobuf + Connect），`make gen` 生成 Go 和 TS 代码 |
| `server/` | Go：hub（`cmd/trizano-carbon`、`hub/`）、节点（`cmd/trizano-h3`、`node/`）、智能体驱动（`node/driver/`） |
| `web/` | Web 客户端（React 19 + Vite + Tailwind v4），fork 自 t3code `v0.0.22` |
| `android/` | Kotlin + Compose 原生安卓客户端 |
| `desktop-go/` | 默认桌面端（MyGo），内嵌同一份网页，可在进程内跑 hub |
| `desktop/` | 备用桌面端（Tauri v2） |
| `deploy/` | hub 与节点的 launchd / systemd 常驻模板 |
| `docs/` | Wiki 源文件（`docs/wiki/`）和设计文档（`docs/tech-route.md` 等） |

## 开发

依赖 Go 1.27、Node 24、pnpm 12、buf；安卓另需 JDK 17 和 Android SDK。

```bash
pnpm install
make test       # go vet（含 GOOS=windows）、go test -race、web 类型检查
make dev        # 终端一：hub 监听 127.0.0.1:47900 并拉起本机节点
make dev-web    # 终端二：Vite 监听 localhost:5733，API 代理给 hub
make build      # 内嵌网页的 hub、本机节点和 6 个平台的节点分发包，输出到 bin/
```

测试不调用真实智能体，用的是 `server/hub/testdata/` 里的假 CLI。改契约只改 `proto/`，再运行 `make gen`；生成的代码会提交，不要手改。更多见 [开发指南](docs/wiki/Development.md)。

## 许可

`web/` 包含 fork 自 [pingdotgg/t3code](https://github.com/pingdotgg/t3code) 的代码，其 MIT 许可声明见 [web/LICENSE-t3code](web/LICENSE-t3code)。
