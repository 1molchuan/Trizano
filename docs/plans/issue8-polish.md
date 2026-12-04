# Issue #8「打磨」实现计划

Issue：https://github.com/1molchuan/1molchuan-code/issues/8 （正文 8 条，评论补第 9、10 条）。截图在 `/root/1molchuan-work/issue8/shots/NN.png`，各条编号见下文。可行性由 6 个 Antigravity 只读会话核实，原始报告在 `/root/1molchuan-work/issue8/reports/`（A：1/2/9，B：3/5，C：4，D1/D2：6，E：7，F：8），报告里有精确到行的代码位置。**本文第 0 节优先于报告**，报告和本文冲突时以本文为准。

## 0. 定稿决定、基础提交与分包

### 0.1 仓主拍板（2026-12-04）
- 先把 Issue #6（`feat/git-worktree-view`）合进 main（`720e763`），本 Issue 基于它开 `feat/issue8-polish`。
- 第 7 条：Agents 窗口的普通终端用"独立页 + 侧栏列表"，不做常驻底部面板。
- 第 10 条：命令组展开后只放命令，夹在中间的思考移到组外。
- 第 6 条：侧栏额度条用 moshi-go 式极简条 + 浮层。

### 0.2 默认做法（仓主可推翻，实现按这些来）
- 第 1 条：Windows/Linux 窗口按钮区高 36px（对齐 IDE 顶栏）；窗格头空白处双击归窗口最大化；Tauri 备用端不改。
- 第 2 条：设置存本机 localStorage，偏好项只有 `DeviceSettings` 一个 owner；settings.json 里不认识的键原样保留；原"编辑器"页的内置编辑器项迁入新"IDE"节；工作区 `.vscode/settings.json` 本轮不做；活动栏默认保持现在的顶部横排，可选左侧竖栏、隐藏。
- 第 3 条：IDE 里点子代理，浮层开在对话栏内部。
- 第 4 条：状态环（`ChildRingIcon`、`treeStyle`）整个删掉；Activity 收进"视图"下拉，有活跃筛选或待处理时视图图标带角标；主代理归档讨论室时连带归档参与者；不做"完成后自动归档"；归档且不在运行时关掉智能体进程并休眠（界面上归档同样生效）。
- 第 5 条：长用户消息在所有会话里都折叠成 4 行；子代理视图（`session.parent` 或子代理浮层）不吸顶，主会话只在折叠态吸顶；安卓同步。
- 第 6 条：只走 CLI 协议（Claude stream-json `get_usage` / `rate_limit_event`，Codex app-server `account/rateLimits/read` / `account/rateLimits/updated`），不读钥匙串、不调未公开 HTTP；ACP 智能体不显示；不做定时轮询——节点启动时、每轮结束后、收到被动事件时、客户端手动刷新时更新。
- 第 7 条：终端必须选工作区（不放宽节点校验）；侧栏列出所有存活终端（普通 shell 和智能体终端用图标区分）。
- 第 8 条（第二批）：最多 4 块；同一会话不重复开，点侧栏已开的会话就聚焦它，否则替换当前面板；快捷键 `mod+alt+d` / `mod+alt+shift+d` / `mod+alt+x`（见第 8 节）。
- 第 9 条：菜单文案"打开文件夹…"；建好后直接切过去。

### 0.3 基础提交（`feat/issue8-polish`）
- `web/package.json` + `pnpm-lock.yaml`：加 `@xterm/addon-webgl ^0.19.0`（与 xterm 6.0.0 同批发布）。worktree 的 node_modules 用 `/root/molchuan-tools/link-node-modules-i8.sh <worktree>` 链接 `/root/1molchuan-work/i8-deps`（那里装好了这个包）。合并回 main 后主工作区要 `pnpm install`。
- 额度契约：`proto/molchuan/node/v1/usage.proto` 加 `UsageService.GetRateLimits`、`AgentRateLimits`、`RateLimitStatus`、`RateLimitWindow`、`RateLimitCredits`；`event.proto` 加 `RateLimitsChanged rate_limits = 27`；生成代码已提交；节点 `svc_usage.go` 的 `GetRateLimits` 先返回 Unimplemented。hub 原样转发节点事件，安卓 `applyNodeEvent` 有 `else -> {}`，都不用改就能编译。
- 本计划书。

### 0.4 分包（第一批并行，各自 worktree，基于 `feat/issue8-polish`）

| 包 | 分支 | 条目 | 范围 |
|---|---|---|---|
| S 外壳与终端 | `feat/i8-shell` | 1、7 | `desktop-go/cmd/trizano`、`desktop-go/internal/proxy`、`web/src/lib/desktop.ts`、`index.css`、各路由顶栏、`panes/terminal/XtermView.tsx`、`NewSession.tsx` 顶栏按钮、`terminal/TerminalPage.tsx`、侧栏终端行（新文件）和 `sidebar/model.ts` 终端过滤、`SessionActions.tsx` 文案 |
| I IDE | `feat/i8-ide` | 2、3、9 | `components/ide/*`、`components/editor/*`、`lib/settings.ts`（IDE 偏好）、新 `lib/ideSettings.ts`、`components/settings/*`、`IdeAgentPanel` 接子代理浮层；`Timeline.tsx`、`ChangesDock.tsx`、`SubagentOverlay.tsx` 只做最小的宽度修正 |
| A 侧栏与归档 | `feat/i8-archive` | 4 | `sidebar/SidebarSearch.tsx`、`SessionRow.tsx`（删环）、`view.ts`、`model.ts`（treeStyle、子会话隐藏）、`lib/settings.ts`（`hideChildSessions`）、`server/node/session`（归档关进程）、`server/internal/orch`、`server/node/orch_http.go`、`server/hub/orch.go`、`server/cmd/molchuan-node`（CLI、MCP）、`server/node/skills.go` |
| T 时间线 | `feat/i8-timeline` | 5、10 | `session/timeline/UserRow.tsx`、`Timeline.tsx`（吸顶、贴底）、`lib/workLog.ts`（思考分组）、安卓 `ui/Timeline.kt`（`UserBubble`）、`ui/SessionSidePanel.kt` |
| QN 额度·节点 | `feat/i8-quota-node` | 6 | `server/node/driver/{driver.go,claude,codex}`、新 `server/node/rate_limits.go`、`svc_usage.go`、`session` 里喂被动事件、`server/hub/testdata/{fakeclaude,fakecodex}` |
| QU 额度·客户端 | `feat/i8-quota-ui` | 6 | `web/src/rpc/client.ts`、`state/{store,sync}.ts`、新的额度组件、`sidebar/SidebarFooter.tsx`、IDE 状态栏一段、`usage/UsageView.tsx`、安卓 `state/Store.kt` 与 `UsageScreen.kt` |

第二批：M 多屏（第 8 条，`feat/i8-split`），等第一批合流后基于合流结果做，规格届时补进第 9 节。

重叠处（只做最小改动，报告里写明）：S 与 A 都碰 `sidebar/model.ts`、`SessionRow.tsx`（S 改终端过滤和终端行，A 删环）；I 与 A 都碰 `lib/settings.ts`；I 与 T 都碰 `Timeline.tsx`（I 只加 `overflow-x-hidden`/`min-w-0`，T 改吸顶和贴底）；I 与 QU 都碰 IDE 状态栏（`Workbench.tsx`，QU 只插一个组件）。

## 1. 去掉系统标题栏（S 包，shots 01–03）
详见报告 A §1。要点：
- `desktop-go/cmd/trizano/main.go:183` 一带：非 darwin 设 `TitleBarStyle: mygo.TitleBarHidden`、`TitleBarHeight: 36`。
- MyGo 在 `:root` 上给 `--mygo-titlebar-inset-left/right/height`（全屏归零，`references/mygo/docs/frontend.md:397`）；拖动用 `--app-region: drag`，可点元素 `no-drag`。Web 用一个 `hasCustomTitleBar()` 取代各处只为标题栏服务的 `isMacDesktop()`，加 `.titlebar-inset-start/end` 两个工具类（Tauri macOS 没有这些变量时左侧回退 78px）。按报告 A §1 的顶栏清单统一挂拖动和留白：只给贴窗口右缘的那一个顶栏加右留白，贴左缘的加左留白。
- 窗口按钮配色跟随应用深浅色：proxy 加 `/_desktop/window-theme`，调 MyGo 的 `SetWindowButtonsTheme`；Web 在主题变化时调用（`web/src/lib/desktop.ts` 里加调用）。
- 验证：`cd desktop-go && CGO_ENABLED=0 GOOS=windows go build ./... && GOOS=linux go build ./... && GOOS=darwin go build ./...`；Web tsc。真机效果由我在 Windows 上看。

## 2. IDE 布局设置 + settings.json（I 包，shots 04–05）
详见报告 A §2。要点：
- 偏好项统一进 `DeviceSettings`（`lib/settings.ts`）；`components/ide/layout.ts` 只留当前视图、实时宽高这类瞬态；`swapped` 改由 `workbench.sideBar.location` 表达。
- 新 `lib/ideSettings.ts`：VS Code 键名与 `DeviceSettings` 互转、生成 JSON Schema。键：`workbench.activityBar.location`（`"top"` 默认 / `"default"` 左侧竖栏 / `"hidden"`）、`workbench.sideBar.location`、`workbench.statusBar.visible`、`window.menuBarVisibility`、对话栏与底部面板默认显隐、现有 `editor.*` 项。不认识的键原样存下、原样写回。
- 总设置加"IDE"一节（内置编辑器项从"编辑器"页迁入），带"打开 settings.json ↗"：在 IDE 里打开虚拟文件 `molchuan-settings://settings.json`，懒加载 Monaco json.worker 做 Schema 校验（不进首屏包），JSON 非法时拒绝保存并标红。
- `Workbench.tsx` 支持左侧竖排活动栏、状态栏和菜单栏显隐。
- 测试：只加 `lib/ideSettings.test.ts`（键名互转往返、未知键保留）。

## 3. IDE 对话栏太挤（I 包，shots 06–08）
详见报告 B §3。要点：对话栏最小 340、按容器宽动态约束两侧栏（编辑区至少 280）、分隔线加深、`[&_.chat-lane]:px-4`、外层 `min-w-0`；`Timeline.tsx` 滚动容器加 `overflow-x-hidden`、行加 `min-w-0`；`ChangesDock` 胶囊 `max-w-full min-w-0`、窄栏用容器查询藏文件名；`IdeAgentPanel` 接上 `activeSubagent` / `SubagentOverlay` / `onBackToBottom`，浮层在对话栏内部，窄容器去掉重复内边距。不加测试。

## 4. 侧栏按钮 + 主代理归档子代理（A 包，shot 09）
详见报告 C。要点：
- 侧栏：标题右侧只留"搜索"和"视图"下拉（筛选：全部 / 活跃与待处理 + 计数；排序：复用 `sessionSort`；子会话：显示 / 隐藏）；删 `ChildRingIcon`、悬停"环状"按钮、`treeStyle` 与 `TREE_STYLE_KEY`；`hideChildSessions` 进 `DeviceSettings`。安卓不改。
- 节点：`session.go` 的 `Update` 置为归档且不在运行时，有连接就 `closeConn()` 并休眠；不删 worktree；发消息仍自动取回（已有）。
- 编排：`MethodThreadArchive = "thread.archive"`，进 `isOrchMutationMethod`；只能归档自己派生的：本机用已验签 token 的 `claims.Session` 对比目标的 `Parent`，跨节点由 hub 凭桥接流的来源节点读目标 `ReadSessionSummary` 校验，不符 `PermissionDenied`；运行中 `FailedPrecondition`；已归档幂等；归档讨论室连带参与者（复用 `archiveDiscussionParticipants`）；归档前清掉调用方对它的 watch。`thread list` 默认不列已归档。CLI `thread archive <ref>`、MCP `molchuan_thread_archive`；托管技能加一句：读完结果、确认不再追问、不是待排查的失败再归档，归档后仍能用 `molchuan-session://` 链接查看。
- 测试：编排归档的表驱动用例（自己的子会话成功、非子会话拒绝、运行中拒绝），加一条"归档后空闲智能体进程被关掉"；跨节点校验在已有 hub 编排测试里加一个用例（如有现成辅助函数）。

## 5. 点开子代理看不清活动（T 包，shots 10、06）
详见报告 B §5。要点：
- `UserRow.tsx`：长消息（超过 4 行或约 240 字）默认折叠成 4 行，带展开/收起；所有会话一致。
- `Timeline.tsx`：子代理视图不吸顶；主会话只吸顶折叠态，展开后不吸顶；`ResizeObserver` 在贴底时内容异步撑高后继续滚到底。
- 安卓：`ui/Timeline.kt` 的长 `UserBubble` 4 行折叠 + 展开；`ui/SessionSidePanel.kt` 原生子代理详情初次加载就滚到底。
- 测试：只改因行为变化必须改的现有测试。

## 6. 额度显示（QN + QU 包，shot 11）
详见报告 D1、D2（D2 优先）。我已真机核实：Claude Code 2.1.321 对 `control_request {subtype:"get_usage"}` 返回 `{subscription_type, rate_limits_available, rate_limits, ...}`（token 登录时 `rate_limits_available:false`），initialize 的 `account` 只有 `tokenSource/apiProvider`（订阅登录时才有邮箱）；codex 0.172.0 `account/rateLimits/read` 返回 `rateLimits.primary {usedPercent, windowDurationMins, resetsAt}`、`secondary`、`credits`、`rateLimitsByLimitId`，`account/read` 有 `email`、`planType`。`references/t3code/apps/server/src/provider/claudeUsageLimits.ts` 有 Claude 两种来源的字段映射可参考。

### 6.1 QN 节点
- `driver.go` 加可选接口（与 `Interactive()` 同类的扩展点）：驱动能主动读额度、并能把运行中会话的被动额度事件交给节点。claude：`get_usage`（复用 probe 起进程的方式）+ 会话里的 `rate_limit_event`；codex：`account/rateLimits/read` + `account/read` + 会话里的 `account/rateLimits/updated`。
- 新 `server/node/rate_limits.go`：一个 owner（actor）存每个智能体最近一次结果，变化时 `publish` `RateLimitsChanged`。更新时机：节点启动（随 probe）、每轮结束后、收到被动事件时、`GetRateLimits{refresh:true}`。失败时保留上次的窗口、`status = ERROR` 带 `error`。不定时轮询。
- 映射：窗口 `id` 稳定（Claude 用它自己的窗口键，Codex 用 `codex/primary`、`codex/secondary`，`rateLimitsByLimitId` 里非主限额用 `<limitId>/primary` 并填 `name`）；`used_percent` 统一 0–100；`account_key` 有邮箱填邮箱；API 计费（Claude `rate_limits_available:false`、Codex `account.type == "apiKey"`）给 `USAGE_BILLED`、窗口为空。
- 假 CLI：`fakeclaude` 支持 `get_usage`、`fakecodex` 支持 `account/rateLimits/read`，各自能在一轮里发一次被动事件。
- 测试：经 hub 或节点的一条端到端用例：`GetRateLimits{refresh:true}` 拿到两家结果；一轮跑完后收到 `RateLimitsChanged`。

### 6.2 QU 客户端
- Web：`nodeApi(node).usage` 用节点的 `UsageService`；`NodeData` 存 `rateLimits`（按智能体），节点 hello 续不上时随节点状态一起重拉，`rateLimits` 事件更新。展示前按（智能体, `account_key`）跨节点合并取最新 `update_time`，`account_key` 为空按节点分开；丢掉超过 72 小时的。
- 组件（参照 D2 的 moshi-go 分析）：
  - 配速条：按窗口已过去的时间比例在轨道上留 2px 缝，左右两段底色不同，用量连续填充，越过缝即用快了；≥80% 告警色；窗口前 5% 不判超速。
  - 侧栏底部（`SidebarFooter` 设置行上方）：最多 2 个账号，先按各账号最紧窗口挑出前两名，再按固定顺序（Claude、Codex）排；每个只有智能体图标 + 4px 配速条，悬停显示"Claude 42%"；`USAGE_BILLED` 不占名额；全部没有数据时整行不显示。
  - 浮层（点底栏或 IDE 状态栏打开）：每个账号一张卡（图标、`account_label`、智能体 · 来源机器、相对抓取时间），列全部窗口（"5 小时"/"每周"由 `window_minutes` 得出，有 `name` 时显示 name；百分比；倒计时 `3d 4h` / `2h 48m` / `35m`，已过重置时间显示本地时刻；5px 配速条），credits 有就显示，`USAGE_BILLED` 标"按量计费"，`ERROR` 标告警并显示 `error`；右上角刷新（对所有在线节点发 `refresh:true`）。
  - IDE 状态栏右侧一段：带百分比，点开同一浮层。用量统计页顶部放同样的账号卡。
- 安卓：`Store.kt` 处理 `RATE_LIMITS` 事件、节点重拉时一起取 `GetRateLimits`；`UsageScreen.kt` 顶部加账号卡（无常驻条）。
- 测试：只加一个 Web 纯函数测试文件（合并去重、挑前两名、配速、倒计时格式）。

## 7. 原生终端（S 包，shots 12–13）
详见报告 E。要点：
- 渲染：`XtermView.tsx` 加载 `WebglAddon`（`onContextLoss` 时 dispose，回到 DOM 渲染）；`lineHeight` 改 1.0；确保用网页字体量字宽：`t.open()` 前等终端字体真正加载（`document.fonts.load` 指定字号和字体族），字体晚到时重新量并 `fit`；外层容器 `overflow-hidden`。
- 入口：新建会话页顶栏按钮改为"终端"（只要求选了机器和工作区，`createTerminal({ workspace })` 后跳 `/t/$node/$terminal`）；原"原生终端"改名"原版 CLI"，收进智能体菜单，`SessionActions.tsx` 同步改名。侧栏工作区菜单加"打开终端"。侧栏 `model.ts` 不再滤掉普通 shell，工作区下列出所有存活终端（普通 shell 用终端图标、智能体终端用智能体图标），关页后能点回、能关闭；终端行放新文件，`SessionRow.tsx` 只做最小改动。
- 节点：`terminal.go` 初始化 `lastCols/lastRows`，避免尺寸没变时多余的 tmux resize（报告 E §3）。
- 测试：只改因过滤变化必须改的现有测试。

## 8. Cursor 式多屏（第二批 M 包，shots 14–16）
详见报告 F（F 的结论在第一批合流后依然成立；行号以合流后的代码为准）。基于第一批合流结果（`feat/issue8-polish`），分支 `feat/i8-split`。

- 数据模型：`web/src/state/split.ts` 重写为分屏树，唯一 owner。`Branch { dir: "row" | "col", ratio, a, b } | Leaf { id, content: { kind: "session", nodeId, sessionName } | { kind: "new" } }` + `focusedId`；存 localStorage（参照 `state/panes.ts` 的防抖写法）。最多 4 块，单块不小于 320×260，放不下时分屏入口置灰。同一会话不重复开：打开或拖入已在某块里的会话，就聚焦那块。会话或节点被删时折叠掉那块（沿用现在的 `forget`），最后一块被删就退回一块"新建会话"。
- 渲染与路由：新 `components/session/SplitStage.tsx` 递归画树，分隔条复用 `panes/ResizeHandle.tsx`；把分屏容器从 `SessionView.tsx` 内部上提到路由层，`/` 和 `/s/$node/$session` 都由它渲染。路由只镜像聚焦的那块：点击或聚焦某块就 `navigate(..., { replace: true })`；只有一块时外观和现在完全一样。侧栏点会话：已开就聚焦，否则替换当前聚焦块。
- 叶子是"新建会话"：`NewSession` 加内嵌模式（精简顶栏、不显示"最近会话"），创建成功后原地把这块换成新会话。
- 面板菜单：每块顶栏右上角加"…"（会话块在 `ChatHeader`，新建块在内嵌 `NewSession` 顶栏）：向右分屏 / 向下分屏 / 关闭面板，新开的一块是"新建会话"。
- 快捷键（`lib/keybindings.ts`，全平台同一套，避开浏览器占用的 Ctrl+D/Ctrl+W 和已用的 `mod+alt+w`）：`split.right` = `mod+alt+d`，`split.down` = `mod+alt+shift+d`，`split.close` = `mod+alt+x`，`when: "notTerminal"`，作用于聚焦块。
- 拖拽：叶子容器接收侧栏已有的 `application/x-molchuan-session` 拖拽，四边 25% 区域高亮表示在该方向分屏、中间表示替换；拖到输入框里仍是插入会话引用（`Composer` 那边阻止冒泡）。
- 焦点：把 `SplitSide` 换成叶子 id，现有用 `useSideFocused` / `sideFocused` 的地方（`SessionView`、`Composer`、`ContextRing`、`ModeMenu`、`ModelPicker`、`PendingPromptPanel`、`SubagentOverlay`、`ChatHeader`、`SessionActions`）跟着改；报告 F 指出 `PaneArea.tsx`、`TimelineSearchBar.tsx` 的 Esc 没看焦点，`CommandPalette`、`FilePicker`、`AppSidebar` 只读路由参数，一并改成跟随聚焦块。
- 右侧工作台：每块仍按自己的 scope 独立；多于一块时默认收起工作台（`setAway`），窄块用浮层模式。IDE 窗口不受影响。
- 手机端（`useIsMobile()` 或宽度不足 900）：只渲染聚焦块，隐藏分屏入口，不清空保存的树。
- 第一批里第 1 条的标题栏留白：多块时只有贴窗口右上角的那块顶栏加右留白、贴左上角的（侧栏收起时）加左留白。
- 测试：重写 `state/split.test.ts`（分屏、关闭折叠、上限、同一会话聚焦而不重复、forget）；改因接口变化必须改的现有测试（`sync.isolation.test.ts`、`keybindings.test.ts`、`sidebar/model.test.ts` 等）。

## 9. IDE 新增工作区（I 包，shot 17）
详见报告 A §9。要点：`IdeWindow` 顶层挂"先选机器再选路径"弹窗（只有一台在线机器时跳过选择，离线机器置灰），文件菜单和命令面板加"打开文件夹…"，`ProjectPicker` 底部加"添加工作区…"，复用 `WorkspaceDialog`；建好后等新工作区进 store 再跳转（避免闪"找不到这个项目"）。不加测试。

## 10. 思考显示（T 包，shots 18–20）
- 图 18 不是 bug：Mac 上原始记录里那段是 Opus 5.5 带签名的 `thinking` 块。不改驱动。
- 图 19–20：`lib/workLog.ts:208` 起的分组规则让两条同类工具之间的思考并进命令组。改为：连续同类工具照样合成一组，夹在中间的思考不进组，在该组之后按原顺序各自成行；组前、组后的思考照旧单独成行。安卓没有这套分组（#7 的安卓移植延后了），不改。
- 测试：改 `workLog.test.ts` 里描述旧行为的用例，加一条"夹在中间的思考移到组后"。
