<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.svg" />
    <img alt="Trizano Logo" src="docs/assets/logo-light.svg" width="96" />
  </picture>
</p>

<h1 align="center">Trizano</h1>

<p align="center">
  <strong>自托管的多机编码智能体工作台。</strong><br />
  一台常开机器做总控，把各台电脑、服务器上的 Claude Code、Codex、Pi、Antigravity、OpenCode、GitHub Copilot、Kimi Code、Grok Build、oh-my-pi、Hermes Agent、ZCode 以及自定义 ACP 智能体统一管起来，Web、桌面端和安卓手机随时同步指挥。
</p>

<p align="center">
  <a href="https://github.com/1molchuan/Trizano/releases"><img src="https://img.shields.io/github/v/release/1molchuan/Trizano?style=flat-square&color=6c56eb" alt="Release" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/1molchuan/Trizano?style=flat-square&color=d97757" alt="License" /></a>
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" />
  <img src="https://img.shields.io/badge/Clients-Web%20%7C%20Desktop%20%7C%20Android-3fc076?style=flat-square" alt="Clients: Web, Desktop, Android" />
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong>
  &nbsp;&nbsp;|&nbsp;&nbsp;
  <a href="#快速开始">快速开始</a> ·
  <a href="https://github.com/1molchuan/Trizano/wiki/Home-zh">Wiki</a> ·
  <a href="https://github.com/1molchuan/Trizano/releases">下载</a>
</p>

<p align="center">
  <img src="docs/assets/shots/session.png" alt="Trizano 主界面会话时间线" width="100%" />
  <br />
  <sub><em>名字和 Logo 取自正四面体 <code>CT₄</code> 分子：中心的碳原子是 Hub（<code>trizano-carbon</code>），四周的氚原子是分布在各台机器上的节点（<code>trizano-h3</code>）。</em></sub>
</p>

## 核心能力

<table>
  <tr>
    <td colspan="2" valign="top">
      <img src="docs/assets/shots/machines.png" alt="机器节点拓扑与实时主机监控" width="100%" />
      <p><strong>所有机器在一个侧栏里管</strong><br />
      <sub>本机、SSH 服务器、WSL 分发、Windows 原生主机，以及藏在 NAT 后主动连回来的反向节点，都在同一张拓扑里并实时展示 CPU、内存、网络和磁盘状态；远端节点程序由 Hub 自动安装和升级。</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/subagents.png" alt="跨节点委派子会话树与独立 Git Worktree" width="100%" />
      <p><strong>跨节点委派与子会话树</strong><br />
      <sub>智能体可以把子任务交给本机或其他机器上的另一个智能体，每个子会话在独立的 Git worktree 里并行干活，做完自动回报。</sub></p>
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/discussion.png" alt="多智能体讨论室配置界面" width="100%" />
      <p><strong>可编排的多智能体讨论室</strong><br />
      <sub>把任意受支持的智能体拉进同一个房间开会——支持委员会、正反方辩论、评审、淘汰赛，流程也能用 Starlark 脚本自己写。</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/ide.png" alt="内置 IDE 与审阅面板" width="100%" />
      <p><strong>内置 IDE 与独立审阅基线</strong><br />
      <sub>一键切进仿 Cursor 的 Monaco 工作台，按块审阅改动且不碰 <code>git stage</code>；自带 tmux 持久化终端、开发服务器预览与页面批注，以及托管无头浏览器。</sub></p>
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/git-graph.png" alt="带智能体标注的 Git 提交图与 Worktree 视图" width="100%" />
      <p><strong>Worktree 感知的 Git 提交图</strong><br />
      <sub>在会话时间线旁边直接看并行分支、各 worktree 状态以及每条分支正由哪个智能体负责。</sub></p>
    </td>
  </tr>
</table>

- **实时探测各家智能体能力**：模型、思考力度、Fast、权限模式都直接从各家 CLI 实时探测，不写死；也能随时在持久化终端里打开智能体自己的原版交互界面。
- **出门随时接手**：在电脑上发起的任务，出门后用手机继续看进度、发排队消息、中途插话或点批准。安卓端不依赖 Google 推送（GMS），后台照样收提醒，还能在通知栏里直接点允许或拒绝；也可以把提醒推到微信、飞书、Telegram 或 Webhook（Server酱、钉钉、企业微信群机器人等），在 IM 里点按钮或回复序号批准、引用回复追问；各渠道是按需下载的插件。
- **多入口容灾**：几台入口机器可以共用同一份加密名册，家里那台关机了，桌面端和安卓会自动切到备用入口继续用。
- **无密码安全登录**：浏览器用 passkey，桌面端和安卓用设备密钥；新设备接入时出 6 位配对码，在已登录设备点一下或在 Hub 终端敲一条命令就能批准。

## 支持的智能体与客户端

### 智能体

Trizano 直接调用各台机器上已经装好、登好账号的命令行工具，不代管你的模型账号，也不碰你的 API Key。

| 智能体 | CLI 命令 | 驱动协议 |
|---|---|---|
| **Claude Code** | `claude` | `stream-json` 加控制协议 |
| **Codex** | `codex` | `codex app-server` JSON-RPC |
| **Pi** | `pi` | 原生 JSONL RPC（`pi --mode rpc`） |
| **Antigravity** | `agy` | ACP（`agy acp`） |
| **OpenCode** | `opencode` | ACP（`opencode acp`） |
| **GitHub Copilot** | `copilot` | ACP（`copilot --acp`） |
| **Kimi Code** | `kimi` | ACP（`kimi acp`） |
| **Grok Build** | `grok` | ACP（`grok --no-auto-update agent stdio`） |
| **oh-my-pi** | `omp` | ACP（`omp acp`） |
| **Hermes Agent** | `hermes` | ACP（`hermes acp`） |
| **ZCode** | `zcode-acp-server` | ACP（`zcode-acp-server server`） |

也可以在设置里添加任意 ACP 智能体。会话可以分叉；发出去的消息可以改了重发或撤回，智能体那边的上下文跟着截断，还可以把那几轮改过的文件一起退回去，只在思考时按停止就直接撤回到输入框。CLI 自己留有历史记录的，还能把它导入进来接着聊。Claude Code 和 Codex 另外能显示账号额度，也能在一轮进行中插话。

### 客户端

| 客户端 | 平台与安装包 | 登录与容灾 | 特点 |
|---|---|---|---|
| **Web（浏览器）** | 现代浏览器（Chrome 132+、Safari 18.4+ 等） | WebAuthn passkey（绑定单域名） | 零安装，完整工作台（时间线、tmux 终端、审阅、IDE、最多 4 分屏、机器监控、用量统计），支持远端无头 Chromium 预览 |
| **桌面端（MyGo）** | macOS 13 及以上 Apple Silicon（`trizano-<ver>-arm64.dmg`）<br />Windows 10 及以上 x64（`trizano-setup-<ver>-amd64.exe`）<br />Linux x64，需 GTK 4.14 及以上，即 Debian 13 / Ubuntu 24.04 起（`.deb`、`.rpm`、`.tar.gz` + `install.sh`） | 本机 P-256 设备密钥 + 多入口自动切换 | 完整工作台，内置**本机独立端点**（进程内跑 Hub + 本机节点，开箱即用），支持系统托盘、原生通知和本地端口转发预览；界面由 MyGo 自己绘制（不起 WebView），与 Hub 在 `/native/` 提供给浏览器的是同一份代码 |
| **Android** | Android 12+ / API 31+（`trizano_<ver>_android.apk`，无 GMS） | 指纹硬件密钥 + 多入口自动切换 | 前台服务后台推送、**通知栏直接批准/拒绝**、发消息/排队/插话、编辑与撤回消息、讨论室、分叉与导入、只读看文件与 Diff、触控页面批注、机器与用量监控 |

## 架构一览

<p align="center">
  <img src="docs/assets/arch-zh.svg" alt="Trizano 架构图" width="96%" />
</p>

- **Hub（`trizano-carbon`）**只监听本机 `127.0.0.1`（默认端口 `47900`），外面用 Tailscale Serve、Cloudflare Tunnel 或 Caddy 套一层 HTTPS。它只管登录授权、API、网页和事件汇总，自己不跑智能体。
- **节点（`trizano-h3`）**跑在本机、SSH 服务器、WSL、Windows 或 NAT 后的反向节点机器上，负责智能体进程、终端、文件和 Git。
- **统一入口转发**：所有客户端只跟 Hub 说话，Hub 按路径前缀 `/nodes/{node}/` 把请求转给对应节点。详见 [架构总览](https://github.com/1molchuan/Trizano/wiki/Architecture-zh) 和 [网络拓扑与数据路径](https://github.com/1molchuan/Trizano/wiki/Network-Topology-zh)。

## 快速开始

先确认干活的机器上至少装好并登录了一个受支持的智能体 CLI（如 `claude`、`codex`、`pi`、`agy`、`opencode`、`copilot`、`kimi`、`grok`、`omp`、`hermes` 或 `zcode-acp-server`）。三条上手路径按需选一条，完整图文步骤见 [快速开始](https://github.com/1molchuan/Trizano/wiki/Getting-Started-zh)：

| 路径 | 适合谁 | 怎么开始 |
|---|---|---|
| **1. 单机体验** | 先在当前这台电脑上 1 分钟跑起来 | 去 [Releases](https://github.com/1molchuan/Trizano/releases) 下 MyGo 桌面端安装包，打开后选**「本机独立端点」**，自动在进程内启动 Hub 和本机节点并完成配对。 |
| **2. 常开 Hub / 反向节点** | 一台机器 24 小时在线，手机和浏览器随时管多台电脑 | 在 Linux 或 macOS 上执行：<br />`curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh \| sh`<br />按提示选择 Hub + 本机节点、纯入口、备用入口或反向节点，脚本会自动下载校验所需程序并进入配置向导（Windows 反向节点：`irm https://github.com/1molchuan/Trizano/releases/latest/download/setup.ps1 \| iex`）。详见 [部署与运维](https://github.com/1molchuan/Trizano/wiki/Deployment-zh)。 |
| **3. 连已有 Hub** | 已经有 Hub 了，再加浏览器、手机或桌面端 | 浏览器打开 Hub 地址（本机请用 `localhost`，不要用 `127.0.0.1`），或装 `trizano_<ver>_android.apk`，或在桌面端选**「连接已有 Hub」**。 |

第一台设备配对时，在 Hub 机器终端执行 `trizano-carbon approve <6 位码>` 放行；之后再加新设备，在任意已登录客户端上点一下批准就行。

## 文档导航

完整文档放在 [Trizano Wiki](https://github.com/1molchuan/Trizano/wiki/Home-zh)（源文件在仓库 [`docs/wiki/`](docs/wiki/)）。

| 读者角色 | 推荐页面 |
|---|---|
| **首次体验** | [快速开始](https://github.com/1molchuan/Trizano/wiki/Getting-Started-zh) · [核心概念](https://github.com/1molchuan/Trizano/wiki/Concepts-zh) |
| **日常使用** | [日常使用](https://github.com/1molchuan/Trizano/wiki/Daily-Use-zh) · [常见问题](https://github.com/1molchuan/Trizano/wiki/FAQ-zh) |
| **自托管部署** | [部署与运维](https://github.com/1molchuan/Trizano/wiki/Deployment-zh) · [网络拓扑与数据路径](https://github.com/1molchuan/Trizano/wiki/Network-Topology-zh) · [多入口与容灾](https://github.com/1molchuan/Trizano/wiki/Multi-Entry-zh) · [安全模型](https://github.com/1molchuan/Trizano/wiki/Security-zh) |
| **读代码与二次开发** | [架构总览](https://github.com/1molchuan/Trizano/wiki/Architecture-zh) · [事件同步](https://github.com/1molchuan/Trizano/wiki/Event-Sync-zh) · [节点内部机制](https://github.com/1molchuan/Trizano/wiki/Node-Internals-zh) · [节点工作台服务](https://github.com/1molchuan/Trizano/wiki/Node-Services-zh) · [智能体驱动](https://github.com/1molchuan/Trizano/wiki/Agent-Drivers-zh) · [多智能体编排](https://github.com/1molchuan/Trizano/wiki/Orchestration-zh) · [讨论室](https://github.com/1molchuan/Trizano/wiki/Discussion-Rooms-zh) · [客户端实现](https://github.com/1molchuan/Trizano/wiki/Client-Internals-zh) · [开发指南](https://github.com/1molchuan/Trizano/wiki/Development-zh) |
| **项目与社区** | [参与贡献](https://github.com/1molchuan/Trizano/wiki/Contributing-zh) · [项目现状与路线图](https://github.com/1molchuan/Trizano/wiki/Roadmap-zh) |

## 开发构建

<details>
<summary><strong>仓库结构与源码构建</strong>（Go 1.27、Node 24、pnpm 12、buf）</summary>

### 仓库结构

| 目录 | 内容 |
|---|---|
| `proto/` | 唯一的接口契约来源（Protobuf + Connect），`make gen` 生成 Go 和 TypeScript 代码 |
| `server/` | Go 后端：Hub（`cmd/trizano-carbon`、`hub/`）、节点（`cmd/trizano-h3`、`node/`）、智能体驱动（`node/driver/`） |
| `web/` | Web 客户端（React 19 + Vite + Tailwind v4），fork 自 t3code `v0.0.22` |
| `android/` | Kotlin + Jetpack Compose 原生安卓客户端 |
| `native/` | 原生客户端的界面与连接层（MyGo 1.0）；桌面窗口和 `/native/` 的浏览器版是同一份代码 |
| `desktop-go/` | 桌面端外壳（MyGo）：窗口、托盘、通知、自动更新，支持进程内跑 Hub |
| `deploy/` | Hub 与节点的 `launchd` / `systemd` 常驻服务模板 |
| `docs/` | Wiki 源文件（`docs/wiki/`）、图片资产（`docs/assets/`）和设计文档 |

### 常用命令

依赖 Go 1.27、Node 24、pnpm 12 和 `buf`；构建安卓另需 JDK 17 和 Android SDK。

```bash
pnpm install
make test       # go vet（含 GOOS=windows）、go test -race、web 类型检查
make dev        # 终端一：Hub 监听 127.0.0.1:47900 并拉起本机节点
make dev-web    # 终端二：Vite 监听 localhost:5733，把 API 代理给 Hub
make build      # 内嵌网页和原生浏览器版的 Hub、本机节点和 6 个平台的节点分发包，输出到 bin/
```

测试不调用真实智能体，用的是 `server/hub/testdata/` 里的假 CLI。`native/` 和 `desktop-go/` 两个模块各有自己的 `go vet` 与 `go test`（见开发指南），`make desktop-go` 出桌面安装包。改契约只改 `proto/`，再跑 `make gen` 并提交生成的代码，不要手改。更多见 [开发指南](https://github.com/1molchuan/Trizano/wiki/Development-zh)。

</details>

## 许可证与致谢

- **主协议**：本项目采用 [GNU Affero General Public License v3.0（AGPL-3.0）](LICENSE) 开源。
- **第三方代码与字体**：
  - `web/` 包含 fork 自 [pingdotgg/t3code](https://github.com/pingdotgg/t3code) 的 MIT 许可代码，见 [`web/LICENSE-t3code`](web/LICENSE-t3code)。
  - 内置字体位于 [`web/public/fonts/`](web/public/fonts/)：[Maple Mono](https://github.com/subframe7536/maple-font)（SIL OFL 1.1，[`LICENSE-MapleMono.txt`](web/public/fonts/LICENSE-MapleMono.txt)）与 Nerd Fonts Symbols（MIT，[`LICENSE-NerdFontsSymbols.txt`](web/public/fonts/LICENSE-NerdFontsSymbols.txt)）。
- **设计启发**：在架构与交互设计上受到 [t3code](https://github.com/pingdotgg/t3code)、[Paseo](https://github.com/getpaseo/paseo)、[Orca](https://github.com/stablyai/orca)、[CodexHost](https://github.com/BytePioneer-AI/codex-host) 和 Moshi 的启发。

## 友情链接

- [LINUX DO](https://linux.do)：新的理想型社区

---

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong>
</p>
