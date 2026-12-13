# 客户端实现

> 🌐 [English](Client-Internals.md) · **简体中文**

本页介绍 Trizano 的客户端（Web、Kotlin 安卓、原生 MyGo 客户端及其桌面外壳）的技术栈、模块结构与关键实现细节，面向需要修改前端、移动端或桌面端外壳的开发者。事件同步的状态机见 [事件同步](Event-Sync-zh.md)，登录与票据机制见 [安全与授权](Security-zh.md)。

## Web 客户端（`web/`）

Web 端是在浏览器里使用的单页应用（桌面端已不再内嵌它，窗口里是下面的原生客户端；Hub 在 `/` 提供的仍是它），fork 自 t3code `v0.0.22` 的设计原语并基于本仓库 Protobuf 契约重写了全部业务逻辑。

### 基线、许可与技术栈

- **上游基线**：fork 自 t3code `v0.0.22`，保留了 `web/src/components/ui/`（基于 `@base-ui/react` 的无样式原语与 shadcn 风格封装）和 `web/src/index.css` 的主题 CSS token 与布局变量；业务组件与状态管理已全部重写，直接消费 `@trizano/proto` 生成的类型。
- **许可与品牌边界**：项目整体采用 AGPL-3.0 许可，仓库保留 `web/LICENSE-t3code`（MIT 版权声明），不使用 T3 的品牌名称、图标与视觉资产。
- **核心依赖（`web/package.json`）**：React 19、Vite 8、TanStack Router、Tailwind CSS v4（`@tailwindcss/vite`）、zustand 5、`@connectrpc/connect-web` + `@bufbuild/protobuf`、`@xterm/xterm` 6、`monaco-editor` + `shiki` / `@shikijs/monaco`。
- **路径别名与构建输出**：`web/tsconfig.json` 将 `~/*` 映射到 `web/src/*`；`web/vite.config.ts` 开发时在 `127.0.0.1:5733` 启动并把 `/trizano.hub.v1.` 和 `/nodes/`（含 WebSocket）代理到 `TRIZANO_HUB`（默认 `http://127.0.0.1:47900`）。`vite build` 将产物输出到 `server/hub/webui/dist`，由 hub（`-tags embedweb`）和桌面端（复用 `server/hub/webui`）共同打包；`server/hub/webui/webui.go` 为 `/assets/*` 设置 `Cache-Control: private, max-age=31536000, immutable`，未带 `embedweb` 构建时只返回开发提示。

### RPC Transport 与目录结构

`web/src/rpc/client.ts` 创建两类 Connect transport：

- **hub 客户端（`hub`）**：指向 `window.location.origin`，挂载 `AuthService`、`DeviceService`、`NodeService`、`EventService`、`OrchestrationService`、`UsageService`。
- **节点客户端（`nodeApi(nodeId)`）**：按节点 ID 缓存，每个节点建一个 `baseUrl` 为 `${window.location.origin}/nodes/${nodeId}` 的独立 Connect transport，挂载 `AgentService`、`WorkspaceService`、`SessionService`、`TerminalService`、`PortService`、`BrowserService`、`SystemService`、`FileService`、`GitService`、`ReviewService`、`UsageService`。
- **统一失效拦截**：所有 transport 共用 `signOutWhenRefused` 拦截器；无论是 unary 调用报错还是 server-stream 响应体在传输中途（例如设备被吊销）抛出 `Code.Unauthenticated`，都会把 `useAuth` 的 `me` 置空以触发登出与 store 重置。

| 目录 | 职责 |
|---|---|
| `web/src/rpc/` | Connect transport 与各服务客户端工厂（`client.ts`） |
| `web/src/state/` | zustand 全局状态（`store.ts`）、事件同步（`sync.ts`、`timeline.ts`）、分屏树（`split.ts`）、工作台窗格（`panes.ts`）、审阅（`review.ts`）、浮层栈（`overlay.ts`）、认证（`auth.ts`） |
| `web/src/lib/` | 旧桌面外壳的桥接（`desktop.ts`、`desktopAuth.ts`，原生桌面端不用它，网页整个删除前保留）、快捷键（`keybindings.ts`）、通知、设置、主题高亮（`highlight.ts`）、跨平台路径规范化（`paths.ts`）、前端构建更新检测（`webBuild.ts`） |
| `web/src/components/ui/` | 保留自 t3code 的基础 UI 原语 |
| `web/src/components/session/` | 会话主视图、时间线、Composer、审批卡、讨论室、分屏舞台（`SplitStage.tsx`） |
| `web/src/components/panes/` | 右侧标签化工作台（终端、文件、Diff、后台任务、服务列表、托管浏览器与批注、侧栏对话） |
| `web/src/components/ide/` | 独立全窗口 IDE 界面（`IdeWindow.tsx`、`Workbench.tsx`、`EditorArea.tsx`、`ScmView.tsx`、`IdeAgentPanel.tsx`） |
| `web/src/components/editor/` | 懒加载 Monaco 封装（`index.tsx`、`monaco-core.ts`、`monaco.ts`、`EditorView.tsx`、审阅 hunk 视图） |
| `web/src/components/machines/`、`usage/`、`settings/`、`terminal/`、`sidebar/` | 机器拓扑与实时探针页、用量统计页、设置弹窗（含 `AgentSettings.tsx` 中按机器配置的 `AgentPoolScope`，经 `settings/nodes.ts` 的 `patchNodeSettings` 在保存其他设置时保留）、全屏终端页、主侧栏 |

### Monaco IDE 与分屏实现

![内置 Monaco IDE 界面](../assets/shots/ide.png)

- **独立 IDE 窗口与懒加载 Monaco**：路由 `/ide` 与 `/ide/$node/$workspace` 渲染全窗口的 `IdeWindow`（隐藏应用左侧栏，手机端直接提示在电脑使用，不加载编辑器）。`Workbench.tsx` 采用类 VS Code 布局：活动栏 + 主侧栏（资源管理器、搜索、源码管理、审阅、扩展）、中央编辑器区 + 底部终端面板、另一侧的智能体对话栏和底部状态栏。编辑器入口 `web/src/components/editor/index.tsx` 用 `React.lazy` 延迟加载 `EditorView.tsx`，`vite.config.ts` 通过 `rolldownOptions.output.codeSplitting` 将 Monaco 单独拆进 `monaco` chunk；`monaco-core.ts` 按需导入编辑功能并跳过内置 Monarch 语法，改由 `monaco.ts` 接入共享 Shiki 实例（`@shikijs/monaco`）完成语法着色，同时仅按需加载 JSON worker 与各语言的 `LanguageConfiguration`。
- **二叉分屏树（`web/src/state/split.ts`）**：Agents 窗口由 `SplitStage` 渲染，路由 `/` 与 `/s/$node/$session` 挂在同一个无路径布局路由 `_stage` 下（`web/src/main.tsx`），切换聚焦分屏时不会卸载整棵树，地址栏只镜像当前聚焦叶子。分屏树最多 `MAX_PANES = 4` 个叶子（会话或内嵌新建页），分支比例限制在 `[0.15, 0.85]` 且保证每个叶子不小于 `320×260` px，布局持久化到 `localStorage`（键 `trizano:split:v1`）。支持从侧栏拖入会话按落点分屏或替换，快捷键为 `mod+alt+d`（向右分屏）、`mod+alt+shift+d`（向下分屏）、`mod+alt+x`（关闭当前面板）；同一会话在树里不重复打开，窗口宽度小于 `SPLIT_MIN_STAGE_WIDTH = 900` px 或手机端自动退化为仅展示聚焦块。
- **时间线工具条目与搜索**：Web 端在 `Watch` 和 `GetSessionView`（`state/sync.ts`）上带 `brief_tools = true`，store 里的工具条目是摘要形态，Diff 卡片的增删行数直接读 `FileChange.additions`/`deletions`。展开被摘要的工具时先显示头尾，再由 `state/itemDetails.ts` 经 `SessionService.GetItemDetails` 取全文；全文不进 store，放在每个会话一份的缓存里（最多 32 条、4 MiB，超出时淘汰最早取到的）。`TimelineSearchBar.tsx` 在已加载条目里本地匹配，同时防抖 200 毫秒调 `SessionService.SearchItems`，把节点返回的命中（长输出中段、还没加载的更早轮次）并进同一份结果和计数；打开搜索不再拉全量轮次，跳到更早轮次的命中时才加载。

## 安卓客户端（`android/`）

安卓端是 Kotlin + Jetpack Compose 原生单模块应用，直接从仓库 `proto/` 生成客户端代码，并针对无 GMS 手机通过前台服务维持实时连接与通知。

### 模块、代码生成与 R8 规则

- **项目结构**：单个 `app` 模块，包名与 `applicationId` 为 `top.onemolchuan.code`，`minSdk = 31`（Android 12 / HarmonyOS 4.3）、`targetSdk = 34`、`compileSdk = 36`，JVM 目标 17（`android/app/build.gradle.kts`）。
- **Protobuf + Connect 代码生成**：`sourceSets.main.proto` 直接指向 `../../proto`，Gradle protobuf 插件同时生成 `java`（`lite`）、`kotlin`（`lite`）和 `connect-kotlin` 客户端代码。`protoc-gen-connect-kotlin`（`0.9.0`，Kotlin 2.2 对应的最终版本）通过独立 Gradle configuration 解析为单个 jar 路径传给插件。
- **R8 必保规则（`android/app/proguard-rules.pro`）**：release 构建开启 `isMinifyEnabled = true` 与 `isShrinkResources = true`。`connect-kotlin` 通过反射调用消息类的静态 `getDefaultInstance()` 获取解析器，必须保留以下规则，否则 release 包无法解析事件流中的任何消息：
  ```proguard
  -keepclassmembers class * extends com.google.protobuf.GeneratedMessageLite {
      <fields>;
      public static ** getDefaultInstance();
  }
  ```

### 网络层、状态同步与无 GMS 后台通知

- **网络与多入口（`net/Hub.kt`、`auth/Account.kt`）**：使用 OkHttp + `GoogleJavaLiteProtobufStrategy`（protobuf 二进制编码），关闭 connect-kotlin 默认的每次调用 10 秒超时（`timeoutOracle = { null }`），改为由不同用途的 OkHttpClient 分别控制超时：普通 unary 40 秒（覆盖 25 秒配对长轮询）、事件流 25 秒（配合 hub 10 秒心跳判死流）、`WatchPorts` 与 WebSocket 0 毫秒（不因空闲断开，WebSocket 附带 20 秒 ping）、附件与文件传输 120 秒。拦截器在首次向某个入口发送票据前强制执行 `Hello` 验签与公钥比对（时钟偏差不超过 5 分钟），响应头出现 `X-Trizano-Token` 时自动落盘续期；多入口重连通过 `raceEntries`（250 ms 错峰竞速）和 `state/Failover.kt` 自动切换。
- **应用级 Store 与无 GMS 前台服务**：由于很多安卓手机（例如不带 Google 服务的机型）没有 GMS，应用不依赖 FCM 或 passkey（登录改用 Android Keystore P-256 设备密钥 + `BiometricPrompt`）。`TrizanoApp.kt` 持有与当前登录绑定的全局 `Store`，登录后 `MainActivity.kt` 启动 `ConnectionService` 前台服务（`notify/ConnectionService.kt`，类型 `FOREGROUND_SERVICE_TYPE_DATA_SYNC`，常驻低优先级通知频道 `connection`），由它持续运行 `store.sync()` 并监听状态变化。App 切到后台（`!app.foreground.value`）时：
  - 非委派子会话的 `session.attention` 变为 `true` 时，拉取待决 `Prompt` 并发高优先级通知（`waiting` 频道）；工具批准和计划卡片直接在通知栏提供「允许 / 拒绝」按钮（由 `PromptActionReceiver` 调 `AnswerPrompt`，其中允许选项设置 `setAuthenticationRequired(true)` 要求手机已解锁），提问类则点通知进入会话作答。
  - 会话从运行态结束或失败时发 `done` 频道通知；任意一端处理完待批准项后，原提醒通知自动撤销。
- **工具摘要形态与按需拉取（`state/Store.kt`、`notify/ConnectionService.kt`、`ui/Timeline.kt`）**：安卓端在 `EventService.Watch` 和 `SessionService.GetSessionView` 上均传 `brief_tools = true`，增删行数直接读取 `FileChange.additions` 与 `deletions`（`sumToolDiffStats`）。打开 `ToolDetailSheet` 时，短输出和行内 diff 直接展示；摘要输出（`output_total_bytes > 0`）先显示头尾与省略字节数并自动调 `SessionService.GetItemDetails` 拉全文（失败可重试；渲染仍保留末尾 `DETAIL_OUTPUT_MAX_CHARS = 12_000` 字符上限以保证 Compose 排版流畅），被外置的大 diff（`diff_bytes > 0`）同样自动拉取；若工具运行中已打开详情弹层且完整收到 ≤ 256 KiB 的流式输出、结束时总字节数与 `output_total_bytes` 一致，`canKeepStreamedOutput` 会直接保留已有文本不重复请求。安卓端暂无 `NodeSettings.agent_pool_scope` 的设置界面。

### 预览端口转发（`net/PreviewForwarder.kt`）

安卓端在 `PreviewScreen.kt` 用本地 WebView 渲染远端节点上的开发服务器，隧道由 `net/PreviewForwarder.kt` 提供：

- 调用 `acquire(nodeId, remotePort)` 在本机 `127.0.0.1:<port>` 上严格绑定同号 `ServerSocket`；端口已被其他进程或节点占用时直接抛 `IOException`，绝不回退随机端口，以保证页面 `Host`、CORS、Cookie 和 OAuth 回调一致。
- 通过 `Lease` 引用计数管理生命周期：同一 `(nodeId, remotePort)` 可复用监听，全部预览页关闭释放最后一个 `Lease` 时停止监听并关闭连接，不依赖额外前台服务。
- 每条接入的本地 TCP 连接独立通过 `Hub.dialPreviewSocket` 打开一条到 `/nodes/{node}/trizano.node.v1.PreviewService/Dial` 的 WebSocket，首帧发送 `DialRequest{open: {port, annotate: true}}`，随后双向转发 `data` 字节帧并传递 `close_write` 半关闭；隧道在尚未向本地 socket 写出数据前失败或异常关闭时，直接向 WebView 返回带中文错误原因的 `HTTP/1.1 502 Bad Gateway` 页面。

## 原生客户端与桌面端（`native/`、`desktop-go/`）

桌面端不再用 WebView：界面由 MyGo 1.0 自己绘制，没有内嵌网页；同一份 Go 代码也编成浏览器里的 wasm 版，由 Hub 在 `/native/` 提供。涉及两个独立的 Go 模块，依赖方向是单向的：`desktop-go → native → server`。

```mermaid
flowchart LR
    subgraph DG["desktop-go（外壳）"]
        SHELL["cmd/trizano：窗口、托盘、通知、更新"]
        STORE["internal/store：hubs.json + device_key.pem"]
        SH["internal/standalone：进程内 hub（默认 47910）"]
        FWD["internal/forward：127.0.0.1:端口 预览转发"]
    end
    subgraph NA["native（界面与连接层）"]
        APP["app/*：各块界面"]
        CLIENT["client：配对、Hello 钉扎、多入口"]
        LIVE["live + state：模型与 Watch 同步"]
    end
    LN["本机节点（trizano-h3）"]
    RH["远端入口组"]

    SHELL --> APP
    APP --> LIVE --> CLIENT
    CLIENT -->|"保管库"| STORE
    CLIENT -->|"connect，票据"| SH
    CLIENT -->|"connect，票据"| RH
    SH --> LN
    SHELL --> FWD
    FWD -->|"PreviewService.Dial WS"| SH
    FWD -->|"PreviewService.Dial WS"| RH
```

### `native/` 的布局

| 目录 | 职责 |
|---|---|
| `native/state/` | 模型契约：信号、`Actions`、`Scope`；写界面前先读它的包注释 |
| `native/live/` | 与 hub 同步（对应 `web/src/state/sync.ts`、`timeline.ts`，三份实现要一起改） |
| `native/client/` | 配对与登录：桌面用设备密钥，浏览器用 cookie 加 passkey；桌面上的多入口故障切换和 `Hello` 钉扎 |
| `native/app/` | 一块界面一个包；颜色、尺寸、图标只从 `app/theme`、`app/icon` 取 |
| `native/desktop/` | 桌面程序共用的部分：窗口视图、托盘数据、通知点击解析、mermaid 子进程（只在桌面构建） |
| `native/fixture/`、`native/cmd/shot/` | 示例数据与无显示器截图 |
| `native/web/` | 浏览器版的外壳与构建脚本（`build.sh`、`prepare-embeds.sh`） |

所有包都要能编本机、`GOOS=windows`、`GOOS=js GOARCH=wasm` 三处；桌面独有的代码放进 `//go:build !js` 文件，正式代码里不要出现 `http.Client`（会让 wasm 多约 5 MB）。检查：`cd native && go vet ./... && GOOS=windows go vet ./... && GOOS=js GOARCH=wasm go vet ./... && go test ./...`。MyGo 在 Linux 上要 GTK 4.14，老一点的开发机开不了窗口，看效果用 `go run ./cmd/shot -o out.png -open mac-mini/s1` 截图。

### 数据目录

应用标识沿用 `top.onemolchuan.code.desktop`，已有的 `device_key.pem`、`hubs.json`、`standalone-hub/`、`standalone-node/`、`window-state.json`、`updater.json` 升级后继续可用（`internal/store/paths.go`）：

- macOS：`~/Library/Application Support/top.onemolchuan.code.desktop`
- Windows：`%APPDATA%\top.onemolchuan.code.desktop`
- Linux：`$XDG_DATA_HOME/top.onemolchuan.code.desktop`（默认 `~/.local/share/top.onemolchuan.code.desktop`）

界面偏好（原生界面的设备设置）存在同一目录的 `storage.json`。WebView 版把偏好放在 WebView 的 `localStorage` 里，原生界面读不了，所以从 WebView 版升级后它们回到默认值；登录、配对、已存的 Hub、单机模式的数据和窗口位置都保留，通知方式从 `hubs.json` 带过来一次。

现在没有本地代理了：窗口和外壳在同一个进程里，界面直接用 Connect 客户端连 hub，`127.0.0.1:47801` 的服务、`/_desktop/*` 控制接口和每次启动的 secret 都已删除。

### Standalone 与 Remote 模式

- **Standalone 模式（`internal/standalone/standalone.go`）**：不需要单独的 `trizano-carbon` 附带程序，直接用 `hub.New` 在进程内起 HTTP/h2c hub。这个 hub 用 `embedweb` 构建，同时内嵌网页（`/`）和原生的浏览器版（`/native/`，wasm 只存压缩过的），做法与 `make hub-release` 一致。hub 数据在 `<dataDir>/standalone-hub/`，本机节点数据在 `<dataDir>/standalone-node/`。
  - 默认监听 `127.0.0.1:47910`（`store.DefaultStandalonePort`），端口冲突时最多向上顺延探测 25 个；开启局域网访问（`listenAll = true`）则绑定 `0.0.0.0:<port>`。
  - 启动前检查 `standalone-hub/hub.lock` 和 `hub.pid`，按 PID 结束残留进程并等待锁释放。
  - `AutoApprove` 经内存里的 `handlerTransport` 调用 `h.AdminHandler()` 的 `DecidePairing`，不拉起子进程。
  - 安装包经 `desktop-go/scripts/stage-resources.sh` 只附带本机 `trizano-h3`（`resources/<os>-<arch>/`）和 6 个目标平台的 `resources/dist/trizano-h3_<os>_<arch>[.exe]`（供本机 hub 安装远端 SSH/WSL/Windows 节点）。拉起本机节点前，`internal/standalone` 先按构建号把内嵌 `trizano-h3` 复制到 `<dataDir>/standalone-node/bin/<build>/trizano-h3[.exe]`（同构建直接复用，旧构建由节点守护进程的 `pruneBuilds` 自动回收），避免 Windows 下节点后台常驻占用安装目录导致自更新失败。切到远程 hub 时先连上新的，成功后才停 hub 并经 `node.Stop` 停掉本机节点；仅退出桌面应用时只停 hub。
- **Remote 模式**：连接外部 hub（`hubs.json` 保存多个 hub 组，每组有用户填的地址和经 `ListEntries` 同步的名册入口）。`native/client` 在发出任何票据前先做 `Hello` 验证与公钥钉扎（时钟偏差 ≤ 5 分钟），首次连接或故障切换时按 250 ms 错开多入口竞速，Watch 流里收到 `RosterChanged` 时刷新入口列表；续期换发的票据写回保管库。

### 原生外壳与预览转发

- **单实例、托盘与窗口（`cmd/trizano/main.go`、`tray.go`）**：`mygo.App.RequestSingleInstanceLock()` 保证单实例，`OnWindowAllClosed` 让进程在无窗口时常驻托盘。关窗口只隐藏（界面的数据模型和事件流跟着窗口走，销毁就断流）；没有托盘时（如 GNOME 没装 AppIndicator 扩展）同样只隐藏，再次启动程序把它唤回来。编辑器里有未保存的改动时，退出会先确认，关窗口不问。终端可以在自己的窗口里打开，它和主窗口共用同一份模型，不另开一条事件流。托盘菜单直接读界面的模型，列出最多 5 条「等你处理」的会话，并显示计数和应用角标。
- **通知与角标（`app/notify`）**：系统通知、提示音和角标由界面自己发，规则与网页 `lib/notifications.ts` 一致。点通知跳到会话经外壳登记的全局回调（macOS 在应用没运行时点通知会把应用拉起来，只有这个回调收得到）。macOS 经 `purego/objc` 直接查询和申请 `UNUserNotificationCenter` 权限（`cmd/trizano/notify_darwin.go`），经 `notify.SystemPermission` 注入界面；Windows 和 Linux 恒为已授权。
- **自动更新（`cmd/trizano/updater.go`、`desktop-go/mygo.json`）**：MyGo 的 `plugins/updater`（用 `updates.publicKey` 做 Ed25519 签名校验，更新说明取自 `CHANGELOG.md`）。本机节点上还有任务在跑时重启更新，会问立即重启、等任务结束后重启还是取消；包管理器装的（deb/rpm）不自更新。
- **预览端口转发（`internal/forward/forward.go`）**：监听同号 `127.0.0.1:<port>`（被占用就报错，不换随机端口），每条连接用 `client.Hub.DialWS` 经当前入口拨通 `PreviewService.Dial` WebSocket，帧用 `server/gen` 的 `nodev1.DialRequest`/`DialResponse`（`annotate = true`、完整的 `close_write` 半关闭、HTTP 502 错误页）。浏览器面板经 `browserpane.UseForwarder` 使用它。
- **自绘标题栏**：`app/titlebar` 给出系统窗口按钮占了哪一侧（`c.TitleBar()`）和哪些区域可以拖动窗口（`Element.DragWindow()`）；只有贴着窗口上沿的头部拖动，只有在窗口角上的头部给按钮让位。Windows 的窗口按钮随明暗主题变化（`theme.BindWindowButtons`）。

### 打包

`make desktop-go` 先跑 `make native-web`（两个网页端放进 `server/hub/webui/dist`），再调 `desktop-go/scripts/build.sh`：放好 mermaid 和 Word 预览的库（`native/web/prepare-embeds.sh`，从 `web/node_modules` 复制）、组装六个平台的 `trizano-h3`、调 `mygo build`（v1.0.0-beta.6）。Windows 安装包经 `scripts/nsis/makensis` 补丁后编译，MyGo 升级改了被补丁的脚本时构建会直接失败。运行要求：macOS 13、Windows 10，Linux 需要 GTK 4.14（Debian 13 / Ubuntu 24.04 起），Linux 托盘走 D-Bus，不再依赖 appindicator。详情和仍只能在真机上验证的项见 [docs/desktop-go.md](https://github.com/1molchuan/Trizano/blob/main/docs/desktop-go.md)。
