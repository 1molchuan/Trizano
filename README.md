# Trizano

多设备、多会话、多智能体的统一 AI 编程工作台（Logo 取自正四面体 `CT₄` 分子构型：中心 `C` 代表人与中枢，四周 4 个氚原子 `T` 代表协同的分布式多机节点）。桌面端（Tauri v2，支持「本机独立端点衍生本地 Web」与「同步远端 Hub」双模式）、浏览器 Web 端与 Kotlin 原生安卓客户端实时同步，统一驱动 Claude Code、Codex、Antigravity、Gemini CLI、OpenCode 等智能体。

当前状态：本机与 SSH 多机节点、Claude / Codex / ACP（Antigravity、Gemini CLI、OpenCode、Copilot）驱动、Web 面板与终端、设备配对与 passkey 登录、Kotlin 原生安卓客户端（含后台通知与通知内批准）已可用；任一智能体也可以直接在终端里打开它自己的原生界面，进度见[里程碑](docs/tech-route.md#12-里程碑)。

![会话界面](docs/screenshots/m1-session.png)

## 文档

- [docs/demand.txt](docs/demand.txt)：原始需求
- [docs/tech-route.md](docs/tech-route.md)：技术路线（架构、关键决策、协议、授权、里程碑）
- [docs/references.md](docs/references.md)：参考仓库调研（借鉴点、许可证窗口、fork 基点）

## 组成

| 目录 | 语言 | 说明 |
|---|---|---|
| `proto/` | Protobuf | 唯一的契约来源，`make gen` 生成 Go 和 TS 代码 |
| `server/cmd/molchuan` | Go | hub：Web 界面、hub API、把 `/nodes/{node}/` 代理到节点、合并各节点事件流 |
| `server/cmd/molchuan-node` | Go | node：每台机器一个守护进程，监听 unix socket；`attach` 子命令把 stdio 接到守护进程，没在运行就先拉起 |
| `server/node/driver/*` | Go | 智能体驱动：`claude`（stream-json 控制协议）、`codex`（app-server JSON-RPC）、`acp`（Agent Client Protocol） |
| `server/node/terminal` | Go | 终端：PTY 上的登录 shell，快照加实时输出，多客户端同时接入 |
| `server/hub/auth` | Go | 授权：hub 身份密钥、设备配对审批、passkey 与设备密钥登录、token、吊销 |
| `android/` | Kotlin / Compose | 安卓原生客户端：设备密钥加指纹登录，同步、会话、批准、设备管理 |
| `web/` | TypeScript / React | Web 客户端，fork 自 t3code `v0.0.22`，保留其设计系统 |
| `packages/proto-ts` | TypeScript | 生成的 TS 契约代码 |

## 开发

依赖：Go 1.27、Node 24、pnpm 12、buf。

```bash
pnpm install
```

```bash
make test
```

开发时开两个终端：一个跑 hub（`127.0.0.1:47900`，自动拉起本机节点），一个跑 Vite（`http://localhost:5733`，API 代理到 hub）。

```bash
make dev
```

```bash
make dev-web
```

构建内嵌 Web 界面的 hub 和节点二进制，输出到 `bin/`：

```bash
make build
```

```bash
bin/molchuan
```

然后打开 `http://localhost:47900`（passkey 不能绑在 IP 上，所以不要用 `127.0.0.1`）。第一次打开时点「配对这台设备」，浏览器会创建 passkey 并显示一个 6 位码，在 hub 所在的机器上批准它：

```bash
bin/molchuan approve 123456
```

之后新设备可以在已登录的浏览器里直接批准。`bin/molchuan devices` 列出已配对的设备，`bin/molchuan revoke <设备>` 移除设备并立即断开它的连接。

从其他电脑访问时，用 Cloudflare Tunnel、Tailscale Serve 或反向代理给 `127.0.0.1:47900` 套上 HTTPS，并把对外地址告诉 hub：

```bash
bin/molchuan --origin https://code.example.com
```

智能体用的是各台机器上已安装、已登录的 `claude`、`codex`、`agy`、`gemini`、`opencode`、`copilot` 命令。

## 安卓客户端

依赖：JDK 17、Android SDK（设置 `ANDROID_HOME`，或在 `android/local.properties` 写 `sdk.dir`）。构建开启 R8 缩减的安装包，输出 `android/app/build/outputs/apk/release/app-release.apk`：

```bash
make android
```

App 里填 hub 的对外地址（如 `https://code.example.com`），用指纹或锁屏确认后会显示 6 位码，在 hub 上批准：

```bash
bin/molchuan approve 123456
```

用 Kotlin 客户端驱动真实 hub 的契约测试（先 `make build`）：

```bash
make android-test
```

## 参考仓库

运行下面这组命令，把参考仓库克隆到 `references/`（已 gitignore）。`ccd-android` 是私有库，需要先用 `gh auth login` 登录：

```bash
mkdir -p references && cd references
gh repo clone 1molchuan/ccd-android
git clone --filter=blob:none https://github.com/getpaseo/paseo.git
git clone --filter=blob:none https://github.com/stablyai/orca.git
git clone --filter=blob:none https://github.com/pingdotgg/t3code.git
```

## 许可

`web/` 包含 fork 自 [pingdotgg/t3code](https://github.com/pingdotgg/t3code) 的代码，其 MIT 许可声明见 [web/LICENSE-t3code](web/LICENSE-t3code)。
