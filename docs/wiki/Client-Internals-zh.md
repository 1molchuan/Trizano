# 客户端实现

> 🌐 [English](Client-Internals.md) · **简体中文**

本页介绍 Trizano 三个客户端（Web、Kotlin 安卓、桌面端）的技术栈、模块结构与关键实现细节，面向需要修改前端、移动端或桌面端外壳的开发者。事件同步的状态机见 [事件同步](Event-Sync-zh.md)，登录与票据机制见 [安全与授权](Security-zh.md)。

## Web 客户端（`web/`）

Web 端是所有桌面浏览体验与桌面端 WebView 共用的同一套单页应用，fork 自 t3code `v0.0.22` 的设计原语并基于本仓库 Protobuf 契约重写了全部业务逻辑。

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
| `web/src/lib/` | 桌面端 `/_desktop/*` 桥接（`desktop.ts`、`desktopAuth.ts`）、快捷键（`keybindings.ts`）、通知、设置、主题高亮（`highlight.ts`）、跨平台路径规范化（`paths.ts`）、前端构建更新检测（`webBuild.ts`） |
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

## 桌面端（`desktop-go/`，MyGo）

桌面端基于 MyGo 构建：独立 Go 模块（`replace` 引用 `../server`），`CGO_ENABLED=0` 交叉编译，通过系统原生 WebView（macOS WKWebView、Windows WebView2、Linux WebKitGTK）运行同一份内嵌网页。

```mermaid
flowchart LR
    WV["MyGo 窗口与 WebView (预载 secret)"]
    P["本地代理 127.0.0.1:47801 (internal/proxy)"]
    UI["内嵌 Web 资源 (server/hub/webui)"]
    CTRL["/_desktop/* 控制 API (校验 secret)"]
    SH["同进程 Standalone Hub (默认 47910)"]
    LN["本机节点进程 (trizano-h3)"]
    RH["远端入口组 (Hello 钉扎 / 250ms 竞速)"]
    FWD["预览转发 127.0.0.1:port (internal/forward)"]

    WV -->|"校验 Host / Origin"| P
    P --> UI
    P --> CTRL
    P -->|"/trizano.* 与 /nodes/* (注入票据)"| SH
    P -->|"/trizano.* 与 /nodes/* (注入票据)"| RH
    SH --> LN
    CTRL -->|"/_desktop/forwards/*"| FWD
    FWD -->|"PreviewService.Dial WS"| SH
    FWD -->|"PreviewService.Dial WS"| RH
```

### 数据目录与 47801 本地回环代理

- **数据目录（`internal/store/paths.go`）**：应用标识为保持向后兼容固定为 `top.onemolchuan.code.desktop`（早期版本创建的 `device_key.pem`、`hubs.json`、`standalone-hub/` 和 `standalone-node/` 可以直接沿用）：
  - macOS：`~/Library/Application Support/top.onemolchuan.code.desktop`
  - Windows：`%APPDATA%\top.onemolchuan.code.desktop`
  - Linux：`$XDG_DATA_HOME/top.onemolchuan.code.desktop`（默认 `~/.local/share/top.onemolchuan.code.desktop`）
- **本地服务与来源校验（`internal/proxy/proxy.go`）**：启动时优先绑定 `127.0.0.1:47801`（`desktop.PreferredProxyPort`，固定端口以便 WebView 按 origin 持久保存 `localStorage` 设置与布局），端口被占用时自动退回到 `127.0.0.1:0` 随机端口。最外层中间件 `requireWindow` 检查 `r.Host` 必须精确等于本服务监听地址，且若携带 `Origin` 头则必须唯一并等于本服务 origin，否则直接返回 403，阻断 DNS rebinding 与跨站访问。
- **三项职责**：
  1. **静态网页**：其余路径交由 `server/hub/webui.Handler()` 提供（打包时传 `-tags=embedweb`）。
  2. **`/_desktop/*` 控制 API**：进程启动时生成 32 字节随机 hex 作为 secret（`cmd/trizano/main.go`），通过 `PreloadScript` 注入 `window.__TRIZANO_DESKTOP_INFO__`；每个 `/_desktop/*` 接口经 `requireSecret` 用 `subtle.ConstantTimeCompare` 校验请求头 `X-Trizano-Desktop-Secret`。Web 侧的封装位于 `web/src/lib/desktop.ts`，涵盖模式与 hub 管理、standalone 启停与自动审批、设备密钥公钥与签名、外部链接、角标、通知及权限、窗口聚焦、标题栏按钮主题、端口转发以及自动更新状态/开关/重启（`/_desktop/update*`）。
  3. **上游反向代理（`internal/proxy/upstream.go`）**：将 `/trizano.*` 和 `/nodes/*`（包括 HTTP 与 WebSocket）转发给当前活跃 hub，剥离页面侧 `Cookie`/`Authorization` 并注入保存的 `Authorization: Bearer <token>`，将 `Origin` 重写为目标入口的 origin；响应头里的 `Set-Cookie` 与 `X-Trizano-Token` 会被剥离（后者用于静默续期落盘，不暴露给页面）。

### Standalone 与 Remote 双模式

- **Standalone 模式（`internal/standalone/standalone.go`）**：直接在桌面进程内调用 `hub.New` 启动 HTTP/h2c 服务，无需额外的 `trizano-carbon` sidecar 二进制；数据放在 `<dataDir>/standalone-hub/`，本机节点数据放在 `<dataDir>/standalone-node/`。
  - 默认监听 `127.0.0.1:47910`（`store.DefaultStandalonePort`），端口冲突时向上顺延探测最多 25 个端口；开启局域网访问（`listenAll = true`）后改为监听 `0.0.0.0:<port>`。
  - 启动前检查 `standalone-hub/hub.lock` 与 `hub.pid`，发现遗留锁时按 PID 终止旧进程并等待锁释放。
  - `AutoApprove` 直接经内存中的 `handlerTransport` 调用 `h.AdminHandler()` 的 `DecidePairing`，无需拉起子进程。
  - 安装包通过 `desktop-go/scripts/stage-resources.sh` 只附带本机 `trizano-h3`（`resources/<os>-<arch>/`）和 6 个目标平台的 `resources/dist/trizano-h3_<os>_<arch>[.exe]`（供本机 hub 安装远端 SSH/WSL/Windows 节点）。拉起本机节点前，`internal/standalone` 先按构建号把内嵌 `trizano-h3` 复制到 `<dataDir>/standalone-node/bin/<build>/trizano-h3[.exe]`（同构建直接复用，旧构建由节点守护进程的 `pruneBuilds` 自动回收），避免 Windows 下节点后台常驻占用安装目录导致桌面端自更新失败。切到 remote 模式调 `/_desktop/standalone/stop` 时会先停 hub 再通过 `node.Stop` 停掉本机节点；仅退出桌面应用时只停 hub。
- **Remote 模式**：连接外部已有 hub（支持在 `hubs.json` 保存多个 hub 组，每组包含用户填写的地址和 `ListEntries` 同步到的名册入口）。首次向远端入口发送票据前通过 `Hello` 校验并钉扎公钥（时钟偏差 ≤ 5 分钟）；多入口首次建连或故障恢复时以 250 ms 错峰竞速 `raceHello`；代理还会在 `EventService/Watch` 响应流上挂载 `rosterTap`，收到 `RosterChanged` 时后台刷新入口列表。

### 原生外壳与预览转发

- **单实例、按需窗口与托盘（`cmd/trizano/main.go`、`reaper.go`、`tray.go`）**：通过 `mygo.App.RequestSingleInstanceLock()` 保证单实例，二次启动触发 `OnSecondInstance` 唤起窗口；注册 `OnWindowAllClosed` 保证无窗口时继续常驻托盘。点击关闭按钮先 `Hide()` 到托盘，隐藏满 3 分钟且网页未通过 `/_desktop/dirty` 报告未保存编辑器改动时销毁 WebView 窗口以释放渲染/GPU 内存；点击托盘、动态列出的「等你处理」会话或系统通知时按需重建窗口（`StateKey` 恢复位置大小）并直达目标会话路由。真正退出时依次停止观察器、所有预览转发、standalone hub 与本地代理。
- **自动更新（`cmd/trizano/updater.go`、`desktop-go/mygo.json`）**：接入 MyGo `plugins/updater`（沿用内置 `zh-Hans` 窗口文案、默认开启后台自动检查、以 `updates.publicKey` 做 Ed25519 签名校验、更新说明取自根目录 `CHANGELOG.md`），并在 macOS 应用菜单与托盘菜单提供检查与重启入口；同时通过 `GET /_desktop/update`、`POST /_desktop/update/check`、`POST /_desktop/update/settings` 与 `POST /_desktop/update/relaunch` 驱动 Web 设置 → 关于里的「桌面应用」区块。本机独立模式下若本机节点仍有运行中轮次，触发重启前会弹出确认（「仍要重启」「等任务结束后重启」「取消」），本机任务在后台继续执行，界面短暂重连；连远程 hub 时不提示直接重启。
- **系统通知与角标（`internal/notify/`、`cmd/trizano/hooks.go`、`notify_darwin.go`、`notify_other.go`）**：Go 外壳是桌面端系统通知、提示音与角标的唯一 owner——复用本地代理的上游路由跑一条轻量 `EventService.Watch`（按需在 `attention` 跳变时查一次 `GetSessionView(lastTurns=1)` 取待处理提示标题），网页通过 `/_desktop/notify/settings` 同步通知偏好并仅保留前台应用内提示；提示音由系统通知自带声音发出，点击通知经 `OnNotificationClick` 唤起/重建窗口并直达会话。macOS 通过 `purego/objc` 直接调用 `UNUserNotificationCenter` 查询和申请通知权限，Windows 与 Linux 直接返回 `granted`。
- **预览端口转发（`internal/forward/forward.go`、`/_desktop/forwards/*`）**：`GET /_desktop/forwards`、`POST /_desktop/forwards/start`、`POST /_desktop/forwards/stop` 管理本地 `127.0.0.1:<port>` TCP 监听（同号端口、冲突返回 409 不换随机端口），每条连接经代理拨通当前 hub 的 `PreviewService.Dial` WebSocket，直接使用 `server/gen` 的 `nodev1.DialRequest`/`DialResponse` 编解码（首帧 `annotate = true`，完整支持 `close_write` 半关闭与中文 502 错误页）。
- **自定义标题栏**：macOS 使用 `mygo.TitleBarHiddenInset`，Windows/Linux 使用 `mygo.TitleBarHidden`（`TitleBarHeight: 36`）。预载脚本向页面注入 CSS 把 `[data-drag-region]` 设为 `--app-region: drag`、交互元素设为 `no-drag`（因此 `/_desktop/drag` 在 MyGo 下仅返回 200）；网页用 `--mygo-titlebar-inset-left/right` 给贴边顶栏留白，并调用 `/_desktop/window-theme` 经 `win.SetWindowButtonsTheme` 让系统窗口按钮跟随应用深浅色。
