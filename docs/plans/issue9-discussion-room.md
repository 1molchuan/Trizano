# Issue #9 讨论室问题：定稿

> 来源：`trizano-private#9` 正文和 4 条评论。Claude 写初稿，Antigravity 对照代码评审（报告 `/root/1molchuan-work/issue9/reports/review-r1.md`），本文是两边合并后的定稿。与初稿冲突时以本文为准。
>
> 基础分支 `feat/issue9-discussion`：`b91a583` 是 proto 与生成代码，`f9b2734` 是各包共用的 Go 接口（见 §2）。各包只做自己那一节。

## 0. 需求与结论

| # | 需求原话（简） | 结论 |
|---|---|---|
| 1 | agy 操作被拦截后直接显示结束；要告诉它权限规则、能用什么命令；被拦的 `ls -la …/{a,b,…}` 其实没问题 | §3 A：放宽误拦、提示词先讲规则、被拦后补发一次 |
| 2 | 自定义时暴露一部分接口，允许读写或编写 | §4 B：脚本读写原语 + 角色级受限写 |
| 3 | 大讨论以后要有地方写；有限读写有益 | §4 B：讨论室目录，内置模式自动写 `summary.md`，可一键存为计划 |
| 4 | 讨论中仍显示流程图和阶段，便于对照 | §5 C：用 dry-run 得到全部阶段，未到的阶段以 `pending` 显示 |
| 5 | 刻意加入人的因素：一轮后可对点追问，可选择是否继续 | §6 D：`room.human` + `ask_user` 多选 + 辅助函数 `checkpoint` |

评审后砍掉的初稿内容：只读参与者默认可写讨论室目录（驱动原生只读会挡住，且多人并发写同一目录没有意义）；`DiscussionGraph` 嵌套整棵 dry-run 树和弹窗双标签；Go 层的 `room.checkpoint` 原语和三题表单。

## 1. 现状要点（代码事实）

- 只读参与者的工具审批由 `session/readonly_policy.go` 自动应答。`shellro` 词法阶段遇到 `{` `}` 直接拒绝；工具输入带 `BypassSandbox=true` 也直接拒绝。
- 拒绝理由只有 Claude 能收到（`permissionDeny.Message`）。ACP（`acp.go` 的 `Answer`）和 Codex（`codex.go` 的 `Answer`）都忽略 `text`，协议本身没有理由字段。agy 只看到「denied」就空回复结束，讨论室记为失败。
- Claude 只读时传 `--disallowedTools Edit,Write,NotebookEdit`；Codex 只读用 `read-only` 沙箱；OpenCode 只读选 `plan` 模式。所以只读参与者的写操作多数根本到不了会话层审批。
- `layout.go` 只把已进入的阶段放进 `DiscussionGraph.stages`。Web `DiscussionGraphCard` 和安卓 `DiscussionGraphUi.kt` 的阶段胶囊已经有「已过 / 当前 / 未到」三种样式，只是「未到」从来没有数据。
- 多题 Prompt 在 Web 是翻页向导，在安卓是全部平铺；`multi_select` 时两端都支持「勾选若干项 + 同时输入自由文本」一起提交。
- 同名参与者：`presets.go` 只在名字为空时加 `#n`；Web 建房页切换已有参与者的智能体时直接把名字改成智能体标题，不去重（截图里两个「Antigravity」就是这么来的）。

## 2. 契约与共用接口（基础分支已提交，各包不要改）

```protobuf
message Session          { repeated string write_scope = 34; }        // workspace-relative globs
message DiscussionConfig { bool human_checkpoints = 8; string room_dir = 9; }
message DiscussionRole   { repeated string write = 8; }               // "{room}" = room_dir
message DiscussionGraph  { repeated string artifacts = 9; }           // paths written by room.write
// GraphNode.state 新增取值 "pending"：本次 run 还没进入的阶段。
```

Go（`f9b2734`）：

- `discussion.TurnResult.Denied []DeniedOp`，`DeniedOp{Tool, Target, Reason}`：本轮被只读策略拒绝的操作，按顺序。P1 填，P2 用。
- `discussion.CreateParticipantSpec.WriteScope []string`：角色 `write` 展开 `{room}` 后的 glob，`conn.go` 已经填好。P1 用。
- `discussion.Options.WorkspaceDir`（`session.go` 已接上）和 `Conn.workspaceDir`：房间工作区的绝对路径。P3 用。
- `discussion.RoomDir(id, t)`：建房时写进 `DiscussionConfig.room_dir`（`.trizano/discussions/<日期>-<会话 id>`）；旧房间在 `NewConn` 里补成 `.trizano/discussions/<会话 id>`。目录不预先创建，第一次写时再建。
- `discussion.RoleWriteScope(role, roomDir)`：展开 `{room}`；`can_edit` 的角色返回 nil。
- `shellro.Summary()`：给智能体看的可用命令说明（中文一段话）。P2 用。

## 3. A 拦截之后（P1 + P2）

- **A1 放宽 shellro（P1）**：词内的 `{` `}` 当普通字符（`a/{b,c}`、`{x,y}.go`、`${HOME}` 都放行）；单独成词的 `{`、`}`（命令组）仍拒绝。命令名位置的 `{ls,cat}` 不在白名单里，自然被拒。
- **A2 不再看 BypassSandbox（P1）**：删掉 `isBypassSandboxTool` 及其调用，命令过了 `shellro` 就放行。威胁模型是「合作的智能体别误写」，只读命令在沙箱外跑还是只读。
- **A3 提示词先讲规则（P2）**：`buildPrompt` 的只读规则从一句话改成：
  - 只读角色：「本讨论为只读分析，不要修改、创建或删除工作区文件。可以使用读文件和搜索工具。」加上 `shellro.Summary()`。
  - 角色有 `WriteScope`：再加一句「只允许编辑这些路径：…」。
  - 不提沙箱。
- **A4 被拦后补发一次（P1 记录，P2 补发）**：
  - P1：会话层自动拒绝时把 `DeniedOp` 记到本轮（`autoDeniedByTurn` 改为存明细，计数取长度），`ReadTurnResult` 带出 `Denied`。`Tool` 用 `shell` / `edit` / 工具名，`Target` 用命令原文或路径（多路径用空格连），`Reason` 用策略理由。
  - P2：参与者本轮结束时，若 `len(res.Denied) > 0` 且（结局不是 COMPLETED 或回复为空），并且这次 `ask` 里还没给他补发过，就**不记失败**，给他发一条补发消息，重新 `Watch`，进度保持「分析中」、树节点保持 `active`。补发前把 `sp.base*` 刷新为本次的 `res.Context`，避免用量重复计入；`delete(c.run.active, …)` 只在确定不补发之后做。补发消息：
    > 你刚才的操作被讨论室的只读策略拦截了，这不是用户手动拒绝，可以换一种允许的方式继续：
    > - `<Tool>`：`<Target>`（<Reason>）
    > …（全部列出）
    > <与 A3 相同的规则段>
    > 请改用允许的方式继续分析，或直接基于已掌握的信息完成本轮发言，并按要求附上元信息。
  - 补发后仍为空或失败，照旧记失败。
- **A5 时间线提示（P2）**：有拦截时的提示改为「已拦截 <名字> 的操作：`<第一条 Target，截到 80 字>`（<Reason>）等 N 项，已提示它换用允许的方式继续」；不补发的情况（已有正常回复）只说「已拦截 … 等 N 项」。
- **A6 同名去重（P2 节点，P4/P5 客户端）**：
  - 节点：`NormalizeAndValidateConfig` 对所有名字（含显式传入的）去重，第二个起加 ` #n`，并跳过已被占用的名字（已有「X #2」时再来两个「X」，得到「X #3」）。
  - 客户端：建房页切换参与者智能体时，按同样规则生成名字。

## 4. B 有限读写（P1 + P3 + 客户端）

### B1 讨论室目录与脚本读写原语（P3）

- Starlark 新增：
  - `room.dir` → str：讨论室目录（工作区相对）。
  - `room.read(path)` → str 或 None：读房间工作区内的文件，`path` 为工作区相对路径；不存在返回 None；超过 256KB 或路径越出工作区报错。
  - `room.write(path, text)` → str：`path` 相对 `room.dir`（也接受以 `room.dir` 开头的工作区相对路径），越出 `room.dir` 报错；按需创建目录，覆盖写；返回工作区相对路径，并去重追加进本次 run 的 `DiscussionGraph.artifacts`。
- 读写都发给 `loop()` 执行（新增 `scriptReq` 种类），Starlark 仍然没有 IO。dry-run（`Options.WorkspaceDir` 为空时）读一律返回 None，写进内存，照样登记 `artifacts`。
- 5 个内置模式的 `finale` 在主席总结后调用 `room.write("summary.md", <总结全文>)`（`knockout`/`moderated` 等有终局发言的同理，脚本里拿得到的那条 Entry 的 `text`）。
- `modes/GUIDE.md` 和 `docs/discussion-modes.md` §5 补上新原语、`room.human`、`ask_user(multi_select=)`、`parse_mentions`、`checkpoint`、角色 `write`。

### B2 角色级受限写（P1，P3 管清单校验）

- 清单角色加 `"write": ["{room}/**", "docs/**"]`。`can_edit: true` 时忽略。
- P3：`modes.go` 校验 `write`：每项是非空的相对 glob，不能以 `/` 开头、不能含 `..` 段，`path.Match` 语法正确（`**` 按「任意多层」处理，见下）。`--check` 对非法项报错一例即可。
- P1：
  - `CreateParticipant` 把 `spec.WriteScope` 写进子会话的 `Session.write_scope`（持久化，重启后照旧）。
  - 匹配规则：glob 以工作区为根；`**` 匹配任意多层目录，其余段用 `path.Match`。路径先相对子会话工作目录解析成绝对路径、`filepath.Clean`，再求工作区相对路径；越出工作区不匹配。
  - `readonly_policy`：`TOOL_KIND_EDIT` 时，若会话有 `write_scope`，且所有目标路径都匹配，就放行（ALLOW_ONCE）；否则拒绝，理由写明「只允许编辑：<scope>」。拿不到任何目标路径也拒绝。Codex 重命名的 `"old → new"` 两端都要匹配。shell 仍走 `shellro`。
  - 驱动：
    - Claude：有 `write_scope` 时不传 `--disallowedTools`，模式选会为编辑发审批的那一档（ASK 级）。
    - ACP：`TOOL_KIND_EDIT` 且 `FileChanges` 为空时，从 `locations` 和 `rawInput` 常见键（`path`、`file_path`、`filePath`、`TargetFile`、`Path`）补出路径填进 `FileChanges`（只填 `path`）。有 `write_scope` 时 `ResolveDiscussionMode` 选 ASK 级模式（不选 OpenCode 的 `plan`）。
    - Codex：本期不支持。建房时某个 Codex 参与者被分到带 `write` 的只读角色，`createDiscussion` 返回 `InvalidArgument`：「Codex 暂不支持限定目录可写，请把该角色设为可写或换用其他智能体」。
- 客户端：建房页角色名旁，`write` 非空且非 `can_edit` 的显示「限定可写」（悬停/长按显示路径列表）。

### B3 客户端产出物（P4 / P5）

- 讨论树卡片：`artifacts` 非空时多一行「产出：」加文件胶囊。Web 点击用时间线的 `onOpenFile` 打开；安卓有现成的文件查看入口就用，没有就只显示路径。
- 主席总结（`kind == SYNTHESIS`）的发言行加按钮「存为计划」：调 `KnowledgeService.CreatePlan`，`title` 用讨论室标题，`body` 用总结正文；成功后 toast「已存为计划」并可跳到项目知识的计划页（已有入口就用）。
- 总结发言行下面一行淡色小字：「可继续发消息开始新一轮，或用 @成员 单独追问」。

## 5. C 讨论中显示完整流程（P2 + 客户端）

- **节点（P2）**：
  - 常规 run 开始时（`singleDirect` 和只跑 `finale` 的 `/summarize` 不做），用本房间的配置跑一次 `DryRunConfig(cfg, 1, …)`，按首次出现去重得到 `plannedStages`，交给 `newRunTree`。dry-run 失败就当没有计划阶段，不报错（它只是显示用的示意）。注意 dry-run 本身用的是同一个 `Conn` 引擎，不能递归触发 dry-run。
  - `layoutTree`：run 进行中（`activeStage >= 0`）时，把 `plannedStages` 里还没进入过的阶段名按顺序追加到 `stages` 末尾，并在树上挂 `kind: "stage", state: "pending"` 的节点（没有子节点）。run 结束后不再追加。脚本实际走到计划外的阶段照常追加，同名阶段再次进入的现有处理不变。
  - `layout_test.go` 的无重叠检查覆盖带 pending 节点的情况。
- **Web（P4）/ 安卓（P5）**：卡片胶囊的「未到」样式已经有了，数据来了就会显示，检查一下效果即可；弹窗画布里 `pending` 的阶段节点画成虚线框、淡色文字；`active` 的阶段节点沿用现有高亮。

## 6. D 人的因素（P3 + 客户端）

- **`room.human`**（P3）：只读 bool，等于 `DiscussionConfig.human_checkpoints`。
- **`room.ask_user(question, options=[], multi_select=False)`**（P3）：返回值从 `struct(choice, text)` 扩为 `struct(choice, choices, text)`。`multi_select=True` 时 Prompt 的那道题设 `multi_select`，回答里命中 `options` 的放进 `choices`（`choice` 取第一个），其余自由文本拼进 `text`。旧调用不受影响。dry-run 时单选取第一个选项，多选取 `[第一个选项]`、`text` 为「（试跑追问）」。
- **`parse_mentions(text, participants)`**（P3）：内置函数，复用 `mention.go` 的 `ParseMentions`，返回命中的 Participant 列表。
- **辅助库 `checkpoint(room, question=…)`**（P3，写在 `modes/discussion.star`）：

  ```python
  def checkpoint(room, question = "本轮结束，接下来？"):
      if not room.human:
          return True
      while True:
          ans = room.ask_user(question + "\n（也可以直接输入问题追问全员，或 @成员 单独追问）",
                              options = ["继续下一轮", "追问指定成员", "现在总结"])
          if ans.choice == "现在总结":
              return False
          if ans.choice == "继续下一轮" or (ans.choice == "" and ans.text == ""):
              return True
          if ans.choice == "追问指定成员":
              picked = room.ask_user("勾选要追问的成员，并在输入框写下问题：",
                                     options = [p.name for p in room.participants], multi_select = True)
              targets = [p for p in room.participants if p.name in picked.choices]
              if not targets or not picked.text:
                  continue
              text = picked.text
          else:
              targets = parse_mentions(ans.text, room.participants) or room.participants
              text = ans.text
          room.ask(targets, "用户追问：" + text, see = "new", group = "人工追问")
  ```

  「跳过」（deny）等同「继续下一轮」。
- **内置模式接入**（P3）：`committee`、`oxford`、`review` 在独立阶段之后和每轮交叉阶段之后（收敛判断未通过时）调用 `if not checkpoint(room): return`；`moderated` 在每轮成员发言之后；`knockout` 在每轮淘汰之后。`human_checkpoints` 为假时行为与现在完全一致（现有测试必须原样通过）。
- **轮数上限不变**：追问也算一批 `ask`，计入 `room.rounds`。客户端在打开开关时把轮数调到上限（见下），由人来决定何时停。
- **客户端（P4/P5）**：建房页加开关「每轮结束后由我决定」，说明文字「每轮结束后暂停，可以继续、追问指定成员或直接总结」。打开时把「最多轮数」调到滑块上限，关掉时恢复模式默认值。写进 `DiscussionConfig.human_checkpoints`，流程预览请求也带上（预览里会出现关口节点）。

## 7. 分包

| 包 | 分支 | 范围 | 主要文件 |
|---|---|---|---|
| P1 只读与受限写 | `feat/i9-policy` | A1 A2、A4 的记录、B2 的会话层与驱动 | `internal/shellro/`、`session/readonly_policy.go`、`session/session.go`、`session/policy.go`、`session/discussion_backend.go`（`CreateParticipant`、`ReadTurnResult`、`createDiscussion` 的 Codex 检查）、`session/manager.go`、`driver/claude/`、`driver/acp/` |
| P2 引擎与流程 | `feat/i9-engine` | A3 A4 A5、A6 节点端、C 节点端 | `session/discussion/conn.go`（`buildPrompt`、watch 回调、`startRun`）、`layout.go`、`presets.go` 及对应测试 |
| P3 原语与内置模式 | `feat/i9-script` | B1、B2 清单校验、D 节点端、文档 | `session/discussion/script.go`、`dryrun.go`、`modes.go`、`modes/*`、`conn.go`（只动脚本请求分发、`dispatchAskUser`、`extractUserPromptAnswer`）、`layout.go`（只加 `artifacts` 一处）、`docs/discussion-modes.md` |
| P4 Web | `feat/i9-web` | A6、B2 角标、B3、C、D 的 Web 端 | `web/src/components/DiscussionSetup.tsx`、`web/src/lib/discussion.ts`、`session/timeline/Discussion*.tsx` |
| P5 安卓 | `feat/i9-android` | 同 P4 的安卓端 | `android/.../ui/DiscussionUi.kt`、`DiscussionGraphUi.kt`、`Timeline.kt` 相关处 |

P2 与 P3 都动 `conn.go`，但函数不重叠；合并由协调者处理。

## 8. 测试（只写这些，加上因改动必须修改的现有测试）

- **P1**
  1. `shellro`：`ls -la a/{b,c} d/{e,f}` 放行；`{ ls; }` 拒绝；`echo ${HOME}` 放行。
  2. `readonly_policy`：带 `BypassSandbox` 的 `ls -la` 放行（改现有用例）；有 `write_scope` 时目录内 EDIT 放行、目录外拒绝且理由含范围、`../` 越界拒绝、拿不到路径拒绝；Codex 重命名一端在范围外拒绝。
  3. 会话层：只读会话一次自动拒绝后，`ReadTurnResult` 的 `Denied` 带命令原文和理由。
  4. ACP：EDIT 工具只有 `locations` 时 `FileChanges` 被补出路径。
  5. Claude：有 `write_scope` 的只读会话启动参数里没有 `--disallowedTools`（有现成参数测试就并进去）。
  6. 建房：Codex 参与者落到带 `write` 的只读角色时返回 `InvalidArgument`。
- **P2**
  1. 参与者第一次空回复且有 `Denied`：收到一次补发，补发内容含被拒命令和规则段；第二次有正文时记为正常发言，`usage` 不重复计入。
  2. 补发后仍空：记失败，提示文案正确。
  3. 显式同名去重：`["X", "X", "X #2", "X"]` → `["X", "X #3", "X #2", "X #4"]`（或等价的无碰撞结果，测试写死实际规则）。
  4. 进行中的 `DiscussionGraph` 含 pending 阶段，结束后没有；布局无重叠。
  5. 只读角色的 prompt 含 `shellro.Summary()`；有 `WriteScope` 的含路径（并进现有 prompt 测试）。
- **P3**
  1. `room.write` 越出 `room.dir` 报错且带回溯；`room.read` 越出工作区报错；写入后 `artifacts` 有该路径；真实目录下第一次写会创建目录。
  2. dry-run 下 `room.write` 不碰磁盘，`artifacts` 照样登记。
  3. `ask_user(multi_select=True)` 的回答拆成 `choices` 和 `text`。
  4. `checkpoint` 四个分支：继续、现在总结、直接输入 `@成员` 追问、勾选成员追问（追问后回到关口）。
  5. 5 个内置模式在 `human_checkpoints` 开和关时都能 dry-run 跑完；committee 的 `artifacts` 含 `summary.md`。
  6. `--check` 对非法 `write`（含 `..`）报错。
- **P4**：名字去重函数放进 `lib/discussion.ts`，一个 vitest 用例；其余靠 `tsc` 和协调者的浏览器走查。
- **P5**：编译通过；不加测试。

## 9. 第二轮：读写不污染分支、权限由模式代码决定

> 仓主反馈：「读写污染分支，目前这个处理不好」「成员手动加权限也不好，我们用代码生成自定义模式就规定了成员的职能，自定义模式的设计哲学是简洁、高自由度」；读写设置留在代码层（清单字段、Starlark 名字）是对的。与 Antigravity 讨论后的方案（报告 `/root/1molchuan-work/issue9/r2/review-agy.md`）经仓主同意。本节与前文冲突时以本节为准：§4 B1 的仓库内讨论室目录、B2 的角色 `write` 与受限写、内置模式写 `summary.md` 都作废。

### 9.0 结论

- **只读讨论**（内置五个模式都是）：照旧在房间工作区当前检出里跑，能看到未提交的改动；不往仓库写任何文件。内置模式去掉 `room.write("summary.md", …)`，结论留在时间线，要留存就点「存为计划」。
- **脚本写**：`room.write` 写到节点私有目录 `<node-root>/discussions/<日期>-<会话 id>/`（`DiscussionConfig.room_dir`，绝对路径），仓库里不出现；`artifacts` 存绝对路径，客户端经 `ReadExternalFile` 只读预览；删讨论室时一并删除该目录。
- **成员写**：清单模式级 `"writable": true`（或旧的 `canEdit` 角色）的房间，建房时开独立 worktree，分支 `discussion/<会话 id>`，全员都在里面跑；**不自动提交**，用户在 Git 窗格看改动、提交、合并或删除 worktree。建房请求带了 `worktree_path` 时直接用那个 worktree（只读模式也一样，讨论就在那个 worktree 里跑）。非 git 工作区建可写房间直接报错。
- **谁能写、什么时候写**：`room.ask(who, prompt, write=True)`，只有这一步、这些人能写，其余步骤只读；只能在可写房间用，否则报错。旧 `canEdit` 角色的成员在未显式传 `write` 时默认 `write=True`。
- **实现方式**：可写房间的成员子会话不是 `read_only`；每次 `ask` 前引擎调 `Backend.SetWrite`：写步切到「可写角色」的姿态（`ResolveDiscussionMode(agent, "", true)`，即各智能体的接受编辑档），读步切回只读姿态（`ResolveDiscussionMode(agent, "", false)`）并打开会话层只读策略（内存里的 `turnReadOnly`，不持久化；引擎每次 `ask` 前都会重新设置）。实测（2026-12-06，`/root/1molchuan-work/issue9/r2/live/`）：Claude（default↔acceptEdits）、Codex（read-only↔default）、OpenCode（plan↔build）、agy（default↔accept-edits）在同一会话里切换都即时生效，切回只读后不再写文件。
- 可写房间里转给用户的代理批准**去掉「总是允许」类选项**，免得写步点了之后读步也被放行。
- 新原语 `room.diff()`：可写房间返回讨论分支相对基线的改动（含未提交和未跟踪文件，超过 256KB 截断并注明）；没有 worktree 的房间和 dry-run 返回 `""`。
- 第一轮的路径限定可写整套（`Session.write_scope`、`DiscussionRole.write`、glob 匹配、ACP 补路径、Codex 拒建、「限定可写」界面）已在基础分支 `cead0e7` 删除。Codex 不再受限。

### 9.1 契约与共用接口（基础分支 `53131e7` 已提交，各包不要改）

- proto：`DiscussionMode.writable = 8`；`DiscussionConfig.room_dir` 改为节点私有绝对路径；`DiscussionRole.can_edit` 注释为旧字段。
- `discussion.ModeWritable(mode)`：`writable` 或任一角色 `can_edit`。
- `discussion.RoomDir(nodeRoot, id, t)`：`<nodeRoot>/discussions/<日期>-<id>`；建房时写入 `room_dir`，旧房间由 `Options.RoomDir` 补上。
- `discussion.Backend` 新增 `SetWrite(ctx, nodeID, session, write bool) error` 和 `Diff(ctx, dir) (string, error)`；`localDiscussionBackend` 里目前是 Unimplemented 桩，`dryRunBackend` 和测试 `fakeBackend` 是空实现。
- `CreateParticipantSpec` 新增 `Writable`（房间可写：建非 `read_only` 的可切换子会话）和 `WorktreePath`（房间 worktree）。
- `discussion.Options` 新增 `WorktreePath`、`RoomDir`；`WorkspaceDir` 在有 worktree 时就是 worktree。`session.go` 已接好（读的是讨论室 `Session.worktree_path`）。

### 9.2 分包

| 包 | 分支 | 范围 |
|---|---|---|
| Q1 节点 | `feat/i9r2-node` | 建房开/复用 worktree；成员子会话带 worktree、可写房间不设 `read_only`；`SetWrite`、`Diff` 的实现与会话层 `turnReadOnly`；`ReadExternalFile` 加 `<node-root>/discussions`；删讨论室时删 `room_dir`、`remove_worktree` 对讨论室生效 |
| Q2 引擎 | `feat/i9r2-engine` | `ask(write=)`、旧 `canEdit` 默认；每次派发前 `SetWrite`；写步/读步提示词；`room.write` 改到 `room_dir`；`room.diff()`；可写房间代理批准去掉「总是允许」；内置模式删写纪要；GUIDE.md 与 `docs/discussion-modes.md` |
| Q3 客户端 | `feat/i9r2-clients` | Web 与安卓：可写模式角标「可写（独立分支）」；产出胶囊打开节点绝对路径；从 worktree 发起讨论时带 `worktree_path`（Web）；讨论室头部能看出在哪个分支（已有就复用） |

主要文件：Q1 是 `server/node/session/{discussion_backend.go,session.go,manager.go,readonly_policy.go}`、`server/node/svc_files.go`；Q2 是 `server/node/session/discussion/` 下除 `presets.go` 之外的文件；Q3 是 `web/src/` 与 `android/`。Q1 不动 `discussion/` 包，Q2 不动 `session/` 包本身。

### 9.3 细节

- **Q1 建房**：`createDiscussion` 里，`req.worktree_path` 非空时用 `git.ResolveWorktree` 校验并把讨论室 `Session.worktree_path`/`worktree_branch` 设成它；否则 `ModeWritable(mode)` 时 `git.CreateWorktree(ctx, wsPath, "discussion/<id>", "")`，失败原样冒泡（非 git 工作区等）。成员 `CreateParticipant` 时把 `spec.WorktreePath` 作为子会话的 `worktree_path`；`ReadOnly = !spec.CanEdit && !spec.Writable`；可写房间成员初始模式取只读姿态。
- **Q1 SetWrite**：在成员会话 actor 里：`turnReadOnly = !write`，模式切到对应姿态（与当前相同就不动），走和 `UpdateSession` 改模式同一条路径（`conn.Apply`）。会话层只读策略的判定条件改为 `data.ReadOnly || turnReadOnly`。可写房间忽略建房页给成员单独选的模式（写在 GUIDE 里）。
- **Q1 Diff**：复用 `node/git` 里 Git 窗格分支对比用的逻辑（`GIT_DIFF_SCOPE_BRANCH`，含未提交和未跟踪），拼成一段 unified diff 文本，超过 256KB 截断并在末尾注明「（diff 过长，已截断）」。
- **Q2 派发**：可写房间里每个被问到的成员派发前都调 `SetWrite(p, write_p)`（读步也调，传 false）；出错按该成员初始化失败处理。只读房间不调。
- **Q2 提示词**：写步的规则段：「本步可以修改当前讨论分支（独立 worktree）里的文件并运行命令，其他成员会看到你的改动。」读步沿用只读规则段。
- **Q2 room.write**：`path` 相对 `room.dir`（也接受以 `room.dir` 开头的绝对路径），越界报错；第一次写时建目录；返回并登记绝对路径。dry-run（`WorkspaceDir` 为空）只登记不落盘。
- **Q2 代理批准**：可写房间的 `syncPendingPrompts` 生成代理 Prompt 时过滤 `PROMPT_OPTION_KIND_ALLOW_ALWAYS`。
- **Q3 角标**：`writable || roles.some(canEdit)` 显示「可写（独立分支）」，提示文字「讨论室会在独立分支 discussion/… 里改动，不影响当前分支」；否则「全员只读」。

### 9.4 测试（只写这些，加上因改动必须修改的现有测试）

- **Q1**：① 可写模式建房后讨论室和成员子会话都在 `discussion/<id>` worktree 里，成员不是 `read_only`；② 只读模式带 `worktree_path` 建房，房间和成员都在该 worktree；③ 非 git 工作区建可写房间报错；④ `SetWrite(false)` 后成员会话的编辑审批被自动拒绝、`SetWrite(true)` 后不再自动拒绝（用现有 mock 驱动）；⑤ `Diff` 能返回 worktree 里新增文件的内容；⑥ 删除讨论室后 `room_dir` 不存在。
- **Q2**：① 只读房间 `ask(write=True)` 报错；② 可写房间里写步对被问成员调 `SetWrite(true)`、随后的读步调 `SetWrite(false)`，旧 `canEdit` 角色默认 `true`；③ 写步与读步提示词各自的规则段；④ `room.write` 落在 `room_dir`（临时目录），`artifacts` 为绝对路径；⑤ `room.diff()` 在有 worktree 时返回 backend 的结果、没有时为 `""`；⑥ 可写房间代理批准没有「总是允许」；⑦ 内置模式 dry-run 没有 `artifacts`。
- **Q3**：Web 若新增判定函数，一个 vitest；安卓只要求编译通过。
