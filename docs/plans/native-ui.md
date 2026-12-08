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
- **没有原生对应的内容**（mermaid、PDF、docx、网页预览）：桌面上按需嵌一块 WebView，关掉即销毁；浏览器里用页面自己的 HTML 元素叠在画布上。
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

- **状态只有一个 owner**：模型在主线程；网络 goroutine 只收发，结果经 `Post` 落到信号。纯界面状态（面板布局、草稿、折叠）留在各自的界面包。
- **视图直接调 connect 客户端**（与网页组件一致），经 `Actions.Do(fn, done)` 在主线程外执行并统一报错；不为每个 RPC 包一层方法。
- **三处都要能编**：本机、`GOOS=windows`、`GOOS=js GOARCH=wasm`。桌面专有的能力（文件对话框、托盘、通知、嵌入 WebView）放在 `!js` 文件里，浏览器侧给出对应实现或明确不提供。
- 网页与安卓各有一份同步逻辑，原生是第三份；迁移期间三份要一起改（CLAUDE.md 已有此约定）。

## 4. 迁移清单

行数是 `web/src` 现有代码（不含测试），用来估工作量，不是目标。

| 阶段 | 包 | 对应网页 | 行数 |
|---|---|---|---|
| 0 基础 | F1 主题、图标、现有界面外观对齐 | `index.css`、`components/ui`（按用到的原语） | 1360 + 4168 |
| | L1 模型与同步补全、RPC 调用方式 | `state/store.ts`、`sync.ts`、`rpc/` | ~1100 |
| | B1 hub 同源提供 wasm、浏览器登录 | `components/SignIn.tsx` | 725 |
| 1 核心 | C1 会话列表全功能（置顶、运行中分组、子会话、归档撤销、终端行、底栏） | `components/sidebar`、`AppSidebar.tsx` | 2687 |
| | C2 时间线全功能（工作日志折叠、轮次折叠、子智能体、搜索、消息编辑/撤回、明细按需加载） | `session/timeline`、`lib/workLog.ts`、`state/itemDetails.ts` | ~6900 |
| | C3 输入框全功能（行内标签、命令菜单、模型/模式/选项、附件、待答面板、改动坞） | `session/composer` | 4602 |
| | C4 会话页外壳（头部、会话操作、分栏、交接、导入、上下文用量） | `session/*.tsx`、`session/context` | ~2800 |
| | C5 新建会话、工作区对话框、文件选择、命令面板、配对请求、Markdown 全功能 | `NewSession`、`WorkspaceDialog`、`FilePicker`、`CommandPalette`、`PairingRequests`、`Markdown` | ~3200 |
| 2 面板 | P1 面板框架（停靠、标签、保留/卸载） | `state/panes.ts`、`split.ts` | ~1100 |
| | P2 改动与 Git（改动列表、对比、提交图、worktree） | `panes/diff`、`lib/git.ts`、`lib/diff.ts` | ~4000 |
| | P3 文件（树、预览、大文件查看器） | `panes/files` | 2863 |
| | P4 终端（Ghostty 插件；浏览器里的做法见 §6） | `panes/terminal`、`components/terminal` | 1637 |
| | P5 知识（计划、待办、笔记、记忆） | `panes/knowledge` | 3056 |
| | P6 侧边对话、任务、服务、浏览器预览 | `panes/sidechat`、`tasks`、`services`、`browser` | ~2700 |
| 3 其余页面 | S1 设置（各页）、外观与配色 | `components/settings`、`lib/colorTheme.ts` | ~6300 |
| | S2 机器图、用量、讨论室（设置、流程图） | `machines`、`usage`、`DiscussionSetup`、`timeline/DiscussionGraphDialog` | ~4300 |
| 4 IDE | I1 IDE 窗口与工作台、编辑器区、SCM、搜索 | `components/ide`、`components/editor` | 6601 |
| 5 桌面切换 | D1 `desktop-go` 升到 MyGo 1.0，承载原生界面；单机 hub、托盘、通知、更新、多窗口照旧；删除本地代理里只为 WebView 服务的部分 | `desktop-go/` | 5426（Go） |
| 6 浏览器切换 | W1 hub 的 `/` 换成 wasm 版；删除 `web/`、`packages/proto-ts`、相关构建与 CI | — | — |

每个阶段结束出一版给使用者试（桌面程序 + `/native/`），不等到最后。

## 5. 怎么做

1. **规格先行**：每个包一份规格（放在仓库外的工作目录），写明拥有的文件、对应的网页文件、要做的、只写哪些测试、不做什么。共用规矩一份，含已踩过的 MyGo 坑。
2. **子代理并行实现**：每包一个独立 worktree 分支，基于 `feat/native-ui`。难的用 Opus，简单的用 Sonnet。同一阶段内的包文件互不重叠；需要共用的东西（主题 token、图标、模型字段）只往 `theme`、`icon`、`state` 里**加**。
3. **逐块审查后合并**：删防御性代码和规格之外的测试；合进 `feat/native-ui` 后跑全部检查（gofmt、三目标 vet、测试、wasm 构建）。
4. **1:1 验收**：每个包交付“网页截图与原生截图并排”的对照（浅色/深色、宽/窄），并列出仍不一致之处及原因。合并后在容器里的真窗口和无头浏览器里，对着带假智能体的临时 hub 走一遍该包的主要流程。
5. **真机**：每阶段结束交叉编译 Windows、macOS 程序交付试用。

## 6. 风险与未决问题

| 问题 | 现状与打算 |
|---|---|
| MyGo 还在测试版，接口会变 | 钉版本；升级单独做一个包，跑全部测试和截图对照 |
| MyGo 基本是一人维护 | 我们只依赖公开接口；遇到框架缺陷先在自己这边绕开并记录（已有清单），必要时向上游提交 |
| Linux 需要 GTK 4.14+ | Debian 13 / Ubuntu 24.04 起可用；更老的系统靠 Flatpak 带上，D1 阶段决定是否做 |
| wasm 体积 | 现 34 MB（gzip 7.6 MB）；B1 做预压缩与缓存；功能加全后会更大，设一个预算并在构建时检查 |
| 浏览器里失去的东西 | 页面查找、翻译、扩展、读屏（MyGo 浏览器目标暂不支持无障碍）。时间线搜索已有自己的实现；其余接受 |
| 行内标签输入框 | 网页用 Tiptap。MyGo 有 `rich-text-editor`、`token-field`，C3 开工前先做小验证 |
| 终端在浏览器里 | Ghostty 插件靠运行时加载的本地库，wasm 里不可用。候选：浏览器里用页面的 xterm.js 叠在画布上；或终端模拟搬到节点（已有 `perf/node-vt-proto` 原型）。P4 开工前定 |
| 嵌入网页类内容在浏览器里 | 画布上叠 HTML 元素，需要跟随滚动与裁剪；第一个用到它的包（C5 的 mermaid）负责做成通用件 |
| IDE 与 Monaco 的差距 | I1 开工前列出 Monaco 现用功能清单，逐项标注 MyGo 编辑器的对应情况，缺的先报再定 |
| 多入口与故障切换 | 原型只支持一个入口；D1 之前在 `client` 里补上（桌面现有实现在 `desktop-go/internal/proxy`） |
| 迁移期间网页继续加功能 | 新功能要在原生这边再做一遍；迁移期间尽量少动网页 |
| 测试体系 | 网页有约 1.2 万行 vitest；原生用 `ui.NewTester`，只测行为，不逐条搬 |

## 7. 不做

安卓端；IDE 插件机制；把 hub 或节点的任何逻辑搬进客户端；为迁移改 proto（缺接口另议）。
