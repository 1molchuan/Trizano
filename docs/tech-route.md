# 1molchuan-code 技术路线

> 状态：v0.2（2026-11-28），M1 已完成，按实现修订了 D2、D3、D9。原始需求见 [demand.txt](demand.txt)，参考仓库调研见 [references.md](references.md)。

## 1. 目标

一台常开的 Mac mini 作为中枢，统一管理分布在 Mac mini 本机和各台 VPS 上的编码智能体（Claude Code、Codex、Antigravity、Gemini CLI、OpenCode……）。不常开机的主力电脑通过浏览器访问 Mac mini 上的面板，安卓手机用 Kotlin 原生客户端远控。浏览器和手机看到的是同一份实时状态：任一端发消息、批准工具调用、回答提问，其他端立刻同步。

需求与落点对照：

| 需求 | 落点 |
|---|---|
| 1. 前端暴露在本地 web 端口，便于端口映射远程访问 | hub 直接在 `127.0.0.1:47900` 提供 Web UI 和 API。桌面壳只是加载同一地址的窗口，不需要像 ccd 那样给 Electron 打补丁（§4.6） |
| 2. 会话中可自由启动多种智能体，协议参考 Moshi / paseo | node 上的驱动层：`claude`、`codex`、`acp`（覆盖 agy、gemini、opencode 等）、`tui`，外加后期的 `observe`（§5） |
| 3. 必须有 GUI，设备管理学 t3code | Web UI fork 自 t3code `v0.0.22` 的 `apps/web`，层级为 设备 → 工作区 → 会话（§4.4） |
| 4. UI 风格接近 t3code | 保留 t3code 的布局、组件与交互；按其 `TRADEMARK.md` 换品牌名、logo 与主色（§4.4） |
| 5a. 新增机器时经 SSH 上传 server 并启动 | hub 通过系统 OpenSSH 引导，把 `molchuan-node` 装进不可变的版本目录并经 `attach` 接入（§6） |
| 5b. 以 API 为基础写 Kotlin 原生安卓端 | 用 Protobuf 定义单一契约，生成 Go、TS、Kotlin 三端代码，安卓端用 Compose 原生实现（§4.5、§7） |
| 6. 浏览器与安卓端授权，加设备指纹认证 | 照搬 ccd-android 的模型：浏览器用 passkey（Touch ID、指纹、Windows Hello），安卓用 Keystore 设备密钥，每次签名都过 BiometricPrompt（§8） |
| 实现方式：fork 早期提交，删功能但保留接口 | Web UI fork t3code 早期 tag 并保留其历史；后端用 Go 重写，并参考 paseo、t3code、orca 的实现；扩展点见 §10 |
| 不要防御性编程 | 工程原则见 §11 |

## 2. 总体架构

```
 主力电脑浏览器 ──┐
                  ├─ HTTPS（Cloudflare Tunnel / Tailscale Serve / 反代）
 安卓 Kotlin 端 ──┘          │
                             ▼
 ┌──────────────────── Mac mini（常开）─────────────────────┐
 │ molchuan（hub）  127.0.0.1:47900 · 管理 socket           │
 │  ├ Web UI（go:embed 静态资源）                           │
 │  ├ API v1：Connect（unary + server-stream）+ WS 终端     │
 │  ├ 授权：身份密钥 · 配对审批 · passkey · 设备密钥        │
 │  ├ 节点管理：SSH 引导 · 安装 · 版本 · 连接监督           │
 │  └ 事件总线：全局 seq · 回放缓冲 · resync                │
 │        │ unix socket（本机直连）                         │
 │ molchuan-node（本机节点）                                │
 └────────┼─────────────────────────────────────────────────┘
          │ ssh <host> ~/.1molchuan/node/<ver>/molchuan-node attach
          │ （stdio ⇄ node 的 unix socket，其上跑 h2c）
   ┌──────┴───────────────┬─────────────────────┐
 VPS-1 molchuan-node    VPS-2 molchuan-node    …
   ├ driver/claude   stream-json 控制协议 ⇄ claude CLI
   ├ driver/codex    JSON-RPC ⇄ codex app-server
   ├ driver/acp      ACP ⇄ agy acp / gemini --acp / opencode acp / …
   ├ driver/tui      PTY + tmux 跑原生 TUI
   └ pty · fs · git · worktree · transcript
```

三类进程：

- **hub（`molchuan`）**：只在 Mac mini 上运行。负责授权、对外 API、Web UI 静态资源、节点注册与连接、事件聚合。它不直接跑智能体。
- **node（`molchuan-node`）**：每台机器一个，Mac mini 自己也有一个。负责智能体进程、PTY、文件、git，以及会话的显示模型。它不对外开端口，只监听 `~/.1molchuan/node/run/node.sock`（0600）。
- **客户端**：Web（浏览器 / 可选桌面壳）和 Android。它们只连 hub。

## 3. 关键决策

### D1 后端用 Go，前端用 TypeScript，安卓用 Kotlin

hub 和 node 都是 Go 写的静态二进制（`CGO_ENABLED=0`）。

- **理由**
  - VPS 上零运行时依赖。orca 为了跑 Node 写的远端 runtime，要随包附带固定版本的 Node 24 和三套 libc 的 `node-pty` 预编译件。Go 交叉编译一条命令就能出 linux/darwin × amd64/arm64 四个产物。
  - 小 VPS 上内存占用低。
  - 智能体协议全是 stdio 上的 JSON（Claude stream-json、Codex JSON-RPC、ACP JSON-RPC），与实现语言无关。
  - Moshi Go 已经证明 Go 能把 transcript、PTY、mux、网关这一整套做好。
- **代价**：驱动层要用 Go 重写，参考 paseo、t3code、orca 的 TypeScript 实现（见 references.md）。
- **逃生口**：只有 TS SDK 的智能体，可以用一个小 TS sidecar 包成 ACP agent，经通用 `acp` 驱动接入。TS 只出现在 sidecar 里，不进入核心。
- **为什么不 fork t3code 或 paseo 的 server**：两者都要求每台 VPS 装 Node 运行时。t3code 的契约是 Effect Schema，只有 TS 能用，Kotlin 端只能手抄类型。paseo 的客户端是 Expo/RN，而且有一段 AGPL 时期。

### D2 Protobuf 作为单一契约，用 Connect 承载

- `proto/` 用 buf 管理，生成三端代码：Go（`connectrpc.com/connect/v2`，handler 直接收发 proto 消息）、TS（`@connectrpc/connect-web` + `@bufbuild/protobuf`）、Kotlin（`connect-kotlin` + protobuf-kotlin）。
- 对外 API 用 Connect 协议：unary 加 server-streaming 在 HTTP/1.1 上也能跑，对浏览器和隧道友好。默认 JSON 编码，抓包可读；安卓可以切 binary。
- 终端 I/O：浏览器不支持 Connect 双向流，所以 hub 在 `/nodes/{node}/molchuan.node.v1.TerminalService/AttachTerminal` 这个过程路径上接受 WebSocket 升级。每条二进制消息就是一个 protobuf 编码的 `AttachTerminalRequest` 或 `AttachTerminalResponse`（start、input、resize / snapshot、output、exited）。这样不用另定帧格式，浏览器和安卓也共用同一套契约。hub 校验 `Origin`：要么与请求的 Host 相同，要么在 `--origin` 列表里。
- hub 到 node 走 HTTP/2（h2c 跑在 ssh stdio 上），双向流可用，终端在这一段直接用 bidi stream。
- 生成代码不手改。契约要变，只改 proto，并遵守 buf 的 breaking 检查。

### D3 按 URL 路径前缀路由到节点

- 契约分两层：
  - `molchuan.node.v1`：节点自己的 API，资源名在节点内部，如 `sessions/{id}`、`workspaces/{id}`。
  - `molchuan.hub.v1`：hub 自己的 API，包括节点列表、合并后的事件流，以及后续的授权和设备。
- hub 把 `/nodes/{node}/<procedure>` 原样反向代理到该节点，只去掉路径前缀，不解码消息体，所以 unary、server-stream 和以后的接口都自动可用，路由层不随方法增加。
- 客户端为每个节点建一个 base URL 为 `/nodes/{node}` 的 Connect transport。全局唯一的键是 (节点 id, 资源名)。
- hub 的事件流用 `NodeEvent{node, event}` 包装节点事件，客户端由此知道每条事件属于哪个节点。

### D4 显示模型在 node 端归一化，客户端是薄渲染器

这是 ccd-android 的经验：版本相关的知识留在服务端，客户端只画 item。

- **归一化模型**：node 把各驱动的事件统一成一套模型，设计参考 paseo 的 `AgentStreamEvent`、`AgentTimelineItem`、`ToolCallDetail`、`AgentPermissionRequest`。
- **事件**：
  - `items{rev, upsert[], remove[]}`
  - `delta{rev, item, append}`：流式文本，约 60 ms 合批
  - `turn`、`attention`、`session`
- **rev**：每个会话一个单调递增的 `rev`。客户端发现 `rev` 断档，就重拉该会话视图。

### D5 hub 到 node 的传输：OpenSSH 加 `attach`

- 用系统 `ssh`，自动沿用用户的 `~/.ssh/config`、ProxyJump、ssh-agent、FIDO 密钥。开 ControlMaster 复用连接，ControlPath 放在 hub 的数据目录下。
- 连接命令是 `ssh <host> ~/.1molchuan/node/<ver>/molchuan-node attach`。`attach` 把 stdio 桥接到 node 守护进程的 unix socket，守护进程不在就先拉起再桥接。hub 把这个 ssh 子进程的 stdin/stdout 当作 `net.Conn`，在上面跑 h2c。
- 好处：远端不开端口，也不要求 sshd 允许端口转发。这是 orca 的 "stdio bridge" 思路，但由同一个 Go 二进制完成，不依赖远端有 Node。
- Mac mini 本机的 node 直接连 unix socket，代码路径和远端一致，只换一个 `Dialer`。

### D6 不可变的版本化安装

- 每个构建装进 `~/.1molchuan/bin/<sha12>/molchuan-node`（目录名是可执行文件 sha256 的前 12 位，也就是"构建指纹"）；守护进程的状态在 `~/.1molchuan/node/`。
- 流程：
  1. 流式上传到 `.partial`。
  2. 校验 sha256。
  3. 写 `.ok` 标记。
  4. 原子 `mv`。
- 连上后比较守护进程上报的构建指纹（`NodeInfo.build`）和 hub 带的版本：不一致且没有正在进行的对话时，调 `SystemService.Shutdown` 让旧守护进程退出，再用新构建 `attach` 拉起；有对话在进行就先沿用旧的，下次连接再换。
- 旧构建目录的回收还没做。
- 这是 orca orcad 安装模型的精简版，去掉了它的 activation journal 和 fence 层。

### D7 会话存活与恢复

- **结构化驱动**（claude、codex、acp）：智能体进程归 node 管。node 升级或重启后，用原生句柄恢复：`claude --resume <id>`、codex thread resume、ACP `session/load`。node 持久化每个会话的 `native_handle`。
- **`tui` 驱动**：会话跑在 tmux 里，独立于 node 存活，node 重启后重新 attach。

### D8 授权模型沿用 ccd-android

详见 §8。远程浏览器访问必须走 HTTPS 源，因为 WebAuthn 和 WebCrypto 只在 secure context 下可用。纯 IP 加端口映射的 http 不在支持范围内。

### D9 Web UI fork t3code `v0.0.22`，保留设计系统，重写业务组件

- 基点：t3code `v0.0.22` = `f4c9418d40`（2026-05-04，MIT）。
- 导入方式：`git subtree split --prefix=apps/web` 拆出 `apps/web` 的 824 个提交，再用 `git subtree add --prefix=web` 带历史并入（合并提交 `a6ebdf8`）。以后可以按路径从上游 cherry-pick。
- 原计划是换掉数据层、保留业务组件。实际看过代码后改了策略：t3code 的业务组件直接依赖它自己的 orchestration 读模型（`ChatView.tsx` 138KB、`Sidebar.tsx` 125KB、`store.ts` 68KB，处处引用 `@t3tools/contracts` 的类型），给它们写适配层等于在前端重建一遍 t3code 的服务端模型。
- 现在的做法：
  - 保留：`components/ui/*` 原语（Base UI + shadcn 风格）、`index.css` 主题 token、侧栏布局与可拖拽宽度、主题切换。
  - 重写：侧栏、新建会话页、会话时间线、Composer、权限卡片、工作区目录选择，按 t3code 的结构与样式实现，直接用我们的契约。
  - 删除：t3code 的其余业务代码和品牌资源，都留在历史里可以找回。
  - 换品牌：名称、图标、主色（青色 `oklch(0.52 0.1 200)`）、字体栈都换掉，不用 T3 的资源。
- `web/LICENSE-t3code` 按 MIT 要求保留 t3code 的版权与许可声明。

### D10 桌面壳可选，放后期

如果需要在 Mac mini 上有原生窗口、托盘和通知，就从 t3code 的 `apps/desktop` 精简出一个 Electron 壳，只做两件事：用 launchd 托管 hub，用窗口加载 `http://127.0.0.1:47900`。浏览器和桌面壳是同一个前端。

## 4. 组件设计

### 4.1 hub（`server/cmd/molchuan`）

| 模块 | 职责 |
|---|---|
| `hub/auth` | 身份密钥，hello 签名，配对，passkey（`go-webauthn/webauthn`），设备密钥登录，token 签发与吊销 |
| `hub/devices` | 客户端设备注册表：浏览器、安卓、管理员、将来的 agent 设备 |
| `hub/nodes` | 节点注册表（来源是 `~/.ssh/config` 加手动添加），引导、安装、连接监督、版本管理 |
| `hub/router` | 按资源名把 node 级请求转给 node 客户端 |
| `hub/events` | 汇总各 node 的事件流，分配全局 `seq`；回放缓冲（时间窗加条数加字节上限）；客户端 `Watch(since)`，接不上就发 `resync` |
| `hub/webui` | 用 `go:embed` 提供 `web/dist`，`/assets/*` 设 `private, immutable` |
| `hub/store` | SQLite（`modernc.org/sqlite`，无 CGO）：设备、token 哈希、配对、节点、会话索引缓存 |
| 管理 socket | `<data>/admin.sock`，数据目录是 0700，所以只有 hub 所在的用户能连。`molchuan pairings / approve / deny / devices / revoke` 走它，不需要另外的管理令牌 |

端口选 47900，避开 ccd bridge 在同一台 Mac mini 上已占用的 47800/47809。

### 4.2 node（`server/cmd/molchuan-node`）

| 模块 | 职责 |
|---|---|
| `node/daemon` | `serve`（守护进程，监听 unix socket）和 `attach`（stdio 桥） |
| `node/session` | 每个会话一个 actor goroutine，是该会话状态的唯一所有者；维护显示模型（items 和 rev），持久化 native handle |
| `node/driver/*` | 智能体驱动，见 §5 |
| `node/agents` | 探测本机已装的 CLI（`claude`、`codex`、`agy`、`gemini`、`opencode` 等）的版本、登录态、可用模型 |
| `node/pty`、`node/mux` | PTY（`creack/pty`）；tmux 会话管理（将来可加 zellij、herdr，接口参考 Moshi 的 mux drivers） |
| `node/fsx`、`node/gitx` | 浏览目录，读文件，git status/diff（供 DiffPanel），worktree |
| `node/store` | SQLite：工作区、会话、items、终端元数据 |

### 4.3 契约（`proto/`）

```
proto/molchuan/common/v1   资源名、错误码、分页、时间
proto/molchuan/node/v1     WorkspaceService · SessionService · AgentService · TerminalService · FileService · GitService · EventService
proto/molchuan/hub/v1      AuthService · DeviceService · NodeService · 以及转发 node/v1 服务时带 nodes/{node} 的资源名
```

hub 公共 API（v1）的核心方法：

- **AuthService**：`Hello`、`PairStart`、`PairStatus`、`PairFinish`、`LoginStart`、`LoginFinish`、`PasskeyOptions`、`PasskeyVerify`、`Logout`、`Me`
- **DeviceService**：`ListDevices`、`RevokeDevice`、`ListPairings`、`ApprovePairing`、`DenyPairing`
- **NodeService**：`ListSshHosts`、`AddNode`、`RemoveNode`、`ProbeNode`、`InstallNode`、`ListNodes`
- **WorkspaceService**：`ListWorkspaces`、`CreateWorkspace`（已有目录、clone 或 worktree）、`BrowseDir`
- **SessionService**：`ListSessions`、`CreateSession`（参数：智能体、模型、模式）、`GetSessionView`（分页）、`SendMessage`、`Interrupt`、`RespondPermission`、`SetMode`、`SetModel`、`CloseSession`
- **AgentService**：`ListAgents`（节点上可用的智能体及其能力）
- **TerminalService**：`CreateTerminal`、`ListTerminals`、`KillTerminal`、`AttachTerminal`（双向流；浏览器经 hub 走 WS）。终端是 node 守护进程里的 PTY，跑用户的登录 shell，保留最近 256KB 输出。新接入的客户端先收到这段输出作为快照；跟不上输出的客户端会被断开，重连后从快照重新开始。多个客户端可以同时接入，尺寸以最后一次 resize 为准。守护进程退出（包括升级替换）时终端随之结束，以后用 tmux 做持久化
- **FileService / GitService**：`ReadFile`、`Status`、`Diff`
- **EventService**：`Watch(since_seq)` server-stream。事件类型有 `hello{seq, resumed}`、`node`、`session`、`session_removed`、`items`、`delta`、`turn`、`attention`、`resync`

### 4.4 Web（`web/`，fork 自 t3code）

- **技术栈**：沿用 `v0.0.22` 的 React 19、Vite、TanStack Router、Tailwind v4、shadcn 风格组件、zustand。包管理从 bun 换成 pnpm。
- **信息架构**：
  - 侧栏：设备（在线状态、智能体数）→ 工作区 → 会话
  - 主区：ChatView，包括时间线、工具调用分组、权限/计划/提问卡片、Composer（选智能体、模型、模式）
  - 右侧：Diff、文件
  - 底部：终端抽屉
  - 设置：设备与授权、节点、智能体
- **视觉**：沿用 t3code 的 `index.css` token 结构、布局变量（topbar 高度、`--chat-content-max-width`）和组件密度。t3code 的 `TRADEMARK.md`（2026-11-23）主张名称、logo 和 visual trade dress，所以要换品牌名、logo、主色，字体也自选，不照抄 T3 标识。
- **状态同步**：全局只有一条 `EventService.Watch` 流，所有视图从 store 派生。断线后带 `since` 重连，`resync` 时重拉。

### 4.5 Android（`android/`）

- Kotlin 加 Jetpack Compose，不用 WebView。单个 `app` 模块，包 `top.onemolchuan.code`，minSdk 31（主人的 HarmonyOS 4.3 等于 Android 12）。
  - AGP、Kotlin、Compose 的版本和 ccd-android 一致，构建时尽量复用同一份 Gradle 缓存。
- 契约：Gradle 的 protobuf 插件直接从仓库的 `proto/` 生成 java-lite、kotlin-lite 和 connect-kotlin 客户端，与 Go、TS 同源。生成器 `protoc-gen-connect-kotlin` 是一个自带依赖的 jar，经单独的 Gradle 配置解析后按路径交给插件。connect-kotlin 用 0.9.0，这是基于 Kotlin 2.2 的最后一个版本。
- 网络层（`net/Hub`）：OkHttp 加 protobuf 二进制编码，token 由拦截器加在 `Authorization` 上。
  - 普通调用读超时 40 秒，容得下 25 秒的配对长轮询；事件流读超时 45 秒，hub 每 15 秒有心跳，超时就说明连接已死。
  - connect-kotlin 默认给每次调用 10 秒期限，已关掉，否则事件流和长轮询都会被它截断。
- 账户（`auth/Account`）：
  - Hello 验签，并钉住配对时 hub 的公钥。
  - 设备密钥配对，签名前要过指纹或锁屏；token 失效后用设备密钥重新登录。
  - hub 拒绝 token 时退回"需要登录"。
  - 签名和存储都是接口：`DeviceKey`（Keystore，BiometricPrompt）和 `SecureStore`（Keystore AES-GCM 加密的 SharedPreferences）是手机上的实现。
- 同步（`state/Store`）：Web 端 `sync.ts` 和 `timeline.ts` 的直接移植。只在 App 处于前台（`STARTED`）时保持事件流，按 `seq` 续传，按 `rev` 合并时间线，有缺口就重载。
- 界面：
  - 首页：机器、工作区、会话，以及待批准的配对卡片。
  - 会话页：Markdown 回复、可展开的工具调用和 diff、批准卡片、待办、输入框、模型和模式切换。
  - 新建会话页、设备与登录页。
  - 配色与 Web 一致，跟随系统深浅色。
- release 构建开启 R8 缩减，约 5MB。connect-kotlin 通过反射调用消息类的 `getDefaultInstance`，所以 `proguard-rules.pro` 要保留它，否则事件流一条也解不出来。
- 后台：登录后启动 `ConnectionService` 前台服务（低优先级的常驻通知），由它保持事件流。`Store` 归应用所有，界面和服务共用同一份。App 不在前台时：
  - 会话进入"等你回应"，就发一条高优先级通知。工具批准和计划类通知直接带"允许 / 拒绝"按钮，其中"允许"要求手机已解锁；提问类要打开 App 回答。
  - 一轮结束或出错，发"已完成 / 出错了"通知。
  - 在任何一端回应后，提醒都会自动撤掉。点通知直接打开对应会话。
- 尚未做：终端、添加工作区。
- 用户的华为机没有 GMS，所以不依赖 FCM 和 passkey，后台通知完全靠前台服务保持的事件流。

### 4.6 关于"暴露 Electron 前端到 web 端口"

ccd 补丁要解决的是：Claude Desktop 的前端被锁在 Electron 里。本项目从一开始就把前端做成 hub 托管的 Web 应用，所以：

- 浏览器、桌面壳、端口映射访问的都是同一个 `127.0.0.1:47900`。
- hub 只绑 127.0.0.1，对外暴露由用户自选的隧道或反代完成，推荐 Cloudflare Tunnel 或 Tailscale Serve，因为它们自带 HTTPS。
- ccd 的经验照用：静态资源设 `private`，避免被 CDN 边缘缓存后绕过登录；事件流设心跳和断线回放；单 host 连接数要控制，所以事件只走一条流。

## 5. 智能体驱动层

### 5.1 接口

形状参考 paseo 的 `AgentClient`/`AgentSession` 和 t3code 的 `ProviderAdapter`。

```go
type Driver interface {
    Kind() string                                   // "claude" | "codex" | "acp" | "tui"
    Probe(ctx context.Context) (Availability, error) // 是否已安装、版本、登录态、模型目录
    Open(ctx context.Context, spec SessionSpec) (Session, error)
    Resume(ctx context.Context, handle NativeHandle) (Session, error)
}

type Session interface {
    Events() <-chan Event             // 归一化事件：timeline / permission / mode / usage / turn
    Send(ctx context.Context, in UserInput) error
    Steer(ctx context.Context, in UserInput) error
    Interrupt(ctx context.Context) error
    Respond(ctx context.Context, id string, r PermissionResponse) error
    Configure(ctx context.Context, opt Options) error // 模式、模型、思考等级
    Handle() NativeHandle
    Close() error
}
```

### 5.2 内置驱动

| 驱动 | 对接方式 | 参考实现 |
|---|---|---|
| `claude` | 直接启动 `claude` CLI，走 stream-json 输入输出，加 `control_request`/`control_response` 控制协议（`initialize`、`can_use_tool`、`set_permission_mode`、`set_model`、`interrupt`…）。这正是 Claude Agent SDK 在底层做的事 | orca `src/main/claude/claude-stream-json-connection.ts`、paseo `providers/claude/agent.ts`、t3code `ClaudeAdapter` |
| `codex` | 启动 `codex app-server`，走 stdio 上的 JSONL JSON-RPC。类型从 openai/codex 的 `codex-rs/app-server-protocol` JSON schema 生成 Go 代码，和 t3code 的 `effect-codex-app-server/scripts/generate.ts` 同一思路 | paseo `codex-app-server-agent.ts`、t3code `CodexAdapter`、orca `src/main/codex/app-server/` |
| `acp` | 通用 ACP 客户端，类型从 ACP 官方 schema 生成。智能体由配置注册：`{id, command, args, env, dialect}` | orca `src/main/acp/`（含 `acp-dialects/*`）、paseo HEAD `acp-agent.ts`（Apache-2.0） |
| `tui`（原生界面） | 已实现为"智能体终端"：每个驱动用 `Interactive()` 声明自己的交互式 CLI（`claude`、`codex`、`agy`、`gemini`、`opencode`、`copilot`），`CreateTerminal{agent}` 在工作区的 PTY 里启动它，多个客户端可同时接入，和 shell 终端共用快照与 WS 桥。尚未做：放进 tmux 以便节点重启后存活，以及启动时注入提示词 | orca `src/shared/agent-launch/catalog/tui-agent-config.ts` |

`acp` 驱动的实现要点：

- Codex 和 ACP 共用 `node/driver/rpc`：JSON-RPC 请求与应答配对、通知分发，Codex 不带 `"jsonrpc"` 字段，ACP 带 `"2.0"`。
- 客户端不声明文件系统和终端能力，智能体用自己的工具，需要授权时走 `session/request_permission`，映射成提示卡片；中断时按协议把未决的授权回复为 cancelled。
- 恢复会话用 `session/load`；它会重放历史，这期间的 `session/update` 全部忽略，因为节点已经存着这些 item。
- 模型和模式按会话协商（`configOptions` 里 category 为 model 的选项，或旧的 `models`），驱动发出 `Options` 事件；节点记住每个智能体最近一次的目录，用 `AgentsChanged` 推给客户端，之后新建会话就能直接选模型。

`acp` 预置的注册项：

| 智能体 | 命令 |
|---|---|
| Antigravity | `agy acp`（agy ≥ 1.5 原生支持） |
| Gemini CLI | `gemini --acp` |
| OpenCode | `opencode acp` |
| GitHub Copilot | `copilot --acp` |
| Qwen Code | `qwen --acp` |
| Grok | `grok agent stdio` |

Claude 和 Codex 也能经 ACP 适配器（`@agentclientprotocol/claude-agent-acp`、`codex-acp`）接入，作为原生驱动出问题时的备选。

### 5.3 后期：`observe` 模式

这是 Moshi 的思路：读取在面板外启动的会话落盘的 transcript（`~/.claude/projects/**/*.jsonl`、`~/.codex/sessions/**`），按智能体各自的 reducer 归一化成同一套 items，就能在面板里旁观和接管。Moshi Go 的二进制里能看到每种智能体各有一个 `*TranscriptReducer`，说明这条路可行。它是闭源软件，只借鉴思路，不碰代码。

## 6. 多机管理（SSH 引导）

新增机器的流程：

1. `ListSshHosts` 解析 `~/.ssh/config`，用户选择或填写一个 host。
2. 探测：执行 `ssh <host> 'uname -sm; printf %s "$HOME"; ls ~/.1molchuan/node'`，得到 os/arch 和已装版本。
3. 安装（缺版本时）：
   1. 通过 `ssh <host> 'mkdir -p … && cat > ….partial'` 从 stdin 流式上传对应架构的 `molchuan-node`。不依赖 SFTP。
   2. 校验 sha256。
   3. 写 `.ok` 标记。
   4. 原子 `mv`。
4. 连接：执行 `ssh <host> ~/.1molchuan/node/<ver>/molchuan-node attach`，在上面跑 h2c，然后：
   1. 握手：协议版本区间加 capability 列表，参考 orca `protocol-version.ts`。
   2. 订阅 `EventService.Watch(since=node_seq)`。
5. 监督：断线后指数退避重连，状态（connecting、online、offline、upgrading）作为 `node` 事件推给客户端。
6. 升级：hub 版本变化后，在连接时安装新版 node。等该 node 没有运行中的 turn 时让守护进程退出，由新版 `attach` 拉起。结构化会话按 D7 恢复，`tui` 会话不受影响。

hub 发布包内附带 `molchuan-node` 的 linux-amd64、linux-arm64、darwin-amd64、darwin-arm64 四个产物。

## 7. 事件与同步

- **node**：每个会话由 actor 产生事件，带会话内 `rev`。node 级别还有一个 `node_seq`，配一个本地回放窗口。
- **hub**：
  - 每个 node 连接上一个 `Watch(since=node_seq)`，收到的事件再分配全局 `seq`，放进回放缓冲。
  - 客户端调用 `Watch(since=seq)`；能续上就回放，续不上就发 `resync`，客户端重拉视图。
  - `seq` 起点取 hub 启动时间戳（ccd 的做法），所以 hub 重启后不会被误判为小断档。
- **任意端操作，全端同步**：消息发送、排队消息、权限应答都以 node 上的状态为准，经事件流广播。一个设备上的批准会让其他设备上的同一张卡片消失。
- **大负载**（长工具输出、图片）：事件里只带引用，客户端另行按 `GetSessionItem` 拉取。

## 8. 授权

| 环节 | 设计 |
|---|---|
| hub 身份 | P-256 密钥，存在 `<data>/identity.pem`（PKCS#8，0600）。`instanceId = sha256(spki)` 的前 16 个十六进制位。客户端配对时钉住公钥，此后每次连接先做 `Hello`：hub 签 `molchuan-hello-v1\n{base64url nonce}\n{ts}`，客户端验签通过才发送 token。所以地址和域名可以随便换，不用重新配对 |
| 配对 | `StartPairing{title, passkey 或 device_key}` 返回配对 id、6 位码和证明要求（passkey 的创建参数，或设备密钥要签的 challenge）；`FinishPairing` 交上证明；主人在已登录设备的批准卡片或 hub 上的 `molchuan approve <code>` 核对码后批准；客户端用 `AwaitPairing` 长轮询（每次最多 25 秒），批准后直接拿到 token。只有交过证明的配对能被批准。设备在取走登录的那一刻才入库，批准了却没取走的配对不留痕迹。限制：3 分钟有效，同时最多 3 个待处理，10 分钟内最多发起 10 次 |
| 首台设备 | 和其他设备一样配对，由主人在 Mac mini 上运行 `molchuan approve <code>` 批准。hub 日志会打印待批准的码和这条命令。不设免审批的引导码 |
| 浏览器 | WebAuthn passkey，要求 user verification 和 resident key，由平台认证器完成指纹、Touch ID、Windows Hello 验证。每个 passkey 单独算一台设备，user handle 就是设备 id，登录用可发现凭据，不需要先输入用户名。rpId 取 origin 的主机名；允许的 origin 由 `--origin` 配置，默认只有 `http://localhost:<port>`。IP 地址不能做 rpId，所以本机要用 localhost 打开 |
| 安卓 | Keystore secp256r1 密钥，`setUserAuthenticationParameters(0, BIOMETRIC_STRONG or DEVICE_CREDENTIAL)`，每次登录签名都走 BiometricPrompt 的 CryptoObject。配对签 `molchuan-pair-v1\n{pairing}\n{base64url challenge}`，登录签 `molchuan-login-v1\n{login}\n{base64url challenge}` |
| token | 32 字节随机数，库里只存其 sha256。30 天滑动续期，最多每小时续一次。用 `Authorization: Bearer` 或 `HttpOnly; SameSite=Strict` cookie 携带；登录和配对的响应会设置 cookie，安卓忽略它 |
| 吊销 | 吊销设备时删除它的全部 token，并取消它所有进行中的请求，事件流和终端 WS 立即断开 |
| 设备类型 | `passkey`、`device key`。管理身份不是设备，而是能打开管理 socket 的本机用户 |
| 公开路径 | 只有 `AuthService` 和 Web 静态资源不需要登录；hub API 和 `/nodes/` 下的节点 API 都要。转发头（`CF-Connecting-IP`、`X-Forwarded-For` 等）只用来显示配对请求的来源，不参与任何授权判断 |

远程访问：hub 仍只监听 `127.0.0.1:47900`，由 Cloudflare Tunnel、Tailscale Serve 或反向代理提供 HTTPS，并在启动 hub 时加上对外地址，例如 `molchuan --origin https://code.example.com`。

## 9. 仓库布局（规划）

```
1molchuan-code/
├─ proto/                  buf 模块
├─ server/                 Go module：github.com/1molchuan/1molchuan-code/server
│  ├─ cmd/molchuan/        hub 与 CLI（内嵌 web/dist）
│  ├─ cmd/molchuan-node/   节点守护进程（serve / attach）
│  ├─ hub/                 auth · devices · nodes · router · events · webui · store
│  ├─ node/                daemon · session · driver/{claude,codex,acp,tui} · agents · pty · mux · fsx · gitx · store
│  ├─ sshx/                OpenSSH 控制、探测、安装、attach 连接
│  └─ gen/                 buf 生成的 Go 代码
├─ web/                    fork 自 t3code v0.0.22 的 apps/web（保留历史）
├─ packages/proto-ts/      buf 生成的 TS 代码
├─ android/                Kotlin + Compose
├─ desktop/                （后期，可选）Electron 壳
├─ docs/
└─ references/             参考仓库（已 gitignore）
```

## 10. 删减时保留的接口

| 扩展点 | 首版实现 | 预留 |
|---|---|---|
| `driver.Driver` | claude、codex、acp、tui | cursor、opencode 专用驱动、pi、observe |
| `sshx.Dialer`（node 连接） | local（unix socket）、ssh | relay、tailscale、WSL |
| `auth.Method` | passkey、devicekey、admin | oidc、agent 设备 |
| `notify.Sink` | 事件流内的 `attention` | FCM、ntfy、webhook |
| `mux.Driver` | tmux | zellij、herdr |
| Web 侧 | 保留 t3code 的 command palette、设置分区、多 provider 选择器结构 | 删掉 marketing、托管配对、Clerk、桌面专属环境代码 |

## 11. 工程原则（不写防御性代码）

- **只在信任边界校验**：网络入口（授权、资源名、proto 字段约束）校验一次，内部代码信任类型，不重复判空，不写"以防万一"的分支。
- **失败显式上报**：错误带 code 一路冒泡到 UI。不吞错误，不静默降级，不用默认值掩盖缺失。
- **单一所有者**：每块状态只有一个 owner（会话 actor、节点连接 supervisor），只通过消息修改，不靠锁去兜并发。
- **重试只放在连接层**：SSH 重连、事件流续传有上限，并有可见状态。业务层没有隐式重试。
- **契约驱动**：类型从 proto 生成，生成代码不手改。
- **按需抽象**：先做 4 个驱动和 2 种 Dialer，不为想象中的需求加层。

## 12. 里程碑

| 阶段 | 交付 | 验收 |
|---|---|---|
| M0 立项 ✅ | 需求、技术路线、参考调研、git 库 | `d8e6bd0` |
| M1 骨架与契约 ✅ | buf 和 proto v1；Go 的 hub 与 node；本机 node 走 `attach` 加 unix socket；`claude`、`codex` 驱动；导入 t3code web 并重写业务组件 | 端到端测试和无头浏览器演练（用模拟 `claude` CLI）通过：新建会话、流式输出、批准工具调用、多轮对话。真实智能体需要目标机器上 CLI 已登录 |
| M2 多机 ✅ | SSH 探测、安装、attach，节点监督与升级，多节点侧栏，添加/移除机器；终端（node 上的 PTY，hub 把 WS 桥接到 bidi 流，Web 端 xterm 抽屉） | 已通过：用临时 sshd 的端到端测试和浏览器演练，覆盖添加机器、自动安装、远端会话、换构建后自动替换守护进程且会话保留。终端的端到端测试经 hub 的 WS 驱动真实 shell，覆盖命令执行、resize、第二个客户端的快照、退出码、关闭，以及未登录和跨站 Origin 被拒；浏览器演练覆盖多标签、切换恢复、收起再打开、shell 退出 |
| M3 授权 ✅（隧道实测待做） | 身份密钥与 Hello 签名，配对审批（Web 卡片和 CLI），passkey 与设备密钥登录，token 与 cookie，吊销断流，管理 socket，Web 登录/配对/设备管理界面 | 已通过：Go 端到端测试走完设备密钥的整套流程（验签 Hello、CLI 批准、再次登录、cookie、吊销断流、退出）；无头 Chromium 用虚拟认证器演练两个浏览器的 passkey 配对、浏览器内批准、吊销与重新登录。经真实 HTTPS 隧道登录还没实测 |
| M4 多智能体 ✅（tmux 持久化未做） | `acp` 通用驱动（Antigravity、Gemini CLI、OpenCode、Copilot），智能体探测，按会话协商的模型/模式；提问卡片：Claude 的 AskUserQuestion 渲染成可多题、可多选、可自由作答的卡片，答案按工具约定放进 `updatedInput.answers`，Web 与安卓都能回答；原生界面：任一智能体的交互式 CLI 可以直接跑在终端里（每个驱动声明自己的 `Interactive()` 命令，`CreateTerminal{agent}` 启动），侧栏与会话并列，有全屏终端页 | ACP 的 fixture 测试通过；用本机 OpenCode 的免费模型实测过一轮完整对话。提问卡片：端到端测试从 hub 回答两道题（含多选），确认答案以正确格式到达 CLI，答案数不符时被拒；Kotlin 契约测试和浏览器、模拟器演练也各答过一次。原生界面：端到端测试经 hub 的 WS 与假 claude 的交互模式往返并正常退出，未知智能体被拒；浏览器演练从新建页打开、交互、关闭 |
| M5 Android ✅ | Kotlin Compose 客户端：设备密钥加指纹配对与登录，Hello 钉住 hub 公钥，事件流同步，会话浏览与对话，批准工具调用与回答提问，新建会话，批准其他设备的配对，设备管理；前台服务保持连接，待批准与完成通知，通知内允许/拒绝，点通知打开会话 | 已通过：JVM 契约测试用 Kotlin 客户端驱动真实 hub（软件密钥配对后由 CLI 批准、同步、会话与批准、退出再登录、吊销后停止同步）；模拟器实测 debug 和 R8 缩减后的 release 包，覆盖指纹/锁屏配对、长轮询超过 25 秒后批准、浏览与回应、发消息、新建会话、批准另一台设备、深色模式；后台时新会话等待批准会弹出带按钮的通知，通知里"拒绝"直接生效并换成"已完成"通知，点通知打开对应会话 |
| M6 打磨 | observe 模式、worktree、Diff 面板、git 操作、桌面壳（可选）、版本回收 | 按需排期 |

## 13. 风险

| 风险 | 应对 |
|---|---|
| Claude 的 stream-json 控制协议不是公开承诺的稳定 API | 按 Claude Code 版本录制 fixture 做回放测试；备选走 `claude-agent-acp`（ACP） |
| Codex app-server 协议演进快 | 类型从官方 JSON schema 生成，升级时重新生成，并跑 fixture 回放测试 |
| Connect 流式响应经过 Cloudflare Tunnel 时可能被缓冲 | M1 就实测。如果有问题，事件流改用 SSE 承载同一套 proto JSON 消息，契约不变 |
| t3code 商标与 trade dress | 换品牌名、logo、主色，只借鉴结构和交互 |
| paseo 的 AGPL 窗口（2026-02-25 至 08-26） | 只参考 MIT 窗口或 Apache-2.0 之后的代码，详见 references.md |
| agy 闭源，其 ACP 行为随版本变化 | 用 dialect 配置隔离差异，并在注册项里写明最低版本 |
