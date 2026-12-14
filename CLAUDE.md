# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 项目

Trizano（GitHub 仓库 `1molchuan/Trizano`，Go 模块路径仍是 `github.com/1molchuan/trizano`）：一台常开的 hub 统一管理多台机器上的编码智能体（Claude Code、Codex，以及走 ACP 的 agy、opencode、copilot 等），客户端有 Web、Kotlin 原生安卓和 MyGo 桌面端（`desktop-go/`），各端实时同步。

命名：hub 程序叫 `trizano-carbon`，节点程序叫 `trizano-h3`，数据目录 `~/.trizano/{hub,node}`，环境变量 `TRIZANO_*`，proto 包 `trizano.*.v1`，Go 模块 `github.com/1molchuan/trizano`，npm 作用域 `@trizano/*`，HTTP 头 `X-Trizano-*`，签名域串 `trizano-*-v1`。v0.10.0 起协议层也不再用旧名 molchuan（来龙去脉见 `docs/plans/rename-molchuan.md`）；只保留 `top.onemolchuan.*` 命名空间（安卓 applicationId、桌面端数据目录、launchd 标签，改了要重装安卓 App、迁移桌面端数据）和 GitHub 账号名 `1molchuan`。

设计文档在 `docs/tech-route.md`（按 v0.8.0 修订），包括关键决策、各服务的 RPC 列表、驱动层、多智能体编排、授权和里程碑。面向使用者和开发者的说明在 wiki，源文件是 `docs/wiki/*.md`（英文页用默认文件名，中文页加 `-zh` 后缀；图片在 `docs/assets/`，页面里写 `../assets/…`），用 `scripts/publish-wiki.sh` 连图片一起推送到 GitHub wiki。改了架构、加了大功能或改了用户能看到的行为时，同步更新这两处。`README.md`（英文）和 `README.zh-CN.md`（中文）章节一一对应，改一份就同步另一份。项目以 AGPL-3.0 开源（`LICENSE`），`web/` 里 t3code 的代码保留其 MIT 声明（`web/LICENSE-t3code`）。

设计文档、中文 wiki、UI 文案和面向用户的错误信息用中文，英文 README 和英文 wiki 用英文；代码注释和 commit message 用英文，commit 用 Conventional Commits（如 `feat(approval): ...`）。

## 命令

`go`、`pnpm`、`buf` 和 protoc 插件都不在默认 PATH 上。Makefile 会自己加上；直接调用时先执行：

```bash
export PATH=/usr/local/go/bin:$HOME/go/bin:/opt/node24/bin:$PATH
```

| 命令 | 作用 |
|---|---|
| `pnpm install` | 安装 workspace（`web`、`packages/proto-ts`）的依赖 |
| `make gen` | `buf lint` 加 `buf generate`：从 `proto/` 生成 `server/gen`（Go + connect-go）和 `packages/proto-ts/src/gen`（TS）。生成的代码会提交，不要手改 |
| `make test` | 依次跑 `go vet`、`GOOS=windows go vet`、`TRIZANO_TEST_SSHD=1 go test -race ./...`（会起一个临时 sshd）和 web 的 `tsc --noEmit`；不含 `native` 和 `desktop-go`（它们的 vet 和 test 在 CI 的 `desktop-go.yml` 里跑） |
| `make dev` 和 `make dev-web` | 开两个终端分别跑：hub 监听 `127.0.0.1:47900` 并拉起本机 node；Vite 监听 `localhost:5733`，把 `/trizano.hub.v1.*` 和 `/nodes/` 代理给 hub |
| `make build` | 构建 web 和原生的浏览器版（`/native/`）并内嵌进 hub（`-tags embedweb`），另外构建本机 node、六个平台（linux、darwin、windows × amd64、arm64）的 `bin/dist/trizano-h3_<os>_<arch>`，以及本机的通知插件 `bin/plugins/`（`make dev` 用 `--notify-plugins` 指向它） |
| `make native-web` / `make desktop-go` | 前者只出两个网页端（旧网页加 `/native/`）；后者在它之后出桌面安装包，`DESKTOP_PLATFORM=linux/amd64,windows/amd64` 交叉打包 |
| `make android` / `make android-test` | 构建安卓 release APK。`android-test` 先跑 `make build`，再用 Kotlin 客户端驱动 `bin/trizano-carbon` 跑契约测试（`HubContractTest`） |

单独跑一部分测试：

```bash
cd server && go test -race -run TestSessionThroughHub ./hub/          # 经 hub 的端到端测试
cd server && go test -run TestName ./node/driver/claude/
pnpm --filter @trizano/web test                                       # vitest，不在 make test 里
pnpm --filter @trizano/web exec vitest run src/lib/diff.test.ts
cd android && ./gradlew :app:testDebugUnitTest --tests '*AgentBrandTest'
```

- 测试不调用真实的智能体。`server/hub/testdata/{fakeclaude,fakecodex,fakeacp}` 是假 CLI，测试会把它们 `go build` 成 `claude`、`codex`、`opencode` 等，放到 PATH 最前面。`fakewsl` 和 `fakepowershell` 冒充 Windows 上的 `wsl.exe` 和 PowerShell，WSL 节点的端到端测试（`hub/wsl_e2e_test.go`）靠它们在 Linux 上跑。`TestSSHNode` 和 `TestSSHWSLNode` 只在 `TRIZANO_TEST_SSHD=1` 时运行。
- `make test` 还跑 `GOOS=windows go vet ./...`。只能在 Unix 上跑的测试代码放进 `*_unix_test.go`（`//go:build !windows`）。
- `node/driver/claude` 的测试默认以非 root 身份运行（`TestMain` 里设了 `asRoot = false`），root 运行 Claude Code 的分支由 `TestRoot` 覆盖。
- 不带 `embedweb` 构建的 hub 不提供 Web 界面，只返回一句提示，开发时用 Vite 访问。

## 架构

### 进程、路由与同步

- **hub**（`server/cmd/trizano-carbon`、`server/hub`）：对外的唯一入口，只监听 127.0.0.1。从外网访问靠 Tailscale Serve、Cloudflare Tunnel 等提供 HTTPS，并用 `--origin` 声明对外地址；纯入口部署可加 `--no-local-node`。hub 负责授权、hub API（`trizano.hub.v1`）、静态 Web、节点管理和事件聚合，以及把会话的等待、完成、失败推到 IM 的通知渠道（核心在 `hub/notify`，watcher 在 `hub/notify.go`；各渠道是按需下载的插件进程，开发包在 `server/notify/plugin`，官方插件在 `server/notify/<name>` 和 `server/cmd/trizano-notify-<name>`），自己不跑智能体。`trizano-carbon approve|deny|pairings|devices|revoke` 通过 `<data>/admin.sock` 和正在运行的 hub 通信，`trizano-carbon backup|restore` 提供 age 加密备份与恢复，`trizano-carbon entry join <url>` 让新机器作为第二个入口加入已有入口的名册，`trizano-carbon roster reset` 在根入口上开名册的新纪元（hub 须停止）。
- **node**（`server/cmd/trizano-h3`、`server/node`）：每台机器一个守护进程，属主通道监听 `~/.trizano/node/run/node.sock`（0600，`SystemService.Shutdown` 仅认此通道），智能体编排通道监听 `~/.trizano/node/orch/s.sock`（0600，仅开放 `/internal/orch/*`，CLI 副本位于 `orch/trizano-h3`）。它负责智能体进程、PTY 终端（可放进 tmux；Windows 上是 ConPTY）、文件、git 和 worktree，状态存在 SQLite（`modernc.org/sqlite`，不需要 CGO）。`attach` 子命令把 stdio 桥接到 `run/node.sock`，守护进程没在运行就先拉起；`serve` 按 `entries.json` 和名册向每个带地址的入口各起一个反向连接器（旧的 `hub.json` 启动时自动迁移，`--connect` 已废弃）；`trizano-h3 admin` 提供不经 hub 的属主应急 CLI（查看会话和待批准条目、回答、发消息、取消当前轮次，只输出文本；关闭守护进程用 `stop`）。hub 通过 `ssh <host> …/trizano-h3 attach` 在 ssh 的 stdio 上跑 h2c 连接远端节点；连本机节点走同一条代码路径，只是换了 Dialer（`hub/nodes/dial.go`）。WSL 分发也是节点：`RemoteDialer`（`hub/nodes/remote.go`）在 `attach` 前面加 `wsl.exe -d <distro> --exec`（hub 在 Windows 上）或 `ssh <host> wsl.exe -d <distro> --exec`（远端 Windows），引导的每一步只跑一个程序加纯字符参数，不跑 shell 脚本。经 ssh 的探测失败时用 PowerShell 探测是不是 Windows 机器（`winprobe.go`）：没填分发就直接在 Windows 上跑节点（`windows.go`，SFTP 上传、守护进程脱离 OpenSSH 会话的作业对象）。Windows 上的进程树靠作业对象管理（`internal/sysproc`），细节见 tech-route §6。
- **按路径前缀路由**：hub 把 `/nodes/{node}/<procedure>` 去掉前缀后原样反向代理给节点，不解码消息体，所以给 `trizano.node.v1` 加 RPC 不用改 hub；代理层对外拒绝 `internal/*`、`SystemService/Shutdown`、`SystemService/OpenControlBridge`、`SystemService/SyncRoster` 和 `SystemService/InstallBuild`（403）。客户端为每个节点建一个 base URL 为 `/nodes/{node}` 的 Connect transport（见 `web/src/rpc/client.ts`）。双向流是例外：`TerminalService/AttachTerminal`、`PreviewService/Dial`、`BrowserService/AttachTab` 由客户端通过 WebSocket 连 hub，每帧是一条 protobuf 消息，hub 再把它桥接到节点的 bidi stream。
- **构建替换**：节点的“构建”指 node 可执行文件的哈希，同时通过 `-ldflags` 注入 `internal/version.Version`。远端节点的程序装在 `<remote-dir>/bin/<build>/`（反向节点装在 `<root>/bin/<build>/`），一个构建一个不可变目录，旧构建由守护进程启动时自己回收（`node/builds.go`）。hub 连上节点后，两边都是发布版本时只升不降（版本更高才替换，版本相同或更低不降级），任一边是开发构建则按哈希替换（反向节点的开发构建仅由名册的根入口推送）；需要替换且没有进行中的 turn 时，本机/SSH 节点调 `SystemService.Shutdown` 再用新构建 `attach` 拉起，反向节点则由入口经 `SystemService.InstallBuild` 推送程序并由节点校验后原地切换（Unix 上 `syscall.Exec` 保持 PID 不变，Windows 上拉起分离进程后退出），有进行中的 turn 就先沿用旧的，等最后一条 turn 结束再换（见 `hub/nodes/node.go`）。所以改了 node 端代码后，`bin/dist/*` 也要一起重建。hub 自身由 `hub/selfupdate` 定期检查 GitHub Release，经 `HubService.UpgradeHub` 确认后下载并校验 `SHA256SUMS` 与新程序 `version`，原子互换安装目录（旧版留为 `<AppDir>.prev`）后用 `syscall.Exec` 原地重启，再把各节点换成新版。
- **事件同步**：节点上每个会话是一个 actor goroutine（`node/session/session.go`），run goroutine 以外的代码都通过 `do` 把操作投递给它。时间线 item 带会话内单调递增的 `rev`；节点有自己的 `node_seq` 和回放窗口，每次启动换一个 `boot`，hub 的回放窗口只装它自己的事件（节点状态、配对、注册请求）。客户端只开一条 `EventService.Watch`，带入口的游标和每个节点的 `{boot, seq}` 游标，hub 为每个在线节点另开一条节点流转发（`hub/events.go`）：入口的 `hello` 续不上就重拉入口状态，某个节点的 `hello` 续不上就只重拉这个节点；某个会话的 `rev` 断档，就只重拉这个会话。Web 的 `web/src/state/sync.ts`、`timeline.ts` 和安卓的 `state/Store` 是同一套逻辑的两份实现，改了一边要同步另一边。
- **显示模型在节点端归一化**：各驱动的事件统一转换成 `proto/trizano/node/v1/item.proto` 里的 item，客户端只负责渲染。
- **工具条目的摘要形态**：终态工具的长输出在条目里只留开头和结尾（`ToolCall.output_tail`、`output_total_bytes`），过大的 diff 被拿掉（`FileChange.diff_bytes`），增删行数由节点填在 `additions`、`deletions`；完整内容存在节点库的 `item_details` 表，客户端展开时用 `SessionService.GetItemDetails` 取，时间线搜索用 `SearchItems`。只有请求里带 `brief_tools` 的客户端收到摘要形态，不带的仍拿到完整条目。规则在 `node/session/tool_output.go`，Web（`web/src/state/itemDetails.ts`）和安卓（`ui/Timeline.kt`）各有一份展示逻辑，改了一边要同步另一边。

### 智能体驱动（`server/node/driver`）

`driver.Driver` 接口（`Agent`、`Probe`、`Start`）有四种实现：

- `claude`：stream-json，加上 `control_request`/`control_response` 控制协议。
- `codex`：`codex app-server` 的 JSON-RPC。
- `pi`：`pi --mode rpc` 的 JSONL，守卫扩展在 `driver/pi/guard.js`，落盘到 `<root>/pi/`。
- `acp`：Agent Client Protocol，内置的智能体注册在 `acp/acp.go`，并支持通过节点设置接入自定义 ACP 智能体。

`codex` 和 `acp` 共用 `driver/rpc`。Codex 和 ACP 里的 Antigravity 可以让多个会话合用一个智能体进程：驱动用 `driver.Sharer` 声明，会话层按节点设置 `agent_pool_scope`（不合用、同一个仓库（默认）、全部）给出 `Spec.Pool`，进程宿主在 `driver/acp/pool.go` 和 `driver/codex/host.go`（按会话 id 分发，每个会话一条队列，空闲 30 秒或累计 16 个会话后退出）。Antigravity 的沙箱是进程级的，合用同一个进程的会话之间不隔离。给别的 ACP 智能体打开合用前要用真实的智能体实测并发、串台和会话身份。每个驱动还用 `Interactive()` 声明自己的交互式命令，用来在终端里打开智能体的原生 TUI。模型、思考力度、Fast 和模式一律通过 CLI 探测（各驱动的 `probe.go`），不要写死。

### 跨节点委派

节点给会话里的智能体进程注入 `TRIZANO_CLI`（指向 `<root>/orch/trizano-h3` 副本）、`TRIZANO_SOCKET`（指向 `<root>/orch/s.sock`）、`TRIZANO_SESSION`、`TRIZANO_SESSION_TOKEN`（绑定该会话和跳数的 HMAC token），接入 hub 后还有 `TRIZANO_NODE`；同时把托管的 `trizano-delegation` 技能写进 `~/.claude/skills`、`~/.agents/skills`，并在 Hermes 目录已存在时写进 Hermes 的 `skills` 目录（`node/skills.go`）。智能体用 `trizano-h3 nodes|delegate|thread ...`，或通过 `trizano-h3 mcp`（内置的 MCP server）派生子会话。合用进程的会话不靠进程环境变量认身份：Codex 经 `thread/start`、`thread/resume` 的 `config.shell_environment_policy.set` 按对话给这些变量；Antigravity 由会话层在 `<root>/orch/s/<会话 id>/` 写一个包装脚本（`Spec.SessionCLI`），追加的系统提示和节点生成的 watch 通知、编排提示、交接里都用它代替 `"$TRIZANO_CLI"`。这些请求只发到智能体通道 `<root>/orch/s.sock` 上的 `/internal/orch/{method}`（`node/orch_http.go`），主通道与反向连接均不再挂载该路由；hub 的反向代理对外拒绝 `/nodes/{node}/internal/*`、`SystemService/Shutdown`、`SystemService/OpenControlBridge`、`SystemService/SyncRoster` 和 `SystemService/InstallBuild`（403）。跨节点调用经 hub 打开的 `SystemService.OpenControlBridge` 双向流交给 hub 转发（`node/bridge.go`、`hub/orch.go`），目标节点暂时不在注册表时返回可重试的 `Unavailable`。请求和响应的 JSON 结构定义在 `internal/orch`，跨节点跳数的上限是 `MaxCrossNodeHops`。细节见 `docs/tech-route.md` §5.5。

### 授权（`server/hub/auth`）

- hub 有一把 P-256 身份密钥。安卓和桌面端配对时验 `Hello` 并钉住公钥，此后第一次向每个入口发票据前都先验它的 `Hello`；浏览器靠 HTTPS 同源。会话凭证是入口签发、各入口通用的票据（`tt1.` 前缀，超过 24 小时的在响应头 `X-Trizano-Token` 里换发）。
- 设备配对时会显示一个 6 位码，由已登录的设备或在 hub 上运行 `trizano-carbon approve` 批准。
- 浏览器用 passkey 登录，必须在 secure context 下，所以本机访问要用 `localhost`，不能用 `127.0.0.1`。安卓和桌面端用设备密钥签名登录。
- 只有 `AuthService`、`NodeEnrollmentService`、`EntryService`、`/nodes-connect` 和静态资源不需要设备登录。

### 客户端

- **Web**（`web/`）：fork 自 t3code `v0.0.22`。保留了它的 `components/ui` 原语和 `index.css` 主题 token，业务组件已经重写，直接使用本仓库的 proto 类型。技术栈是 React 19、Vite、Tailwind v4 和 zustand，路径别名 `~/` 指向 `web/src`。`vite build` 输出到 `server/hub/webui/dist`，hub 和桌面端里的进程内 hub 都通过 `-tags embedweb` 从这里读取。桌面端自己的窗口不再用它。必须保留许可声明 `web/LICENSE-t3code`，不使用 T3 的品牌资源。
- **Android**（`android/`）：Kotlin + Compose，只有一个 `app` 模块，包名 `top.onemolchuan.code`，minSdk 31。Gradle 的 protobuf 插件直接从仓库的 `proto/` 生成 java-lite、kotlin-lite 和 connect-kotlin 代码。开启 R8 时，`proguard-rules.pro` 必须保留消息类的 `getDefaultInstance`，否则事件流解析不出任何消息。目标手机没有 GMS，所以不用 FCM：App 在后台时由前台服务保持事件流并发通知。
- **桌面端**（`desktop-go/`，MyGo 1.0，计划与结构见 `docs/desktop-go.md`）：独立 Go 模块，`replace` 引用 `server` 和 `native`。窗口里是 `native/` 的原生界面（MyGo 自己绘制，不起 WebView），直接用 connect 客户端连 hub，没有本地代理、`/_desktop/*` 控制接口和固定端口；外壳 `cmd/trizano` 负责托盘、系统通知和角标、自动更新、单实例、单机模式和预览端口转发，界面向外壳要东西经 `native/app/shell` 的接口（浏览器里没有外壳，界面只看它在不在），外壳跟随窗口经 `native/desktop` 的 `Host`。依赖方向是 `desktop-go → native → server`。
  - **模式**：standalone 由 `internal/standalone` 在进程内跑 hub（只附带 `trizano-h3`），这个 hub 同时内嵌旧网页（`/`）和原生的浏览器版（`/native/`）；remote 连接已有的 hub。多入口、Hello 验证与钉扎、票据换发在 `native/client`，`internal/store` 提供保管库（`hubs.json` + `device_key.pem`）。
  - **数据与升级**：数据目录沿用早先 Tauri 版的 `top.onemolchuan.code.desktop`，登录、配对、单机数据、窗口位置升级后原样保留；WebView 时代的界面设置读不了，回到默认值。
  - **构建**：`CGO_ENABLED=0` 交叉编译，`make desktop-go`（先 `make native-web`）或 `desktop-go/scripts/build.sh`（要先有 `server/hub/webui/dist/native`）出包；Linux 需要 GTK 4.14（Debian 13 / Ubuntu 24.04 起），macOS 最低 13。CI 是 `.github/workflows/desktop-go.yml`（main 上改到 `desktop-go/` 或 `native/` 时自动跑，也可手动触发，发版流水线也调用它）。
- **原生界面**（`native/`，计划见 `docs/plans/native-ui.md`，与网页的差异登记在 `docs/plans/native-ui-deviations.md`）：独立 Go 模块，`replace` 引用 `server`，同一份代码编成桌面界面和浏览器里的 wasm。布局：`state/` 是模型契约（信号、`Actions`、`Scope`，写界面前先读它的包注释），`live/` 与 hub 同步（对应 `web/src/state/sync.ts`、`timeline.ts`，三份实现要一起改），`client/` 配对登录（桌面用设备密钥，浏览器用 cookie 加 passkey），`app/` 是各块界面（颜色、尺寸、图标只从 `app/theme`、`app/icon` 取），`desktop/` 是桌面程序共用的窗口入口（只在桌面构建），`fixture/` 是示例数据，`cmd/shot` 无显示器截图，`web/` 是浏览器版的外壳与构建脚本。
  - 约束：代码要同时能编本机、`GOOS=windows`、`GOOS=js GOARCH=wasm`；桌面独有的放 `!js` 文件；正式代码里不出现 `http.Client`（会给 wasm 多带 5 MB，经 `act.Hub().HTTP`）。
  - 编译与测试：`cd native && go vet ./... && GOOS=windows go vet ./... && GOOS=js GOARCH=wasm go vet ./... && go test ./...`；`native/web/prepare-embeds.sh`（或 `make native-embeds`）把 Word 页的库从 `web/node_modules` 放到内嵌的位置，桌面程序编译前要先有；MyGo 在 Linux 上要 GTK 4.14，开发机上跑不了窗口，看效果用 `go run ./cmd/shot -o x.png -open mac-mini/s1`，对拍台在 `native/web/parity/`；桌面程序的内存预算用 `native/membudget/run.sh <工作目录>` 检查（要 Docker，超出 `budget.json` 的上限就失败，见同目录 README）。
  - MyGo 用的是带补丁的 fork：`native/go.mod` 和 `desktop-go/go.mod` 都把 `github.com/egoist/mygo` `replace` 到 `github.com/1molchuan/mygo`（`trizano-beta10` 分支，基于上游 `v1.0.0-beta.10`，标签形如 `v1.0.0-beta.10-trizano.1`，补丁清单见该分支的 `TRIZANO.md`；基于 beta.6 的旧分支 `trizano` 留着不动）。要改 MyGo 就在那条分支上加提交、打新标签，再把两处 `replace` 一起改；跟上游新版时从新标签开一条新分支、把补丁逐个摘过去（上游已覆盖的不再携带），推送新分支和标签。主题的 `Radius` 要保持 6：MyGo 从 beta.10 起按它定自带控件的圆角，6 才和网页一致。
  - 数学公式：桌面端用 gomathgo 和 STIX Two Math 在进程内同步排成 SVG，浏览器版按需加载 MathJax。
  - 浏览器版：`make native-web` 编出 wasm 并放进 `server/hub/webui/dist/native/`（只存压缩过的），带 `embedweb` 的 hub 在 `/native/` 提供，`make build` 和 `make hub-release` 都包含它。

## 工程约定

- 不写防御性代码（`docs/tech-route.md` §11，那里还有“能力从 CLI 探测，不写死”等原则）：
  - 只在信任边界（网络入口、proto 字段约束）校验一次，内部代码信任类型，不重复判空，不写“以防万一”的分支。
  - 错误带 Connect code 一路冒泡到 UI，不吞错误，不静默降级。
  - 每块状态只有一个 owner，只通过消息修改。
  - 重试只放在连接层。
- 改契约只改 `proto/`，然后运行 `make gen`；要通过 buf 的 FILE 级 breaking 检查。
- 删功能时保留扩展接口（`Driver`、`Dialer` 等）。

## 发版

版本号在两个地方：

- `desktop-go/mygo.json` 的 `version`
- `android/app/build.gradle.kts` 的 `versionName` 和 `versionCode`

推送 `v*` 标签会触发 `.github/workflows/desktop.yml`，构建 macOS、Windows、Linux 的 MyGo 安装包（调用 `desktop-go.yml`）以及 Android Release APK（`trizano_<version>_android.apk`），并上传到同名 Release。若在仓库 Secrets 中配置了 `ANDROID_KEYSTORE_BASE64`（可选配合 `ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`），CI 会用固定 keystore 签名以支持手机端无痛覆盖升级，否则回退到 debug keystore。
