# 原生界面迁移计划

把 Trizano 的界面从“WebView 里的 React 网页”迁到 MyGo 自己绘制的原生界面：桌面端不再起 WebView，同一份 Go 代码编成 WebAssembly 在浏览器里跑。目标是与现有网页 **1:1**：长相、信息层级、交互都以 `web/src` 为准。

## 1. 为什么做

桌面端的内存下不去。实测（v0.13.0，Windows，开着 IDE）WebView 渲染进程 505 MB；拆开看，WebView 空载约 220 MB（另有 GPU 进程约 106 MB），Monaco 约 133 MB，这两块与我们的代码无关，优化不掉。

原型（`native/`，会话列表 + 时间线 + 输入框，连真实 hub）的结论：

| 问题 | 结果 |
|---|---|
| 内存 | Windows 真机 88 MB；Linux CPU 绘制下空窗口 62 MB，481 条的长会话 107 MB |
| 中文输入 | 原生窗口与浏览器里候选框、回车都正常（组字期间回车由框架拦下） |
| 浏览器 | 桌面浏览器正常；手机浏览器修了两处（长文字上滑动变选字、键盘挡输入框）后可用 |

## 2. 已定的事

- **范围**：桌面 + 浏览器。浏览器最终也换成 wasm 版并删除 `web/`；安卓继续用 Kotlin 端，不在本计划内。
- **没有原生对应的内容**（网页预览；桌面端 PDF、docx 已改为原生渲染）：桌面上按需嵌一块 WebView，关掉即销毁；浏览器里用页面自己的 HTML 元素叠在画布上。
- **IDE 编辑器**：用 MyGo 的 `ui/editor`（含 `DiffView`），不再用 Monaco。
- **框架版本**：`github.com/egoist/mygo` 1.0（现为 v1.0.0-beta.6）。1.0 的视图只运行一次、靠信号更新，与 0.x 不兼容；现有桌面外壳 `desktop-go/` 仍在 v0.11.1，到第 5 阶段再升级。
- **过渡期**：现有桌面端和网页照常发版；浏览器新版放在 hub 的 `/native/` 下与网页并存，功能齐了再切到 `/`。

## 3. 结构

```
native/                      独立 Go 模块，replace ../server（用 server/gen 的 proto 与 connect 客户端）
  state/                     模型契约：主线程上的信号；一个实体一个稳定指针；视图只读信号、只经 Actions 发起操作
  live/                      与 hub 同步（web/src/state/sync.ts、timeline.ts 的对应实现）
  client/                    配对登录与凭证（桌面：设备密钥；浏览器：cookie + passkey）
  fixture/                   示例数据与假的 Actions，界面开发和测试不依赖 hub
  app/
    theme/  icon/            网页主题 token 与图标的对应物，所有视图只从这里取颜色、尺寸、图标
    sidebar/ timeline/ composer/ connect/ …   各块界面，一块一个包
  cmd/trizano-native/        入口（桌面与 js/wasm 共用）；serve-web 子命令
  cmd/shot/                  无显示器截图
  web/                       浏览器外壳（index.html、构建脚本）
```

约定：

- **状态只有一个 owner**：模型在主线程；网络 goroutine 只收发，结果经 `Post` 落到信号。纯界面状态（面板布局、草稿、折叠、设备设置）留在各自的包里，不进 `state`。
- **视图直接调 connect 客户端**（与网页组件一致），不为每个 RPC 包一层方法。调用经按组件的作用域发起：`scope := act.Scope()`（视图创建时取，随组件销毁而取消），`scope.Do(fn, done)` 在主线程外执行、结束后在主线程回调 `done(err)`，返回的句柄可取消这一次调用；服务端流在 `fn` 里用 `scope.Post` 逐条回报。认证后的 HTTP（上传、图片、Range 读取）从 `act.Hub()` / `act.Node(id)` 取客户端和地址。
- **时间线按“谁在看”计数**：`act.Watch(key)` 声明一个视图在显示它，全部释放后进入只留最近几条的淘汰队列；分栏、侧边对话、子智能体浮层各自 Watch。节点续不上时重拉所有被 Watch 的时间线。
- **多处共用的读取要有共用模块**：条目明细（`itemDetails`）、Git 状态、审阅、知识这类被多个视图读的数据，各有一个带合并在途请求和缓存的模块，经 `act.OnNodeEvent` 订阅事件；视图不各自发请求。
- **导航不在模型里**：当前页面、分栏布局属于外壳（`app/nav`）；显示会话的视图以会话键为参数，不读全局的“当前会话”。
- **三处都要能编**：本机、`GOOS=windows`、`GOOS=js GOARCH=wasm`。桌面专有的能力（文件对话框、托盘、通知、嵌入 WebView、Ghostty 终端）放在 `!js` 文件里，浏览器侧给出对应实现或明确不提供。
- **嵌入网页的规矩**：虚拟列表的行里不放 WebView 或 HTML 元素（行滚出即卸载，会反复创建），它们只用在独立的面板或对话框里，随组件销毁。桌面上能原生画的不用 WebView：第一次用过之后进程会常驻多出一大块内存。浏览器里的 HTML 一律经一个共用件放在画布下面（绘制时挖洞），各包不自己往页面里加元素。嵌入的页面只用相对地址，票据留在 Go 里。
- 网页与安卓各有一份同步逻辑，原生是第三份；迁移期间三份要一起改（CLAUDE.md 已有此约定）。

## 4. 迁移清单

行数是 `web/src` 现有代码（不含测试），用来估工作量，不是目标。同一阶段内的包并行；“依赖”列出必须先合并的包。

### 阶段 0：基础

| 包 | 内容 | 对应网页 | 依赖 |
|---|---|---|---|
| F1 | 主题 token、图标、现有界面外观对齐 | `index.css`、`components/ui` | — |
| L1 | 模型与同步补全；`Scope`、`Watch`、认证 HTTP、`PutSession`、节点事件钩子、重置 | `state/store.ts`、`sync.ts`、`rpc/` | — |
| B1 | hub 在 `/native/` 提供 wasm（预压缩、缓存）；浏览器 cookie 与 passkey 登录 | `SignIn.tsx`（浏览器部分）、`lib/bootstrap.ts` | — |
| F2a | 本地存储（桌面文件 / 浏览器 `localStorage`、`sessionStorage`，键与网页一致）、设备设置（40 余项）、已读状态 | `lib/settings.ts`、`prefs.ts`、`seen.ts` | — |
| K1、K2 | 开工前的验证，不合并（见 §6） | — | — |
| F2b | 导航与全局交互：路由与深链、全局快捷键表、Esc 分层栈、确认框、带按钮的提示、中文语言包；现有视图改为以会话键为参数 | `main.tsx`、`lib/keybindings.ts`、`state/overlay.ts`、`Toaster.tsx` | F1、L1 |
| F3 | 配色引擎（8 套预设 + 自定义派生）与全局外观设置生效（界面字号缩放、聊天宽度、代码字体） | `hooks/useTheme.ts`、`lib/colorTheme.ts`、`useSettingsEffects.ts` | F1、F2a |
| P1 | 分栏树（最多 4 格、拖放落区）与面板框架（停靠、标签、保留/卸载、手机上的全屏面板与边缘滑出） | `state/split.ts`、`panes.ts`、`SplitStage.tsx`、`PaneArea.tsx`、`useSwipeDrawers.ts` | F2b |
| M1 | Markdown 全功能：文件/终端/子智能体跳转回调、代码块操作、数学、表格、图片与灯箱、mermaid（见 §6） | `Markdown.tsx`、`ImageLightbox.tsx`、`lib/highlight.ts` | F1、K2 |
| V1 | 对拍台：同一个带假智能体的临时 hub，脚本登录后分别打开 `/` 与 `/native/`，固定视口与深浅色截图并排 | — | B1 |

不含界面的逻辑先行（G，与基础阶段并行，只搬纯函数和状态机，网页的 `*.test.ts` 用例逐条对应）：

| 包 | 内容 | 对应网页 | 供谁用 |
|---|---|---|---|
| G1 | 时间线工作日志分组 | `lib/workLog.ts` | C2a |
| G2 | 会话列表的分组、排序、视图状态、归档撤销 | `sidebar/model.ts`、`view.ts`、`archiveUndo.ts` | C1 |
| G3 | 分栏树与面板状态 | `state/split.ts`、`panes.ts` | P1 |
| G4 | diff 解析、词级差异、提交图布局、共用的 Git 状态模块 | `lib/diff.ts`、`wordDiff.ts`、`commitGraph.ts`、`git.ts` | P2、C4、C3b |

### 阶段 1：核心

| 包 | 内容 | 对应网页 | 行数 |
|---|---|---|---|
| C1 | 会话列表全功能（置顶、运行中分组、子会话、归档撤销、终端行、分组栏、底栏；会话行可拖出） | `components/sidebar`、`AppSidebar.tsx` | 2687 |
| C2a | 时间线渲染：工作日志分组与折叠、轮次折叠、条目明细按需加载与缓存、各类 Dock 的位置 | `timeline/Timeline.tsx`、`TurnFold`、`lib/workLog.ts`、`state/itemDetails.ts` | ~3500 |
| C2b | 时间线交互：子智能体浮层与轨迹、搜索、消息编辑/撤回、划词批注 | `SubagentOverlay`、`TimelineSearchBar`、`SelectionMenu`、`AnnotationDock`、`state/annotations.ts` | ~3400 |
| C3a | 输入框内核：行内标签、`/` 与 `@` 菜单、附件上传/拖入/粘贴图片、草稿、排队、暂存 | `composer/Composer.tsx`、`ComposerEditor`、`CommandMenu`、`lib/composerDoc.ts`、`uploads.ts`、`state/drafts.ts` | ~2600 |
| C3b | 输入框周边：模型/模式/选项选择器（含乐观更新）、待答面板、待办坞、子智能体坞 | `ModelPicker`、`PendingPromptPanel`、`TodosDock`、`SubagentsDock` | ~2000 |
| C4 | 会话页外壳：头部、会话操作、交接、导入、脚本、上下文用量、在外部程序打开、手机上的会话标签 | `session/*.tsx`、`session/context`、`lib/openIn.tsx` | ~2800 |
| C5a | 新建会话 | `NewSession.tsx` | 657 |
| C5b | 工作区对话框、添加工作区、文件选择 | `WorkspaceDialog`、`AddWorkspaceDialog`、`FilePicker` | ~750 |
| C5c | 命令面板 | `CommandPalette.tsx`、`lib/commands.ts` | ~870 |
| C5d | 全局小件：配对请求、节点待更新、入口回退横幅 | `PairingRequests`、`NodeUpdate`、`EntryFallbackBanner` | ~260 |
| N1 | 通知：会话状态跳变的应用内提示、系统通知、提示音、标题未读数（浏览器用 Web Notification 与 AudioContext） | `NotificationCoordinator.tsx`、`lib/notifications.ts` | ~400 |

### 阶段 2：面板与独立页面

| 包 | 内容 | 对应网页 | 行数 |
|---|---|---|---|
| E1 | 编辑器封装：模型池、语言与高亮补齐、审阅逐块接受/拒绝、冲突处理 | `components/editor`、`state/review.ts` | 2780 |
| P2 | 改动与 Git：改动列表、对比、提交图、worktree、分支菜单、输入框上的改动坞；共用的 Git 状态模块 | `panes/diff`、`lib/git.ts`、`lib/diff.ts`、`ChangesDock` | ~4300 |
| P3 | 文件：树、预览（含图片、音视频）、大文件查看器、文件编辑、拖入上传 | `panes/files` | 2863（依赖 E1） |
| P4 | 终端：桌面用 Ghostty 插件接远程连接；浏览器方案见 §6；手机上的按键栏 | `panes/terminal`、`components/terminal` | 1637 |
| P5 | 知识：计划、待办、笔记、记忆；输入框上的置顶知识条 | `panes/knowledge`、`state/knowledge.ts`、`PinnedKnowledgeBar` | ~3200 |
| P6a | 侧边对话、任务、服务（端口监视流） | `panes/sidechat`、`tasks`、`services` | ~1000 |
| P6b | 浏览器预览：嵌入网页面板、端口转发、网页批注桥与批注坞 | `panes/browser`、`state/webAnnotations.ts`、`WebAnnotationDock` | ~1900 |
| U1 | 用量 | `components/usage`、`lib/rateLimits.ts` | ~1350 |
| U2 | 机器图（健康监视流） | `components/machines`、`lib/health.ts` | ~1700 |

### 阶段 3：设置与讨论室

| 包 | 内容 | 对应网页 |
|---|---|---|
| S1a | 设置：通用、外观、快捷键、聊天、编辑器、终端、IDE | `components/settings`（约一半） |
| S1b | 设置：节点与智能体、设备、通知、关于与更新 | `components/settings`（约一半） |
| S2 | 讨论室：设置、模式创建、流程图对话框 | `DiscussionSetup`、`DiscussionModeCreateDialog`、`timeline/DiscussionGraphDialog` |

### 阶段 4：IDE

| 包 | 内容 | 对应网页 |
|---|---|---|
| I1 | IDE 工作台：窗口壳与菜单栏、编辑器区、SCM、全局搜索、智能体面板、扩展视图、手机上的提示页 | `components/ide`（依赖 E1、P2、P3） |

### 阶段 5：桌面切换

| 包 | 内容 |
|---|---|
| D1 | `desktop-go` 升到 MyGo 1.0，改为承载原生界面。包括：启动页的两种模式（单机 / 远程多 hub 的列表、切换、钉住）、多入口故障切换（搬 `desktop-go/internal/proxy` 的逻辑到 `client`）、自绘标题栏、托盘、系统通知（macOS 的权限查询仍用现有的 purego 代码）、自更新界面、端口转发、用本机程序打开、未保存改动时不回收窗口。现在是**一个窗口内切换页面**（Agents / IDE），不是多个系统窗口，保持如此。删除本地代理里只为 WebView 服务的部分。 |

### 阶段 6：浏览器切换

| 包 | 内容 |
|---|---|
| W1 | hub 的 `/` 换成 wasm 版；旧地址（`/s/<节点>/<会话>` 等）转到新的 `#/…` 路由；删除 `web/`、`packages/proto-ts`、相关构建与 CI。 |

每个阶段结束出一版给使用者试（桌面程序 + `/native/`），不等到最后。

### Excel 原生预览（XLSX1）

`native/app/xlsx` 为桌面文件面板提供 `.xlsx`、`.xlsm` 只读预览。后台下载一次，切换工作表复用文件字节，以 excelize `Rows()` 读取当前表的格式化缓存值后关闭文件对象。`ui.List` 虚拟化行，横向按可见列范围构建单元格，固定行号列标并支持横向合并、区域选择和制表符复制。隐藏表省略，每表显示上限为 100,000 行、256 列，文件上限为 32 MiB。浏览器构建继续使用无法预览提示和下载按钮，详见差异表。

## 5. 怎么做

1. **规格先行**：每个包一份规格（放在仓库外的工作目录），写明拥有的文件、对应的网页文件、要做的、**一份 10 到 20 条的行为清单**（黑盒：按什么、看到什么，尤其是键盘、焦点、滚动位置、状态迁移）、不做什么。行为清单就是这个包要写的测试，不多写。共用规矩一份，含已踩过的 MyGo 坑。
2. **子代理并行实现**：每包一个独立 worktree 分支，基于 `feat/native-ui`。难的用 Opus，简单的用 Sonnet。同一阶段内的包文件互不重叠；需要共用的东西（主题 token、图标、模型字段）只往 `theme`、`icon`、`state` 里**加**。
3. **逐块审查后合并**：删防御性代码和规格之外的测试；合进 `feat/native-ui` 后跑全部检查（gofmt、三目标 vet、测试、wasm 构建与体积预算）。
4. **1:1 验收**：
   - 用对拍台（V1）对同一个临时 hub 截网页与原生的并排图（宽/窄、浅/深），参照物是**真实网页**，不接受“按代码推算”。
   - 行为清单的测试合并后一直跑，防后面的包改坏前面的。
   - 所有与网页不一致之处登记在 `docs/plans/native-ui-deviations.md`，写明归属的包或“有意不同”；归属包合并时核销。
   - 合并后在容器里的真窗口和无头浏览器里，对着临时 hub 走一遍该包的主要流程。
5. **真机**：每阶段结束交叉编译 Windows、macOS 程序交付试用；高风险控件在对应包开工前先出小样在真机上试（§6）。

## 6. 风险与未决问题

开工前的验证（K1、K2，结果写回本节，代码不合并）：

| 验证 | 要回答的问题 | 影响的包 |
|---|---|---|
| K1 行内标签（已完成，可行） | 用 `ui/richtext` 的 `Attachment` 自绘标签可行：光标一步跨过、退格整体删除、选区跨标签、撤销、序列化往返都正常，Tester、无头 Chromium、GTK 真窗口三处验证过。条件：按键、命令、右键菜单三条通路都要自己拦（复制/剪切/粘贴保住标签；格式快捷键转交全局快捷键）；浏览器粘贴图片自己监听页面的 paste 事件；高度自适应不能用 `ContentHeight`（滞后一帧）。网页实际只有两种行内标签（委派智能体、引用会话），由 `#` 触发；`/` 只在消息开头生效；菜单贴在输入框上方。待真机确认：Windows/macOS 的输入法候选框位置、系统剪贴板往返、粘贴截图与文件 | C3a |
| K2 嵌入与 mermaid（已完成） | **mermaid**：关掉 `htmlLabels` 后，mermaid 输出的 SVG 可以直接用 `ui.Image` 矢量显示，与浏览器里的几乎一样；浏览器里用页面自己的 mermaid，桌面由 limu 直接绘制。**面板里的 WebView**：PDF 与 Word 文档预览早期使用 WebView（桌面端现已改为原生渲染），Linux 上进程常驻多出约 130 MB 直到退出（Windows、macOS 待真机）。**浏览器里的 HTML**：画布是透明的，元素绘制时挖个洞、把 HTML 放在画布**下面**，MyGo 的浮层就自然盖在上面，不需要“模态层打开时隐藏”；被裁剪的可见区也拿得到。PDF 用 WebView 自带的查看器，docx 的预览页约 175 KB。浏览器版的网页预览不需要 HTML（网页版在非桌面端本来就只画节点推来的截屏帧） | M1、P3、P6b |
| K3 终端与体积（已完成） | **桌面**：Ghostty 插件能接我们的终端（连接层自己写，约 430 行）：输入、resize、滚回、选择复制、括号粘贴、中文、输入法、鼠标、全屏程序、流控、断线重连恢复画面都实测通过；一个终端约 +8 到 15 MB（网页版约 +50 MB）。要自己处理：快照里夹带的终端查询必须过滤，否则应答会被打进 shell；断线重连必须藏在连接内部（插件一见读写错误就认为终端结束）。**浏览器**：页面里的 xterm.js 嵌在面板里，连接仍由 Go 持有、与桌面共用；不先做“节点做终端模拟、客户端自绘字符格”（估 3 到 5 千行并要改 proto）。**体积**：编辑器（全部语言）、富文本、Markdown、图表、终端连接都编进去是 37.7 MB（gzip 8.4，brotli 6.0）；最重的是 `net/http` 与 proto（合计约 15 MB），不是界面控件。预算 52 MiB，写进构建脚本 | P4、W1 |

其余：

| 问题 | 现状与打算 |
|---|---|
| MyGo 还在测试版，接口会变 | 钉版本；升级单独做一个包，跑全部测试和对拍 |
| 主题 token 多于 MyGo 的 20 个可换色槽 | 其余约 25 个 token 是 `s.LightDark` 的静态配对，没有公开接口能在运行时改。`theme/pairs.go` 用 `go:linkname` 改写 MyGo 内部的配对表来换配色，依赖 v1.0.0-beta.6 的内部布局，有测试守着。升级 MyGo 时先看这个测试；长期应向上游要一个公开接口 |
| MyGo 基本是一人维护 | 我们只依赖公开接口；遇到框架缺陷先在自己这边绕开并记录（共用规矩里有清单），必要时向上游提交 |
| Linux 需要 GTK 4.14+ | Debian 13 / Ubuntu 24.04 起可用；更老的系统靠 Flatpak 带上，D1 阶段决定是否做。Ghostty 终端另要求 glibc 2.28+、macOS 13+、Windows 10 1809+ |
| wasm 体积 | 现 34 MB（gzip 7.6 MB）；B1 做预压缩与缓存；K2 量出加全控件后的体积，据此在构建脚本里设预算 |
| 浏览器里失去的东西 | 页面查找、翻译、扩展、读屏（MyGo 浏览器目标暂不支持无障碍）。时间线搜索有自己的实现；其余接受 |
| 终端在浏览器里 | 已定：面板里嵌页面的 xterm.js（按 K2 的做法放在画布下面）。K3 的实验是叠在画布上面做的，在无头浏览器里出现过整块画布空白，真浏览器里是否如此未验证——P4 用“放在下面”的做法并在真浏览器里确认 |
| 节点上 tmux 终端刚创建就接上时窗口尺寸丢失 | K3 发现：创建后立即连接，`stty size` 是 24×80，等 1.5 秒再连就对。网页也是创建后立刻连，可能同样受影响（未在网页上验证）。属于节点的缺陷，与迁移无关，单独处理 |
| Markdown 数学公式 | 桌面端用 gomathgo 和 STIX Two Math 在进程内同步排成 SVG，行内公式按基线对齐，独行公式居中。浏览器版继续异步调用页面里的 MathJax |
| 桌面上 mermaid 的出图 | 行内显示 SVG。浏览器用页面自己的 mermaid，桌面由 limu 直接绘制。文字宽度按 MyGo 字体量取值，需在真机确认观感 |
| 面板里的 WebView 关掉后内存不回落 | Linux 实测常驻约 +130 MB。Windows、macOS 等真机数字；桌面端 PDF 与 docx 已改为原生渲染，现仅剩网页预览使用 WebView |
| IDE 与 Monaco 的差距 | 已核实缺：小地图、粘性滚动、JSON Schema 校验与补全、彩虹括号、约 65 种语言的高亮（MyGo 内置约 35 种）。E1 补语言；其余登记为差异，逐项决定补做或接受。大文件与超长行的性能 E1 实测 |
| 浏览器路由 | MyGo 的路由在浏览器里用 `#/…`，与现有 `/s/…` 路径不同；过渡期在 `/native/` 下无冲突，W1 时旧地址转新地址 |
| 多入口与故障切换、单机模式 | 原型只支持一个远程入口；D1 补上 |
| 迁移期间网页继续加功能 | 新功能要在原生这边再做一遍；迁移期间尽量少动网页 |
| 开发机看不到真机问题 | 开发机的原生窗口跑在容器里、CPU 绘制；Windows、macOS、真显卡、真输入法的问题靠每阶段的试用版和开工前的小样发现 |

## 7. 不做

安卓端；IDE 插件机制；把 hub 或节点的任何逻辑搬进客户端；为迁移改 proto（缺接口另议）；把现在的单窗口改成多个系统窗口。
