# 讨论室

> 🌐 [English](Discussion-Rooms.md) · **简体中文**

本文介绍 Trizano 的多智能体讨论室：它与普通委派的区别、底层架构与批准代理机制、五种内置模式、三层配置覆盖与 Starlark 脚本原语、CLI/MCP 入口以及 Web 端新建与编辑模式的完整工作流，适合想深度使用或定制多智能体协作的开发者与用户阅读。

## 什么是讨论室，与普通委派有何区别

讨论室是一种特殊的虚拟会话（`agent = "discussion"`），由节点内置的确定性主持引擎按 Starlark 脚本编排同一工作区内的多个智能体，围绕同一议题进行多轮结构化讨论并汇总结论。

与 [多智能体编排](Orchestration-zh.md) 中的普通委派相比，两者的核心差异在于**控制权归属与可见性治理**：

- **普通委派**：由父智能体（LLM）自己决定派谁、什么时候读取、怎么把 A 的结果转述给 B，流程灵活但受父模型上下文与提示词稳定性影响，且容易出现观点趋同或信息泄漏。
- **讨论室**：流程由确定性的 Starlark 脚本代码控制，引擎原生管理每个参与者的可见范围（`seen_entry_ids`，天然支持先独立盲答再增量交叉质询或暗信息揭晓）、预算上限（轮数、墙钟、费用）、代理审批与实时讨论树可视化，所有参与者默认处于只读保护之下。

## 底层架构

讨论室不进入智能体驱动 `factories` 或 `ListAgents`，而是在节点会话层直接构造一个实现 `driver.Conn`、`driver.Steerer` 与 `driver.WatchReceiver` 的虚拟连接（`server/node/session/discussion/conn.go`），复用统一的会话事件流、时间线与 watch 体系。

```mermaid
flowchart TB
    U["用户 / 父智能体"] -->|"SendMessage / Steer / AnswerPrompt"| R["讨论室会话 (agent=discussion)"]
    subgraph Engine["discussion.Conn (单一 owner loop)"]
        L["Conn.loop()"] <-->|"scriptReq / reply"| ST["Starlark 脚本协程 (run / finale)"]
        L --> G["讨论树布局 (layout.go)"]
    end
    R --- L
    L -->|"Send + Watch (discussion.Backend)"| P1["参与者子会话 p1 (默认 read_only)"]
    L -->|"Send + Watch"| P2["参与者子会话 p2 (默认 read_only)"]
    P1 -.->|"watch 回调 / needs_input"| WM["watchManager"]
    P2 -.->|"watch 回调 / needs_input"| WM
    WM -->|"DeliverWatch"| L
    L -.->|"代理 Prompt 冒泡"| R
```

### 主持逻辑与脚本执行

- **单一 owner 模型**：`Conn.loop()` 持有讨论室全部状态。每次 run 启动一个短命 Starlark goroutine 持有独立 `starlark.Thread`，脚本自身无直接 IO，所有原语通过 `scriptReq` 投递给 `loop()`：读状态、`stage`、`say`、`link`、`mark`、`read`、`write`、`diff` 立即返回；`ask` 与 `ask_user` 挂起等待整批收齐或用户作答。
- **派发与预算**：`ask` 通过 `discussion.Backend`（同节点直接调用 `session.Manager`）对每个目标参与者执行 `Send → Watch(armed_turn)`；派发前冻结可见发言快照，同批并行发言互不可见。每批结束后检查轮数、墙钟与费用预算；`run(room)` 正常返回、预算耗尽或收到 `/summarize` 时，引擎先取消 run 上下文与 `thread.Cancel` 并停止活跃发言者，再在新线程中执行 `finale(room)`（享有 `5 分钟`宽限期 `defaultSynthesisGrace`，期间不受常规预算打断）。
- **插话与定向 `@`**：运行中发送插话（`SEND_MODE_STEER`）会进入 `room.steers` 并在下一次 `ask` 送达；若已在 `finale`、单人定向或到达轮数上限，返回 `driver.ErrSteerQueue` 退回排队。`@` 单一参与者走直答模式（不跑脚本）；`@` 两人及以上则缩小 `room.participants` 为被提及者加主席。
- **讨论树（`DiscussionGraph`）与产出**：引擎按实际执行轨迹生成「议题 → 阶段 → 分组 → 发言 / `ask_user`」树，并由 `server/node/session/discussion/layout.go` 实时重算布局（固定 200×56 节点，含 `tree`、`reply`、`link`、`advance` 四类边），原地 upsert 到时间线开头供客户端渲染。常规 run 开始时会先用当前配置做一次 dry-run 得到全部计划阶段，进行中把未到的阶段以 `pending` 状态追加到树尾（卡片显示未到态、展开画布以虚线框渲染），run 结束后自动去掉。脚本经 `room.write` 写出的文件会以绝对路径登记在 `DiscussionGraph.artifacts`，讨论树卡片据此展示「产出」胶囊（客户端经 `ReadExternalFile` 只读预览）；主席总结（`SYNTHESIS`）发言卡还提供「存为计划」按钮一键存入项目知识计划。
- **讨论室私有目录**：每个讨论室分配节点数据目录下的私有目录 `<node-root>/discussions/<日期>-<会话 id>`（`DiscussionConfig.room_dir`，绝对路径，位于仓库外，不在建房时预先创建，首次写入时惰性创建，删除讨论室时一并删除），供脚本 `room.write` 落盘，不污染工作区与 Git 分支。

### 参与者子会话与批准代理

- **只读讨论与可写讨论**：每个参与者对应一条同节点的真实子会话。
  - **只读模式**（默认，五个内置模式均为只读）：参与者建为 `read_only = true` 子会话，直接在房间工作区当前检出里运行（能看到未提交改动）、不写仓库；`ResolveDiscussionMode()`（`server/node/session/policy.go`）优先选取真只读模式（Codex `read-only`、Pi `read-only`、OpenCode/Kimi/oh-my-pi/ZCode `plan`，以及 Grok Build 的 `plan`——底层走 `--permission-mode plan`，并由 ACP 驱动拒绝 `_x.ai/exit_plan_mode` 保持在计划模式内），否则选逐项询问模式（Claude `default` 并附加 `--disallowedTools Edit,Write,NotebookEdit`、Antigravity `default`），只读审批由节点按 `readonly_policy.go` 自动代答（见 [多智能体编排](Orchestration-zh.md)）。
  - **可写模式**：清单声明模式级 `writable: true`（或兼容旧的角色级 `canEdit: true`）时，建房自动在工作区仓库创建独立 Git worktree（分支 `discussion/<会话 id>`；非 Git 工作区直接报错），全员子会话均在该 worktree 中运行且不设 `read_only`；若建房请求指定了 `worktree_path`（如从 Web 端 Git 窗格 Worktrees 卡片点击「发起讨论」），则直接沿用该 worktree（只读模式同样适用）。讨论室**不自动提交**改动，用户可在 Git 窗格审阅、提交、合并或删除 worktree，不影响当前检出分支。
  - **按步放权与姿态切换**：可写房间中由脚本通过 `room.ask(..., write=True)` 决定哪一步、哪些成员可写（只读房间传 `write=True` 直接报错；旧 `canEdit` 角色未显式传 `write` 时默认可写）。每次 `ask` 派发前，引擎调用 `Backend.SetWrite` 切换成员姿态：写步切到接受编辑档（`ResolveDiscussionMode(agent, "", true)`），读步切回只读档（`ResolveDiscussionMode(agent, "", false)`）并开启会话层只读策略（内存态 `turnReadOnly`，每步重新设置）；可写房间会忽略建房页给成员单独选的模式。Claude、Codex、OpenCode、Antigravity 四种智能体均已实测在同一会话内即时切换生效，切回只读后不再写文件。
- **只读规则与拦截补发**：引擎在只读步骤的参与者 prompt 中直接列出可用的只读命令（来自 `shellro.Summary()`）。`server/internal/shellro/shellro.go` 将词内花括号当作普通字符，放行花括号展开（如 `a/{b,c}`）和 `${VAR}`（单独成词的命令组 `{ ... }` 仍拒绝）；`readonly_policy.go` 不再因 `BypassSandbox` 拒绝命令，通过 `shellro` 即放行。发生拦截时，时间线提示会附带命令/路径原文与拒绝理由；因为 ACP 和 Codex 协议本身没有拒绝理由字段、智能体收不到原因容易直接空回复结束，若参与者本轮存在拦截且回复为空（或未正常完成），引擎会保留其活跃状态并自动补发一次说明（列出被拒明细与只读规则，同时刷新用量基线避免重复计费）让其换用允许的方式重试，补发后仍无有效回复才记失败。
- **已知只读限制**：若只读参与者解析出的模式级别既不是 `READ_ONLY` 也不是 `ASK`（例如 Hermes Agent 在 `ask` 模式下终端命令仍不经询问直接执行，或部分自定义 ACP 智能体的模式级别未知），讨论室仍会照常创建子会话，同时在讨论室时间线上发出一条 `WARNING` 提示，提醒该智能体仍可能通过终端等方式修改文件。
- **批准冒泡与同步作废**：当参与者子会话触发需要人工介入的提问或（可写步骤的）工具批准时，`watchManager` 推送带 `pending_prompts` 的 `needs_input` 回调；讨论室在自身时间线生成一条代理 `Prompt`（ID 为 `proxy-<pid>-<itemId>`）。可写房间生成代理批准卡片时会自动去掉「总是允许」类选项（`PROMPT_OPTION_KIND_ALLOW_ALWAYS`），防止写步放行泄漏到后续只读步骤。用户在讨论室直接作答时，引擎通过 `Conn.Answer()` 转发回对应子会话；若用户在子会话里直接作答，讨论室收到清理回调后自动作废该代理卡片。
- **边界约束**：讨论室自身不写入 `usage_records`（避免与参与者子会话重复计费，仅实时聚合费用与 token 用于展示和预算）；支持通过 `ExtractTurns` 向普通编码会话做 handoff；明确拒绝 `ForkSession`、`RewindSession`、`PreviewEdit`、`EditMessage`、原生终端以及经 `UpdateSession` 修改 `model`/`mode`/`plan`/`options`；删除讨论室时清理其私有目录 `room_dir`，并默认归档而非硬删参与者子会话。

## 内置模式

五种内置模式通过 `go:embed` 打包在 `server/node/session/discussion/modes/`（清单 `discussion-modes.json` 加对应 `.star` 脚本），均使用同一套 Starlark 原语编写：

| 模式 ID | 名称 | 角色与人数约束 | 默认预算 | 流程说明 |
|---|---|---|---|---|
| `committee` | 圆桌会诊 | `member`（2–6） | 3 轮 / 1800 秒 | 全员先无可见上下文独立盲答，随后多轮增量交叉质询，直到无待处理插话且全员 `STATUS=PASS` 或 `STANCE` 收敛，最后由主席综合共识、分歧与建议。 |
| `oxford` | 正反辩论 | `pro`（1–2）、`con`（1–2）、`judge`（1，主席） | 3 轮 / 1800 秒 | 正反方先独立立论，再多轮交锋质询直至全员 `PASS`，最后由中立裁判依据完整交锋证据裁决。 |
| `review` | 方案评审 | `author`（1，主席）、`reviewer`（1–4） | 4 轮 / 1800 秒 | 主讲人先单独陈述方案，多位评审者并行独立盲审（互不可见），再由主讲人与评审者共同答辩复审至全员 `PASS` 或立场收敛，最后输出评审结论清单（全员只读）。 |
| `knockout` | 方案淘汰赛 | `contender`（2–8）、`judge`（1，主席） | 16 轮 / 3600 秒 | 选手两两分组对决（奇数轮空直接晋级），裁判逐场评出 `WINNER` 并标注 `winner`/`eliminated` 与 `advance` 晋级边；若裁判未给出有效胜者则调用 `ask_user` 请用户裁定，最后由裁判作冠军点评。 |
| `moderated` | 主持人点名 | `host`（1，主席）、`member`（2–6） | 12 轮 / 1800 秒 | 主持人每轮拆解焦点并在 `NEXT` 中点名下一位发言成员（缺失时自动选发言最少者），被点名成员增量回应，直到主持人给出 `DONE: true`（或连续点同一人），最后由主持人总结。 |

以上五种内置模式均为只读讨论，不向仓库或磁盘写入文件，仅在每轮结束后调用 `checkpoint(room)`（仅在开启「每轮结束后由我决定」时暂停，默认关闭行为不变）；结论留在时间线中，主席总结卡提供「存为计划」按钮以便留存到项目知识计划。

## 三层配置覆盖与 Starlark 脚本

讨论模式由「JSONC 清单 + Starlark 脚本」组成，每次列出模式或创建讨论室时从磁盘实时重读，实现在 `server/node/session/discussion/modes.go`。

### 三层优先级

同 `id` 按从低到高覆盖：**内置 < 用户级 < 仓库级**：

1. **内置**：二进制内嵌的 `server/node/session/discussion/modes/discussion-modes.json`。
2. **用户级**：`<node-root>/discussion-modes.json`（默认 `~/.trizano/node/discussion-modes.json`）。
3. **仓库级**：`<工作区>/.trizano/discussion-modes.json`（可提交进 Git 随项目共享）。

说明：清单采用 JSONC（允许注释与尾逗号，经 `hujson.Standardize` 标准化后由 `protojson` 严格校验，顶层仅允许 `$schema` 与 `modes`）；每个模式条目独立校验，单个模式出错只在该条目附上错误原文，不影响其他模式。模式支持可选字段 `"writable": true`（声明为可写模式，建房开独立 worktree `discussion/<id>` 并允许脚本经 `ask(..., write=True)` 按步放权；旧角色字段 `canEdit: true` 仍兼容，等同模式可写且该角色未传 `write` 时默认可写，新模式推荐统一用 `writable` + `ask(write=True)`）。创建讨论室时，清单元数据与脚本源码会冻结进 `DiscussionConfig.mode_snapshot`，后续修改脚本不影响已创建的房间。

### Starlark 脚本原语与内置辅助库

脚本方言开启 `while`、递归、`set` 与全局重赋值（无 `try/except`、`class` 和 f-string，请用 `"%s" % x`）。每个脚本必须定义顶层 `def run(room):`，可选定义 `def finale(room):`：

- **只读成员**：`room.topic`、`room.participants`、`room.chair`、`room.by_role(id)`、`room.entries`、`room.rounds`、`room.cost`、`room.elapsed`、`room.budget`（`max_rounds`、`max_wall_seconds`、`max_cost_usd`）、`room.steers`、`room.dir`（节点私有目录 `<node-root>/discussions/<日期>-<会话 id>`，绝对路径，仓库外，首次写入时创建）、`room.human`（是否开启人工关口，对应 `DiscussionConfig.human_checkpoints`）。其中 `Participant` 含 `id`/`name`/`role`/`agent`/`model`，`Entry` 含 `id`/`participant`/`stage`/`text`/`fields`（缺失字段为 `None`）。
- **阻塞动作**：
  - `room.ask(who, prompt, see="new", outputs={}, parallel=True, group="", write=False) -> list[Entry]`：`see` 支持 `"none"`、`"new"`（增量）、`"all"`、`list[Entry]` 或动态筛选函数 `fn(participant)`；`outputs` 声明末尾 `<!-- discussion-meta -->` 结构化字段（`"text"`、`"number"`、`"bool"` 或枚举列表），引擎自动容错解析；`write=True` 仅允许本步被问成员在讨论 worktree 分支改文件与运行命令，其余步骤自动切回只读（仅可写模式可用，只读房间报错；旧 `canEdit` 角色未传 `write` 时默认 `True`；多人写共享 worktree 通常建议 `parallel=False`）。
  - `room.ask_user(question, options=[], multi_select=False) -> struct(choice, choices, text)`：向讨论室发提问卡片等待用户选择或输入，等待期间暂停墙钟预算。`multi_select=True` 时支持勾选多项并同时输入自由文本：命中 `options` 的项放入 `choices`（`choice` 取第一项），其余自由文本拼入 `text`。
  - `room.read(path) -> str | None`：读取房间工作区内（有 worktree 时即该 worktree）的相对路径文件；不存在返回 `None`，超过 256KB 或越出工作区报错（dry-run 一律返回 `None`）。
  - `room.write(path, text) -> str`：写入节点私有目录 `room.dir` 内的文件（不在仓库内；`path` 相对 `room.dir`，也接受以 `room.dir` 开头的绝对路径，越界报错）；按需创建目录并覆盖写，返回绝对路径并去重登记到 `DiscussionGraph.artifacts`（客户端经 `ReadExternalFile` 只读预览，删讨论室时清理；dry-run 仅登记不落盘）。
  - `room.diff() -> str`：返回可写房间（或指定 worktree 房间）讨论分支相对基线的 unified diff（含未提交改动与未跟踪文件，超过 256KB 截断并注明）；无 worktree 的房间和 dry-run 返回 `""`。
  - `room.say(text)`：主持人在时间线发一条提示消息。
- **显示原语**：`room.stage(name)` 切换阶段；`room.link(a, b, label="", kind="link")` 添加交叉边（`kind` 支持 `"link"` 或 `"advance"`）；`room.mark(entry, state)` 标注 `"winner"` / `"eliminated"` / `"highlight"`。
- **内置函数与辅助库**：提供全局内置函数 `parse_mentions(text, participants) -> list[Participant]` 解析 `@名称` / `@id`。`load` 仅允许加载 `@trizano//discussion.star`，导出 `all_pass(entries)`、`converged(entries, key="STANCE")`、`majority(entries, key)`、`count(entries, key, value)`、`can_stop(room)` 与 `checkpoint(room, question="本轮结束，接下来？")`。`checkpoint` 在 `room.human` 为假时直接返回 `True`；为真时暂停询问用户选择「继续下一轮」「追问指定成员」（多选成员并输入问题）或「现在总结」（返回 `False`），也可直接输入问题追问全员或用 `@成员` 单独追问，追问后回到关口（跳过等同继续）。

最小清单与脚本示例（以仓库级 `.trizano/` 为例）：

```jsonc
// <工作区>/.trizano/discussion-modes.json
{
  "modes": [
    {
      "id": "quick-pair",
      "title": "双人互审",
      "description": "先独立分析，再互审一轮后由主席定稿。",
      "script": "modes/quick_pair.star",
      "roles": [
        { "id": "member", "label": "成员", "minCount": 2, "maxCount": 4, "prompt": "聚焦代码证据与风险。" }
      ],
      "defaults": { "maxRounds": 2, "maxWallSeconds": 900 }
    }
  ]
}
```

```python
# <工作区>/.trizano/modes/quick_pair.star
load("@trizano//discussion.star", "all_pass", "can_stop")

META = {"STANCE": "text", "STATUS": ["CONTINUE", "PASS"]}

def run(room):
    room.stage("盲答")
    room.ask(room.participants, "独立给出方案与关键风险。", see = "none", outputs = META)
    room.stage("互审")
    res = room.ask(room.participants, "针对他人方案给出反证或补充；无异议设 STATUS 为 PASS。", outputs = META)
    if can_stop(room) and all_pass(res):
        return

def finale(room):
    room.stage("定稿")
    room.ask(room.chair, "综合双方观点给出最终行动方案。", see = "all")
```

## CLI 与 MCP 入口

智能体或用户可通过 `trizano-h3 discuss`（`server/cmd/trizano-h3/orch_cli.go`）和内置 MCP 工具（`server/cmd/trizano-h3/mcp.go`）操控讨论室与调试自定义模式。

### 讨论室运行命令（会话内编排通道）

| CLI 子命令 | 对应 MCP 工具 | 关键参数与说明 |
|---|---|---|
| `discuss start` | `trizano_discuss_start` | `--preset <id>`（默认 `committee`）、`--topic`、`--title`、`--workspace`、可重复 `--participant agent[:model[:role[:name]]]` 或 `--participants-json`、`--max-rounds`、`--max-wall-seconds`、`--max-cost-usd`、`--chair`、`--watch`、`--note` |
| `discuss post <ref>` | `trizano_discuss_post` | `--text`（支持 `@参与者`）、`--steer`（运行中插话）、`--summarize`（立即停止后续轮次并进 `finale`）、`--watch`、`--note` |
| `discuss read <ref>` | `trizano_discuss_read` | 读取房间状态、参与者列表、结构化发言、主席总结与待回答提示 |
| `discuss stop <ref>` | `trizano_discuss_stop` | 中断当前运行中的讨论轮次 |

```bash
# 发起圆桌会诊并挂载 --watch，完成后自动唤醒父会话
"$TRIZANO_CLI" discuss start \
  --preset committee --title "缓存策略评估" \
  --participant claude::member:架构师 \
  --participant codex::member:性能评审 \
  --watch \
  --topic "评估是否用 SQLite WAL 替代当前内存缓存。"

# 中途插话、提前总结、读取结果
"$TRIZANO_CLI" discuss post sessions/<id> --steer --text "请一并考虑 Windows 文件锁差异。"
"$TRIZANO_CLI" discuss post sessions/<id> --summarize --watch
"$TRIZANO_CLI" discuss read sessions/<id>
```

### 模式调试工具：`trizano-h3 discuss modes`

`discuss modes` 在本地直接执行，**不需要会话 token**，可在普通终端或智能体会话中随时运行：

```bash
# 列出当前节点与当前工作区解析出的全部模式（含来源与错误）
trizano-h3 discuss modes [--root <node-root>]

# 打印内置的完整自定义模式编写指南（随二进制打包，按需读取不占日常技能上下文）
trizano-h3 discuss modes --guide

# 导出任意模式的清单条目与脚本源码，方便复制改造
trizano-h3 discuss modes --dump committee

# 静态校验用户级和当前工作区的清单与脚本（JSONC、字段、角色、Starlark resolve、def run；有错退出码非 0）
trizano-h3 discuss modes --check

# 用真实引擎配假参与者零 token 试跑，打印阶段轨迹、每人可见条目与 ASCII 讨论树
trizano-h3 discuss modes --dry-run my-mode --participants claude,codex,opencode --seed 42
```

## Web 端新建与编辑讨论模式

![讨论室配置页](../assets/shots/discussion.png)

Web 端把「发现与启动」放在新建会话页，把「编辑与实时验证」放在内置 IDE 中（目前仅编辑仓库级 `.trizano/`；已开房间因快照冻结不受修改影响）：

1. **建房页模式网格与卡片菜单**（`web/src/components/DiscussionSetup.tsx`）：
   - 切换至「讨论室」后经 `ListDiscussionModes` 加载全部模式，标出来源角标（`内置` / `用户` / `仓库` / 覆盖内置时的 `已自定义`）及模式读写标签（`全员只读` / `可写（独立分支）`），并经 `PreviewDiscussion`（400ms 防抖）展示流程示意树。在 Git 窗格的 Worktrees 卡片中也可点「发起讨论」，带着对应 `worktree_path` 跳转建房页并沿用该 worktree。
   - 建房页提供「每轮结束后由我决定」开关（写入 `DiscussionConfig.human_checkpoints` → `room.human`）：打开时自动将最多轮数调至上限并带入流程预览（预览树会显示人工关口节点），关闭时恢复模式默认值。
   - 点击每张有效卡片右上角「⋯」：内置模式提供「自定义此模式」（调用 `CreateDiscussionMode(override=true)` 在 `.trizano/` 生成同 ID 覆盖副本并跳到 IDE）与「基于此新建模式」；仓库模式提供「在 IDE 中编辑」「基于此新建模式」及「恢复默认」/「删除模式」（`DeleteDiscussionMode`）；用户级模式提供「复制到当前仓库以编辑」。
   - 损坏的仓库模式卡片会置灰显示错误原文，并提供「在 IDE 中修复」直接跳到出错的清单或脚本行。
2. **新建自定义模式弹窗**（`web/src/components/DiscussionModeCreateDialog.tsx`）：
   - 点击模式网格末尾的虚线卡片「新建自定义模式」弹出双标签页窗口：
     - **让智能体帮我写**：输入自然语言流程描述后点击「打开 IDE 开始编写」，自动把包含 `--guide`、`--check`、`--dry-run` 要求的任务预填进 IDE 对话草稿并跳转至 IDE。
     - **手动从模板创建**：选择「空白骨架」（内置 `modes/skeleton.star`）或任意有效模式作模板，填入名称与 ID 后点击「创建并在 IDE 中打开」，节点用 `hujson` Patch 追加清单（保留原有注释与格式）并写出 `.trizano/modes/<id>.star`，随后在 IDE 中打开。
3. **IDE 模式预览条**（`web/src/components/ide/DiscussionModePreviewBar.tsx`）：
   - 在 IDE 打开 `.trizano/discussion-modes.json` 或其引用的 `.star` 文件时自动出现，打开及每次保存后重跑 `ListDiscussionModes` 与 `PreviewDiscussion`，展示阶段链路、「重新试跑」「查看流程图」「去建房试用 ↗」按钮，出错时标红并支持点击文件名与行号直接跳行。
