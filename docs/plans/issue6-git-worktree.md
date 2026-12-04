# Issue #6 设计提案：Git Worktree 可视化与 Git 管理（精简版）

> 状态：第三轮收敛稿（分支 `feat/git-worktree-view`）
> 原则：遵循 `CLAUDE.md` 与 `docs/tech-route.md` §11（边界一次校验、内部信任类型、不做冗余探测与静默降级、契约只改 `proto/`）。

## 0. 定稿决定与执行分包（2026-12-04，优先于下文）

**owner 拍板**：分支对比包含未提交改动和未跟踪文件；移除 worktree 允许“强制删除未提交改动”“同时删除本地分支”，两项默认不勾选；移除时，挂在该 worktree 上未归档的空闲会话先归档（前端确认框列出），有运行中会话则不能移除；安卓本期完全不动；提交图画全部分支（本地、远端、标签和 HEAD），作为 M1b 和 M1 一起做完。

**契约以已提交的 proto 为准**（`proto/molchuan/node/v1/git.proto`、`session.proto`），下文字段名与之不同时按 proto：`Worktree.head` 是完整 sha，未提交文件数叫 `changed_files`，摘要文件叫 `GitDiffFile`，`CreateSessionRequest.worktree_path = 17`。本期不做 `context_lines`、Lock/Unlock、`CreateTerminal.worktree`。

**基础提交（已在 `feat/git-worktree-view`）**：契约与生成代码；节点三个新 RPC 的占位实现（返回 Unimplemented）；`web/src/lib/git.ts` 按 `(节点, 工作区, worktree)` 缓存，所有写操作带 `worktree` 参数，新增 `gitKey`、`useWorktrees`/`loadWorktrees`、`worktreeOf`；会话页（ChatHeader 变更胶囊、环境面板、分支菜单、SessionView 的 watchGit、新标签页）改用会话自己的 worktree，IDE 窗口仍用工作区本身（传 `""`）；`state/panes.ts` 新增 `DiffScope "branch"`、按 gitKey 存的 `diffBase`、仅本页的 `useGitView(scope)` / `panes.showGit(scope, tab, worktree?)`；Git 面板外壳 `panes/diff/GitPane.tsx`（按标签切换三个视图，默认显示会话自己的 worktree）、`GitTabs.tsx`，`WorktreesView.tsx` 和 `CommitGraphView.tsx` 是占位；“更改”改名“Git”；DiffPane 收 `worktree` 并贯穿所有请求，查看别的 worktree 时“待审阅”范围不可选（ReviewService 只认工作区本身）。

**并行分包**（每包一个 agy、一个 worktree，均基于基础提交；只改自己的文件，必须碰别人的文件时做最小改动并在报告里写明）：

| 包 | 分支 | 范围 | 主要文件 |
|---|---|---|---|
| G 后端 | `feat/gw-node` | 下文 M1 与 M1b 的全部 Go 部分：`resolveGitDir` 与所有请求的 `worktree`、`ListWorktrees`（含 `workspaces` 归属和 `default_base_ref`）、`RemoveWorktree`（含 force、delete_branch、主树/锁定/未归档会话拒绝）、`GetGitDiffSummary`、`GIT_DIFF_SCOPE_BRANCH`、`ListCommits` 的 parents/all_refs/skip/has_more、`CreateSession.worktree_path`、`ReadExternalFile` 放行、`SwitchBranch` 护栏收窄；同步 `docs/tech-route.md` | `server/node/git/*`、`server/node/svc_git.go`、`svc_files.go`、`session/manager.go` |
| W1 Worktrees 视图 | `feat/gw-worktrees` | 替换 `WorktreesView.tsx` 占位：每行分支/主树或 linked/锁定/目录缺失、HEAD 提交标题、ahead/behind、未提交文件数、关联会话胶囊（`worktreeOf` 实时 join，点击跳会话）、“查看变更”（`panes.showGit(scope, "changes", path)`）、“在此新建会话”（NewSession 接 `worktree` 查询参数并传 `worktree_path`）、“移除”确认框（列出将归档的会话，force/删分支默认不勾，先 `UpdateSession(archived)` 再 `RemoveWorktree`）、“回到本会话的 worktree”；`git.ts` 里加 `removeWorktree` | `WorktreesView.tsx`（可拆子文件）、`NewSession.tsx`、`lib/git.ts`（只加函数） |
| W2 变更视图 | `feat/gw-changes` | DiffPane：范围里加“分支”，`当前分支 → 基线` 选择器（默认 `default_base_ref`，候选来自 ListBranches，选择存 `diffBase`），分支范围只读（不显示暂存/放弃/提交）；分支和提交范围先拉 `GetGitDiffSummary` 建文件树；大差异单文件模式（`files > 40` 或增删合计 `> 3000`，横幅“此差异较大，每次仅显示一个文件”+ 上一个/下一个，每次只拉当前文件的 `GetGitDiff(path)`）；顶栏显示 `+N −M`；更多菜单加“复制 git apply 命令” | `DiffPane.tsx`、`DiffFileTree.tsx`、`diffTree.ts` |
| W3 高光与全屏 | `feat/gw-highlight` | `highlight.ts` 提供按行 token 的接口；`DiffFileView` 把旧侧（上下文+删除）和新侧（上下文+新增）分两段着色；`lib/wordDiff.ts` 词级差异叠加在语法色上，`index.css` 补 `--diff-*-word` 明暗 token，设置项“词级差异”（默认开，DiffPane 更多菜单里一个开关）；全屏：Git 面板最大化时顶栏有“退出全屏视图”，查看的是本会话 worktree 时底部悬浮本会话的输入框（带批注栏），否则显示“正在查看其他 worktree：跳到关联会话” | `lib/highlight.ts`、`lib/wordDiff.ts`、`DiffFileView.tsx`、`index.css`、`SessionView.tsx`、`WorkbenchColumn.tsx`/`PaneArea.tsx` |
| W4 提交图 | `feat/gw-graph` | 替换 `CommitGraphView.tsx` 占位，按下文 M1b：`lib/commitGraph.ts` 泳道布局纯函数（分页接续）、每行 SVG 泳道 + worktree/会话胶囊 + 分支/远端/标签徽标 + 标题/短 sha/作者/时间，滚到底加载下一页，点提交 `panes.setDiffScope(wsKey, "commit:"+sha)` 再 `panes.showGit(scope, "changes")` | `CommitGraphView.tsx`、`lib/commitGraph.ts` |

前端各包在 G 合并前拿不到真实数据（新 RPC 返回 Unimplemented），按契约写代码，用单元测试和 tsc 验证；合并后由我统一在真实浏览器里验证。

## 1. 核心设计决策

1. **后端驱动**：继续由 Go 调系统 `git` CLI，不引入 `go-git` / `libgit2`，**不做**启动时 `git --version` 预探测（缺失时首次调用直接带错误冒泡）。`detachhead/rebased` 底层 `git4idea` 本身也是调 `git` CLI，只借鉴其视图组织，不移植后端。
2. **Worktree 寻址与信任边界**：
   - `GitService` 现有单树请求均追加可选 `string worktree`；遵循仓库既有路径约定（`docs/tech-route.md` §4.3、`workspaces.go:97`、`session/manager.go:834` 与 `paths_windows_test.go`）：**节点出口绝对路径一律用正斜杠**（Windows 上如 `C:/Users/me/app`），**入口两种分隔符都认**。空字符串 = `workspace` 自身。
   - `server/node/svc_git.go` 入口统一走 `resolveGitDir(ctx, workspace, worktree)`：校验 `workspace` → 若 `worktree != ""` 则对入参做 `filepath.ToSlash(filepath.Clean(...))`，与 `git worktree list --porcelain -z` 的输出（同样 `filepath.ToSlash(filepath.Clean(...))`）精确比对，命中有效目录才放行，否则 `InvalidArgument`。内部 `git.*` 函数不再重复校验。
   - `SwitchBranch` 的运行中会话护栏精确到目标 worktree 根目录。
   - **文件预览放行（`server/node/svc_files.go` `ReadExternalFile`）**：热路径不变（先查现有允许根：`AgentDirs` + 工作区 + 会话 `worktree_path`）；**仅当路径不在现有允许根下时**，再对该路径所在目录跑一次 `git rev-parse --git-common-dir`，与任一工作区仓库的 `--git-common-dir` 相同才放行（仍受凭据黑名单与 1 MiB 限制）。
3. **路径对齐与 Session ↔ Worktree 实时映射**：
   - **无需独立 `canonicalPath` 或启动迁移**：`git` 记录的 worktree 路径本身就是 realpath，且在 Windows 上也输出正斜杠；`ListWorktrees` 输出时做一次 `filepath.ToSlash(filepath.Clean(p))` 即可与 `Session.worktree_path`（`CreateWorktree` 后由 `manager.go:834` `filepath.ToSlash`）对齐。`EvalSymlinks` 仅在把 `Workspace.path` 归到某个 worktree 时调用一次。
   - **节点端只算 `Worktree.workspaces`**（`repeated string`）：在 `ListWorktrees` 中对每个注册工作区做 `EvalSymlinks` + **最长路径前缀匹配**（按 `len(wt.Path)` 降序，防止 `<repo>/.claude/worktrees/*` 被误归到主 worktree）。
   - **客户端实时 join**：前端直接用 `EventService.Watch` 实时更新的 `sessions` 计算关联，避免 `ListWorktrees` 快照过时：
     `session.worktreePath === wt.path || (!session.worktreePath && wt.workspaces.includes(session.workspace))`
     （前提不变量：`Session.worktree_path` 永远存 worktree 根目录，不存子目录。）
   - **`RemoveWorktree` 对空闲会话的护栏**：`session.proto` 中会话没有独立 `CLOSED` 状态，只有 `SessionState`（`IDLE`/`RUNNING`/`FAILED`）和 `archive_time`（非空 = 已归档）。若目录被删而未归档空闲会话仍绑定该 `worktree_path`，下次发消息启动智能体会失败。**推荐做法**（不破坏“会话状态单一所有者”原则）：
     - 后端 `RemoveWorktree` 统一拒绝存在**任何运行中会话（`RUNNING`）或未归档绑定会话（`archive_time == nil`）**的 worktree（返回 `FailedPrecondition`），同时硬性拒绝主 worktree 与已锁定 worktree；已归档会话（`archive_time != nil`）不阻塞移除。
     - 前端移除弹窗若检测到未归档的空闲/失败会话，列出这些会话并提示“移除时将同时归档上述会话”；用户确认后先调现有 `UpdateSession(archived: true)`，再调 `RemoveWorktree`。有 `RUNNING` 会话时直接禁用移除并提示先停止。
4. **新鲜度与远端 SSH 成本**：保持客户端事件驱动刷新（turn 结束 / 运行中 1.5s 节流 / 窗口聚焦）+ Git 窗格可见时 10s 轮询，不上递归 `fsnotify`，不污染全局 `EventService.Watch`。`web/src/lib/git.ts` 缓存键升级为 `(nodeId, workspace, worktree)`。`ListWorktrees` 并发上限 4，仅跑轻量 `git status --porcelain=v2 --branch -z --untracked-files=normal`（不扫 untracked 行数）。
5. **分支 Diff 与大差异单文件模式**：
   - 新增 `GIT_DIFF_SCOPE_BRANCH` + `base_ref`，语义为 **`merge-base(base_ref, HEAD)` 到当前工作树（含已提交、已暂存、未暂存、untracked）**；无共同祖先直接返回 `FailedPrecondition`；默认基线按 `refs/remotes/origin/HEAD` → 本地 `main`/`master` 自动探测。分支范围下 Diff 为只读审阅（不显示 hunk 暂存）。
   - **新增轻量 `GetGitDiffSummary` 而非复用 `GetGitStatus(base_ref)`**：
     - 原因：`GitFile` 只有 `staged`/`unstaged` 两个维度，分支历史提交里的改动强塞进任一字段会破坏类型语义，且容易污染 `useGitStatus` / `GitChangesChip` 缓存，也覆盖不了大 `commit:<sha>`。
     - 折中复用：工作树范围（`all`/`staged`/`unstaged`）直接复用已拉取的 `git.status.files` 建树与判大差异（0 额外 RPC）；仅 `branch`（与 `commit`）调一次 `GetGitDiffSummary`。
   - 阈值判定（默认 `files > 40` 或 `insertions + deletions > 3000`）进入 Codex 风格**单文件模式**：顶部横幅 + `←/→` 切换，每次按需 `GetGitDiff(path)`，绕开整包 4 MiB 截断。
6. **入口、全屏布局与“高光”**：
   - **不建 `/git/$node/$workspace` 独立路由**：核查 `web/src/state/panes.ts` 与 `PaneArea.tsx` 确认，虽然 `panes.ts` 的 `scope` 只是字符串，但 `PaneProps` / `PaneArea` / `WorkbenchColumn` / `NewTabLauncher` 全链路硬依赖 `session`。个人工具中直接复用现有工作台更轻：将右侧启动器与标签栏的 `更改` 改名为 `Git`（内部保留 `PaneKind = "diff"` 兼容持久化布局），内部切换 `变更` | `Worktrees` 两个视图。
   - **Codex 全屏模式**：复用 `WorkbenchColumn` 最大化（`layout.maximized === "diff"`），顶栏显示 `退出全屏视图`（保留 macOS 红绿灯避让），并在 `SessionView.tsx` 打破最大化隐藏聊天区的限制——**仅当查看本会话所在 worktree 时**底部悬浮 `SessionComposer`（带批注栏），切去其他 worktree 时底部显示“正在查看其他 Worktree：跳转关联会话 / 在此新建会话”，防批注发错会话。
   - **高光**：(a) `highlight.ts` 暴露 token 级着色，按 `old`（`ctx+del`）与 `new`（`ctx+add`）双流分别给 Shiki 着色，修掉删增行混拼串台；(b) 纯 TS 词级 diff（`web/src/lib/wordDiff.ts`，零新依赖）按字符区间切分叠加在 Shiki token 上，在 `index.css` 补充 `--diff-addition-word` / `--diff-deletion-word`；(c) 保留行底色并优化行号旁 hover `+` 批注入口。

---

## 2. 分期交付清单

### M1（最小可上线闭环）

- **Proto 改动**（`make gen`）
  - `proto/molchuan/node/v1/git.proto`：
    - 现有 10 个 Request 追加 `string worktree`；
    - `GitDiffScope` 追加 `GIT_DIFF_SCOPE_BRANCH = 3`；`GetGitDiffRequest` 追加 `string base_ref`；
    - 新增 `ListWorktrees`（`Worktree{path, branch, head_sha, main, locked, lock_reason, prunable, upstream, ahead, behind, dirty_files, head_subject, head_time, workspaces[]}` + `default_base_ref`；`head_sha` 用完整 40 位 SHA，供 M1b 提交图与 `Commit.sha` 精确匹配）；
    - 新增 `GetGitDiffSummary`（`DiffFileSummary{path, from_path, change, insertions, deletions, binary}` + 总计）；
    - 新增 `RemoveWorktree(workspace, worktree, force, delete_branch)`（支持强制删除未提交改动与顺带删本地分支；前端两项均默认不勾选；后端硬性禁止移除主 worktree、已锁定 worktree、存在 `RUNNING` 或未归档绑定会话的 worktree；删分支走 `git branch -d` 拒绝删未合并分支；目录缺失自动 prune）。
  - `proto/molchuan/node/v1/session.proto`：
    - `CreateSessionRequest` 追加 `string worktree_path = 17`（与 `worktree_branch` 互斥，在已有 worktree 中新建会话）。
- **Go 文件**
  - `server/node/git/worktree.go`：`ListWorktrees`（输出做 `filepath.ToSlash(filepath.Clean(...))`，含并发限流轻量状态、默认基线探测）、`RemoveWorktree` 支持 `force` 与可选删分支（`git branch -d`）。
  - `server/node/git/diff.go`：支持 `GIT_DIFF_SCOPE_BRANCH` + `base_ref`（merge-base + 工作树 + untracked）及 `DiffSummary`。
  - `server/node/svc_git.go`：`resolveGitDir`、`ListWorktrees`（`EvalSymlinks` + 最长前缀计算 `workspaces`）、`GetGitDiffSummary`、`RemoveWorktree`（禁主树/锁定/运行中及未归档会话）、收紧 `SwitchBranch` 护栏。
  - `server/node/svc_files.go`：`ReadExternalFile` 仅在路径未命中现有允许根时，按 `git rev-parse --git-common-dir` 校验是否同属工作区仓库。
  - `server/node/session/manager.go`：支持 `CreateSessionRequest.worktree_path`（经 `resolveGitDir` 校验）。
- **Web（& Tauri 桌面端共用）文件**
  - `web/src/lib/git.ts`：缓存与 watch 键改为 `(nodeId, workspace, worktree)`，新增 `listWorktrees` / `removeWorktree`。
  - `web/src/lib/highlight.ts` + 新增 `web/src/lib/wordDiff.ts` + `web/src/index.css`：Shiki token 接口、词级 diff 区间叠加、`--diff-*-word` 主题 token。
  - `web/src/state/panes.ts`：`DiffScope` 增加 `branch:<baseRef>`，增加选中 worktree 状态。
  - `web/src/components/panes/registry.tsx`、`NewTabLauncher.tsx`、`PaneToggle.tsx`、`BranchMenu.tsx`：`更改` → `Git`；`GitChangesChip` / `BranchMenu` 绑定会话自身 worktree。
  - `web/src/components/panes/diff/DiffPane.tsx`、`DiffFileView.tsx`、`DiffFileTree.tsx`、`diffTree.ts` + 新增 `WorktreeList.tsx`：`变更`/`Worktrees` 双视图、分支对比选择器、大差异单文件模式、old/new 分流着色 + 词级高光、Worktree 列表（关联会话直跳、新建会话、移除弹窗含默认不勾选的“强制删除未提交改动”与“顺带删除本地分支”）。
  - `web/src/components/session/SessionView.tsx`、`WorkbenchColumn.tsx`、`NewSession.tsx`：全屏 `Git` 视图（`退出全屏视图` + 条件悬浮 `SessionComposer`）；`NewSession` 接受 `worktree` query 参数。
- **Android 文件**
  - 本期完全不动（全部移至后续里程碑）。
- **文档同步**
  - `docs/tech-route.md`：更新 §4.3（`GitService` 新 RPC 与 `worktree` 寻址、`SessionService.CreateSession.worktree_path`、`FileService.ReadExternalFile` 规则）及 §4.4（右侧工作台 `Git` 窗格与全屏布局）。
- **测试（只列真正需要的）**
  - 扩展 `server/node/git/worktree_test.go`：`ListWorktrees`（主树/linked/locked/prunable/嵌套 `.claude/worktrees/`）、`RemoveWorktree`（脏目录默认拒绝、`force` 删除、锁定拒绝、`delete_branch` 安全删除）。
  - 扩展 `server/node/git/diff_test.go`：`GIT_DIFF_SCOPE_BRANCH`（排除目标分支新提交 + 含已提交/未提交/untracked、orphan 报错）、`DiffSummary`。
  - 新增 `server/node/svc_git_test.go`：信任边界（越界 `worktree` 被拒）、`workspaces` 最长前缀匹配、`SwitchBranch`/`RemoveWorktree` 护栏（运行中及未归档会话拦目标 worktree，已归档会话放行）。
  - 扩展 `web/src/lib/git.test.ts`：按 `(nodeId, workspace, worktree)` 隔离缓存与刷新。
  - 扩展 `web/src/lib/diff.test.ts`：`wordDiff` 纯函数与 token 区间切分叠加。
  - 扩展 `web/src/components/panes/diff/diffTree.test.ts`：单文件模式的前后文件导航与树构建。

---

### M1b（提交图，紧随 M1 核心，同属本 issue）

画全部分支（本地 + 远端 + 标签，即 `git log --branches --remotes --tags`，若当前为 detached HEAD 则附带 `HEAD`），在 `Git` 窗格顶栏增加第三个视图标签 `提交图`（`变更` | `Worktrees` | `提交图`）。

- **Proto 改动**（`proto/molchuan/node/v1/git.proto`）
  - `Commit` 追加 `repeated string parents = 7`（完整父提交 SHA 列表，root commit 为空）。
  - `ListCommitsRequest` 追加 `bool all_refs = 5`（为 `true` 时忽略 `ref`，遍历全部分支/远端/标签及 detached HEAD）与 `int32 skip = 6`（分页偏移，`< 0` 在信任边界返回 `InvalidArgument`）。
  - `ListCommitsResponse` 追加 `bool has_more = 2`（后端按 `limit + 1` 拉取判断是否还有下一页，不额外跑计数命令）。
- **排序方式**
  - 默认用 **`--date-order`**：`--date-order` 与 `--topo-order` 都受“父提交不先于子提交”的拓扑约束，Git 走的是同一套拓扑遍历（有 commit-graph 时都能增量输出，没有时都要先走完可达图），区别只在同层并列提交的顺序；选 `--date-order` 是因为同层按时间排序，更接近直觉。
  - 分页采用无状态 `--skip=<skip> -n <limit+1>`；前端 append 时按 `commit.sha` 去重，刷新或 `HEAD` 变更时重置 `skip = 0` 重拉，不在节点保存游标状态。
- **前端泳道布局与分页接续**
  - 纯函数算法放在 `web/src/lib/commitGraph.ts`（无 DOM/React 依赖）：
    - 维护增量状态 `GraphState`（当前活跃泳道槽位数组 `lanes: (string | null)[]`，每槽记录正在等待的父提交 SHA，及稳定颜色槽）。
    - 导出 `layoutCommits(commits, prevState?) → { rows, state }`：线性单遍扫描，第一父提交优先沿用当前列保持主干笔直，多分支汇合释放多余槽位，merge 的其余父提交复用已有等待槽或开新槽，每行产出轻量 SVG 绘制指令（节点列、直通线、合入线、分叉线）。
    - **分页接续**：加载下一页时直接把上一页的 `state` 传入 `layoutCommits(nextPage, state)`，新行无缝接续旧行底部未闭合的连线，已渲染行零重算、零抖动。
  - 视图组件放在 `web/src/components/panes/diff/CommitGraphView.tsx`（每行固定高度内联 SVG，支持滚动触底加载更多）。
- **每行展示内容**（从左到右）
  1. SVG 泳道与提交圆点（当前 worktree 的 HEAD 加粗外环）。
  2. **Worktree 与会话胶囊**：前端用 `wt.headSha === commit.sha` 将 `ListWorktrees` 结果与实时会话 join，展示检出在该提交的 worktree 标签（脏状态带点）及该 worktree 上关联的会话图标/状态点（点击直跳 `/s/$node/$session`）。
  3. **Git Ref 徽标**：解析 `commit.refs` 区分本地分支、远端分支与标签。
  4. **提交说明**（`subject`）与右侧元信息（`short_sha`、`author`、相对时间）。
- **点击提交复用 Diff**
  - 点击任意提交行，直接调用 `panes.setDiffScope(key, "commit:" + commit.sha)` 并切到 `变更` 标签——完全复用 M1 的 `DiffPane`、高光、`GetGitDiffSummary` 与大差异单文件模式；切回 `提交图` 标签保留已加载页与滚动位置。
- **Go 文件**
  - `server/node/git/log.go`：`Commits` 解析 `%P` 填充 `Parents`，支持 `all_refs`（`--date-order --branches --remotes --tags` + detached `HEAD`）、`skip`、`limit+1` 判定 `has_more`。
  - `server/node/svc_git.go`：透传新字段与 `skip < 0` 校验。
- **Web 文件**
  - 新增 `web/src/lib/commitGraph.ts`、`web/src/components/panes/diff/CommitGraphView.tsx`；更新 `DiffPane.tsx` 接入 `提交图` 标签与点击跳 `commit:<sha>`。
- **测试**
  - 扩展 `server/node/git/log_test.go`：`Commit.Parents` 解析（root / 单父 / merge 双父）、`all_refs`（多分支+远端+标签+detached HEAD）、`skip` 与 `has_more`。
  - 新增 `web/src/lib/commitGraph.test.ts`：泳道布局纯函数单测（线性、分叉/合流、多分支交错、orphan 根，以及分两页接续布局与整批布局结果完全等价）。

---

### M2（管理补全与动态感知）

- **Proto 改动**
  - `git.proto`：新增 `CreateWorktree`（支持新分支或已有分支）、`LockWorktree`、`UnlockWorktree`；`GetGitDiffRequest` 追加 `int32 context_lines`（加载完整文件）。
  - `terminal.proto`：`CreateTerminalRequest` 追加 `string worktree`；`Terminal` 追加 `string worktree_path`。
- **Go 文件**
  - `server/node/git/{worktree,diff}.go`、`svc_git.go`、`svc_terminal.go`。
  - `server/node/driver/{claude,codex}/`：核实实际 CLI 事件后，捕获智能体中途自建/切换 worktree（如 Claude `EnterWorktree`、Codex `thread/settings/updated.cwd`）并回写 `Session.worktree_path` + 发 `SessionChanged`。
- **Web 文件**
  - `WorktreeList.tsx` 增加新建/锁定/开终端/“让智能体合并或变基”快捷动作；`DiffPane.tsx` 增加加载完整文件与 Markdown 渲染预览。
- **Android 文件**
  - `android/.../ui/SessionSidePanel.kt`、`WorkspacePanes.kt`：透传 `session.worktreePath` 修复 worktree 会话 Diff 错位；增加 Worktree 列表切换与会话直跳，接入 `GetGitDiffSummary` 与分支对比范围。
- **测试**
  - 扩展 `worktree_test.go`（已有分支创建、lock/unlock）；驱动新增 fixture 回放测试验证动态 worktree 捕获。

---

## 3. 待拍板问题（更新后）

1. **分支 Diff 摘要选型**：同意新增轻量 `GetGitDiffSummary`（`GitStatus` 保持纯粹，工作树范围 0 额外 RPC，分支/提交走 `GetGitDiffSummary`），还是仍坚持往 `GetGitStatusRequest` 加 `base_ref`？
2. **分支 Diff 语义**：确认 `分支 → origin/main` 默认包含未提交改动（`merge-base` → 工作树 + untracked）？
