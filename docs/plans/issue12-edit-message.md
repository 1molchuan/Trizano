# Issue #12 消息编辑与撤回：实现计划（定稿 2026-12-06，经 agy 两轮评审）

Issue #12「关于信息撤回」：发出去的消息没法撤回、修改，参考 Cursor。本计划经 Antigravity 三轮评审，并用真实 Claude Code 2.1.321 实测了截断。

## 0. 结论一页

- 每轮第一条消息上一个**编辑**按钮：点了把这条消息的文字和附件放回**底部输入框**，在那里改（模型、模式照常可选），按发送才清掉这条及之后的对话并按需回退文件。清空文字再发送 = 纯撤回。
- **对话截断用各智能体的原生办法**：Codex `thread/revert`；Claude `--resume <sid> --resume-session-at <锚点>`（已实测）；ACP（agy、opencode、copilot）没有原生截断：退到第一条之前是无损重开，退到中间则开新会话并用前面的对话记录重建，**弹窗里明说**。
- **文件回退由节点统一做**，不用 Claude 的 `rewind_files`：每轮开始、结束各拍一次快照（复用「待审阅」的快照表示和 blob 存储），回退时**只恢复被丢掉的那几轮改过的文件**，轮与轮之间你自己改的、同目录别的会话改的不碰。shell 命令改的也能退。
- 轮次页脚现有的「回滚」按钮去掉；`RewindSession` 标废弃并改成转调新逻辑。
- Web（含桌面端）和安卓都做。

## 1. 交互

### 1.1 入口
- 每轮**第一条**用户消息右上角（悬停出现，和现有复制按钮并排）只有一个**编辑**按钮（不点气泡文字本身，免得和选字、链接、图片冲突）。插话进同一轮的后续消息、委派回调自动续跑的轮（`watch_callbacks` 非空）、讨论室都不给入口。
  - 理由：Codex 只能按轮截断，文件快照也只在轮首、轮尾拍，轮内部没有可退的边界。
- 运行中也能点；按发送确认后节点先停掉当前这一轮再执行。
- 安卓：长按第一条用户消息 → 编辑 / 复制。

### 1.2 在底部输入框里编辑（仓主 2026-12-06 定，细节经 agy 第二轮补）
- **点编辑**：这条消息的文字和附件填进底部输入框（附件直接用原来的 attachment id，不重新上传；Web 照排队消息取回的写法 `Composer.tsx` 约 965 行），输入框上方出现「正在编辑第 N 轮的消息 · 取消」；时间线里这条之后的内容变淡（运行中新流出来的也一起变淡），提示发送后会被清掉。
- **此时什么都还没截断**。只有从普通状态进入编辑态时，才把当时输入框里的文字和附件存进编辑态的 `saved`；编辑态里再点别的消息的编辑，只换目标消息和输入框内容，`saved` 不动。
- **取消**（按钮或 Esc；编辑态下 Esc 优先退出编辑，不去停止运行中的轮次）：输入框恢复成 `saved`。
- **发送成功**：退出编辑态，输入框恢复成 `saved`（你点编辑前没写完的草稿回来）。确认弹窗里点了取消、或 `EditMessage` 报错：**留在编辑态，保留改过的内容**。
- **清空文字和附件 = 纯撤回**：主按钮明确显示「撤回」（编辑态下不变成「停止」，也不禁用）。纯撤回**总是轻确认一次**（「撤回这条消息？」），防止全选删除后手滑回车。
- **编辑态放哪**：Web 放进 `state/drafts.ts` 的 `Draft`（加 `edit?: { item, turnIndex, savedText, savedAttachments }`），不另建 store，切会话、刷新本标签页都还在；不用 `stashPrompt`（它只存文字、全局共享）。安卓把输入框的文字、附件和编辑态从 `Composer` 提升到 `SessionScreen`（或 `Store` 的内存表），结构和 Web 对齐；取回的已有附件按 hub + 节点 + attachment id 加载缩略图。目标消息从时间线里消失了（被另一端截断）→ 退出编辑态并恢复 `saved`。
- **和输入框其他功能的关系**：
  - 编辑态走独立的发送路径，不复用给提问卡用的 `onSubmit`（它会禁用附件和暂存箱）。
  - 隐藏「插话」按钮、禁用 `Alt+Enter`（安卓禁用长按插话），禁用排队列表里的「编辑」；隐藏未决提问卡，取消编辑后恢复。
  - 划词批注、网页批注：编辑态发送时不拼进去、也不清掉，也不影响「清空即撤回」的判断。
  - 模型、思考力度、模式、`/` 技能、`@` 引用、知识置顶照常可用（模型这些本来就是会话设置，随新一轮生效）。

### 1.4 确认弹窗：有事才弹
不做 Cursor 的「不再询问」，改成**没什么要决定、要提醒的就不弹**：

| 情况 | 弹窗 |
|---|---|
| 改字重发，且只丢最后一轮、没有文件要退、对话能原生截断或无损重开、不在运行 | **不弹，直接执行**（截图里「发了 1、停了」再改了重发就是这种） |
| 纯撤回（清空后发送） | 总是轻确认「撤回这条消息？」，再叠加下面各行的提示 |
| 有文件要退，且快照可用 | 列出将回退的文件（+/− 行数），按钮「取消 / 不回退文件 / 回退文件（默认）」 |
| 会丢多轮（但没有文件要退） | 「将清掉之后的 N 轮对话」+「取消 / 确定」 |
| 正在运行 | 加一行「会先停止当前这一轮」 |
| 快照不可用（非 git 且太大、升级前的旧轮次、快照对应的 commit 已被 gc 清掉） | 说明原因，只给「取消 / 仅截断对话」 |
| ACP 退到中间某轮 | 加一行「<智能体> 不支持原生截断，会开新会话并用前 N 轮记录重建上下文」 |
| 会清空排队消息 | 加一行「排队中的 N 条消息也会清掉」 |

理由（agy 的意见）：「不再询问」一旦勾上，碰到快照不可用、需要重建这类情况，要么静默跳过（违反不静默降级），要么加一堆例外。

### 1.5 去掉的东西
- `TurnFold.tsx` 页脚的「回滚」按钮和 `SessionView.handleRewind`。「分叉」「交接」保留。
- 截断后不再往时间线里插「已回滚至第 N 轮」的通知条目，界面上用 toast 提示，时间线保持干净（和 Cursor 一样）。

### 1.6 停止即撤回（仓主 2026-12-06 补充，经 agy 第三轮评审）
仓主原话：「如果发出去，然后模型只做思考，也就是这个时候模型的输入只有我的 prompt，没有 read 没有做其他事情的时候，按下暂停键，就是直接回撤到文本框下面。」

- **条件（节点按这一轮实际条目判断）**：恰好一条用户消息（不是委派回调、不在讨论室），其余只能是：任意条 `Reasoning`（0 条也算，刚发出就停）、空白的 `AssistantText`（Claude 开始回复前会先发一条空串）、`Notice`、`TurnEnd`。出现工具调用（含子代理）、非空回复正文、审批提问、本轮步骤、第二条用户消息（插话）→ 不撤回。
- **而且只在能真撤干净时撤**：这一轮的截断方式是 RESET 或 NATIVE 才撤；是 REBUILD 就正常停止。实际效果：Claude、Codex 任何一轮都行（Claude 第 2 轮起要找得到锚点，prompt 还没落盘就正常停止）；ACP 只有第一轮。
  - 依据（agy 实测 agy 1.5.25）：被 `session/cancel` 掉的那一轮，用户消息和半截思考都留在 agy 的原生会话里，下一轮问它还答得出来。所以 ACP 中途「撤回」只是界面上没了，智能体还记着；加一句「请忽略上一条」也是假撤回，不做。
  - 规则按截断能力判断，不写死智能体名字；将来哪家 ACP 探测出原生截断，就自动可用。
- **满足**：整轮撤掉（消息和思考从时间线消失，不留「你在 N 秒后停止了」），文字和附件回到底部输入框，**不弹窗**。没有工具调用，就不会有文件改动。输入框里已经打了字的：撤回的文字拼在前面、换行隔开，附件放前面（照排队消息取回输入框的现成写法），不进编辑态。
- **不满足**：和现在一样正常停止。
- **契约**：`InterruptRequest` 加 `bool withdraw_if_only_thinking`；`InterruptResponse` 加 `UserMessage withdrawn_message`（非空即已撤回）。直接返回原文，是因为删条目的事件往往比响应先到，客户端到时候在时间线里已经找不到原文了。
- **节点**：带标志的第一次停止复用 `pendingEdit` 的两段式，等这一轮结束、在 `turnEnded` 时判断，满足就走纯撤回的截断路径（不回退文件、不动排队消息，第一轮撤回同样走 §6 的标题重置）。不带标志的停止、二次停止都立刻返回；二次停止强制结束后，第一次停止随 `turnEnded` 正常返回。
- **谁带标志**：Web `Composer.tsx` 的 `onStop`（停止按钮和 Esc 共用，主会话和子会话浮层都走这里）、侧栏对话 `SideChatPane.tsx` 的停止、安卓 `SessionScreen.kt` 的 `onStop`。不带：`SubagentCard` 悬停停后台子会话、编排 CLI 的 `thread cancel` / `discuss stop`、`trizano-h3 admin`、讨论室后端。
- 等待期间**停止按钮不能变灰**，否则二次停止按不出来；可加提示「正在停止… 再按一次强制结束」。

## 2. 契约（`proto/trizano/node/v1/session.proto`）

按 agy 的草案，小改：

```protobuf
import "trizano/node/v1/review.proto";   // 复用 ReviewFile；review.proto 只依赖 item.proto，无环

// SessionService
  rpc RewindSession(RewindSessionRequest) returns (RewindSessionResponse) { option deprecated = true; }
  // Read-only: what editing or withdrawing a user message would do.
  rpc PreviewEdit(PreviewEditRequest) returns (PreviewEditResponse);
  // Drops the turn of `item` and every later one, optionally restores the files
  // those turns changed, then sends text/attachments as a new turn when given.
  rpc EditMessage(EditMessageRequest) returns (EditMessageResponse);

message PreviewEditRequest { string session = 1; string item = 2; }
message PreviewEditResponse {
  int32 dropped_turns = 1;
  int32 queued_messages = 2;
  bool running = 3;
  ConversationTruncation truncation = 4;
  CheckpointAvailability files_availability = 5;
  string files_unavailable_reason = 6;
  repeated ReviewFile files = 7;          // 真要改写的文件（磁盘已等于目标的不列）
}
enum ConversationTruncation { …_UNSPECIFIED = 0; …_RESET = 1; …_NATIVE = 2; …_REBUILD = 3; }
enum CheckpointAvailability { …_UNSPECIFIED = 0; …_AVAILABLE = 1; …_TOO_LARGE = 2; …_UNAVAILABLE = 3; }

message EditMessageRequest {
  string session = 1;
  string item = 2;                         // 某轮第一条非回调用户消息
  string text = 3;                         // text 与 attachments 都空 = 撤回
  repeated string attachments = 4;
  bool restore_files = 5;
}
message EditMessageResponse { Session session = 1; int32 dropped_turns = 2; int64 turn_seq = 3; }

// 停止即撤回（§1.6）
message InterruptRequest { string session = 1; bool withdraw_if_only_thinking = 2; }
message InterruptResponse { UserMessage withdrawn_message = 1; }   // 非空 = 已撤回
```

- 入口校验一次：`item` 不是某轮第一条非回调用户消息 → `INVALID_ARGUMENT`；`restore_files` 为真但快照不可用 → `FAILED_PRECONDITION`；讨论室 → `FAILED_PRECONDITION`。
- 截断方式放在预览里按「这个会话 + 这条消息」动态给，不放进 Agent 探测结果：同一个 ACP 智能体，退到第 0 轮是 RESET，退到中间才是 REBUILD；Claude 升级前的旧轮次找不到锚点，也是 REBUILD（预览里写明原因）。

## 3. 节点：`EditMessage` 的执行流程

全部在会话 actor 里，分两段，避免死锁（agy 指出：在 `do` 里同步等中断结束，run 循环就收不到驱动事件了）：

1. 进 `do`：校验、解析附件。会话空闲 → 直接执行第 2 段。正在运行 → 记下 `s.pendingEdit`（已经有一个就返回 `FAILED_PRECONDITION`），清掉 `pendingSteer`，调 `conn.Interrupt()`，立刻退出 `do`。调用方在 `do` 外面用请求的 ctx 等 `pendingEdit.done`。调用方断开不影响，编辑照样在节点上完成，结果走事件同步。
2. 在 `turnEnded` 收尾（拍完轮尾快照）之后、处理排队消息 / `pendingSteer` / 标题之前，看到 `pendingEdit` 就执行：截断对话 → 按需回退文件 → 清理联动状态（§6）→ 有内容就 `beginTurn` 开新一轮 → 写回 `done`。

- 不加「中断 10 秒超时就强杀进程」的定时器。改为**通用的二次停止**：已经在中断中（`s.interrupting`）再收到 `Interrupt`，就 `closeConn` 强制结束智能体进程。进程退出照常走 `turnEnded`，等着的编辑接着执行完。这也顺带解决了今天中断卡住后会话就卡死的问题。

## 4. 对话截断（按驱动）

截断完成后**一律关掉智能体进程**（`closeConn`），下次发消息再按 native handle 拉起。这样后台任务统一由 `endTasks` 收掉，各驱动走同一条路。

- **Codex**：进程不在（闲置被回收、节点重启过）时先拉起并等握手完成，再 `thread/revert`（沿用现有 `Rollback` 数轮的办法），失败就报错，不退回重建。之后照样 `closeConn`，用量基线随进程重建，不用单独清。
- **Claude**（Claude Code 2.1.321 实测：输入的 user 消息带 `uuid` 会被原样采用；下一轮 prompt 的 `parentUuid` 是上一轮末尾的 `stop_hook_summary`，它不出现在 stream-json 输出里，只能读 transcript；`--resume <sid> --resume-session-at <锚点>` 在同一个 transcript 里原地分叉，会话 id 不变；之后普通 `--resume` 沿新分支走；`--resume-drops-turn` 一次只允许丢一轮）：
  - `driver.Input` 加 `ID`（用户消息条目 id，所有发消息的路径都要带上）。Claude 驱动发消息时带 `"uuid"`（`omitempty`），取值是由条目 id 用 UUIDv5 推出的 UUID（条目 id 本身不是 UUID 格式）。
  - 截断时找 transcript：照 `discover.go` 的做法遍历 `~/.claude/projects/*/<sid>.jsonl`，不自己拼 cwd 编码；找第一条被丢 prompt 的 `parentUuid` 当锚点。驱动接口 `ResumePoint(cwd, handle, id) (anchor string, ok bool, err error)`：`ok=false` 是找不到（升级前的消息），读盘或解析出错是 `err`，两者分开。
  - 锚点**存进 `sessions` 表的 `resume_at` 列**（和 `fork_from` 同构）：纯撤回后进程已关、新消息还没发时节点重启，也不会丢；下次拉起用 `--resume <sid> --resume-session-at <锚点>`，`Send` 成功后清空。会话 id 不变，之后普通 `--resume` 沿新分支走。
  - **不用 `--resume-drops-turn`**：它只允许丢一轮，轮里带过插话、任务通知也会拒绝，容易误报失败。
  - 找不到锚点（这功能上线前发的消息）→ 预览给 REBUILD 并写明原因。
- **ACP**：退到第 0 轮 → 关进程、清空 handle，下次 `session/new`，无损（不调 `session/delete`，留一条原生空记录无害，ACP 驱动因此不用改）。退到中间 → 同样换新会话，留下的轮次用 `BuildHandoff` 拼成 `pending_context`（允许打包被中断的轮次，不吞错误）。
  - agy 逐个查过：agy 1.5.25（只有从最新处 fork）、opencode 2.0.20（`/undo` 只在它私有的 HTTP API 里，ACP 没暴露）、copilot `--acp`（`/rewind` 只在 TUI 里）都没有可用的原生截断。将来谁的 `initialize` 探测出原生截断能力，就切成 NATIVE。
- 退到第 0 轮对所有驱动都是 RESET：直接开新会话。

## 5. 文件检查点（`server/node/review`）

- **表示法复用审阅基线**：`{mode, commit, overrides}` + `<root>/review/blobs/`。不用影子 git 仓库（多一套存储），不用 `git write-tree`（会往用户的 `.git/objects` 写松散对象，`git gc` 一跑快照就没了）。读 git 只用只读命令。
- **什么时候拍**：每轮开始（现在 `OnTurnStart` 的位置）和结束各拍一次，按会话的实际工作目录拍。**包括 worktree 会话**（现在的 `reviewTarget()` 会跳过 worktree，检查点不能跳过）。
- **接口**（P0 定）：`Checkpoint(ctx, workspace, dir, sessionID, turn, end)`、`PreviewRestore(ctx, dir, sessionID, turns)`、`RestoreTurns(ctx, workspace, dir, sessionID, turns)`、`DropCheckpoints(sessionID, turns)`。`turns` 按时间升序，`turns[0]` 是第一条被丢的轮，恢复目标是它的开始快照。普通工作区传 `s.data.Workspace`；worktree 传空串，目录 actor 见空串就不发 `ReviewChanged`，天然不影响主工作区的审阅（节点重启后第一次碰这个目录就是回退时，也能正确发事件）。
- **回退哪些文件**：被丢的每一轮「开始快照 vs 结束快照」的差异路径取并集，恢复成第一条被丢轮开始时的内容，当时不存在的删掉。
  - 某轮没有结束快照（正在运行、节点重启时被中断）→ 用当前磁盘代替（节点重启不补拍：被重启打断的轮次很少，代价是从重启到回退之间你改过的文件也会算进这一轮的改动，出现在回退清单里）。
  - 轮内 commit 变了（智能体自己 commit、切了分支）→ 用 `git diff --name-only` 补上两个 commit 之间的路径。只改工作树里的文件，不动 HEAD 和 index（和 `RejectFiles` 一致）。
  - 磁盘已经等于目标内容的路径过滤掉；剩下的连同行数放进预览，你后来自己也改过的文件，在弹窗里看得到会被改掉多少。
  - 快照里的 commit 已被 gc 清掉 → `UNAVAILABLE`，不吞错误。
  - 回退后让目录 actor 重新比对一次，「待审阅」跟着更新。
- **开销**（agy 查出的两个隐患，一起修）：
  - 未跟踪文件现在整文件读进内存算哈希。检查点给单文件设 **10 MiB 上限**，超过的不进快照（和 .gitignore 一样算作快照范围之外，写进文档）。
  - 非 git 目录的 `walkSnapshot` 把整目录读进内存。改成边读边算哈希、边存 blob，内存只占单个文件。
- **blob 回收**：仿 `attachments.Sweep` 做标记清除。引用集合 = `review_overrides` ∪ 检查点 overrides 里的 blob；删掉不在集合里、且修改时间超过 10 分钟的 blob。`blobStore.put` 碰到已存在的 blob 时刷新它的 mtime，防止误删刚拍还没写进库的快照。节点启动时跑一次，之后每 6 小时一次。删会话、截掉轮次时删对应的检查点行。

## 6. 联动处理清单（agy 逐项对过代码）

| 项目 | 处理 |
|---|---|
| 多端同步 | **现有 bug**：Web `state/timeline.ts` 和安卓 `state/Timeline.kt` 只加载了最近几轮（`earlier > 0`）时，收到带 `remove` 的事件不会修正「更早的 N 轮」。修法：这种情况直接当断档（`"gap"` / `Step.Gap`），走现有的重拉逻辑 |
| 知识置顶 | 截断后把 `pinnedState` 退回到保留轮次里最后一次注入的状态（退到第 0 轮就清零）并持久化，否则重发时会漏注入笔记 |
| 交接会话 | 退到第 0 轮时，用 `Session.handoff.preview` 恢复 `pending_context`（第一条消息发出后它已被清空） |
| 委派子会话 | 子会话不删、不停；被丢轮次里发起的委派，取消对应的本机 watch，避免子会话结束后又把父会话叫醒 |
| `turn_seq` | 继续单调递增，不回退 |
| 排队消息、`pendingSteer` | 清空，数量写进预览 |
| 用量 | `usage_records` 不删（钱已经花了）；`Session.context` 清掉当前上下文窗口占用，累计花费保留 |
| 标题 | 退到第 0 轮且标题没被手动改过时：取消正在生成的标题，撤回则恢复「新会话」，重发则按新的第一轮重新生成 |
| 附件 | 不删附件和会话的关联，撤回后填回输入框的附件还能发 |
| 讨论室 | 继续拒绝 |

## 7. 顺手清理

- `fork_rewind.go` 里 `Rewind` 的 `_ =` 吞错误、「原生失败就退回文字重建」的静默降级，随新实现一起删。`RewindSession` 改成：把 `to_turn` 换算成第 `to_turn + 1` 轮的第一条消息，转调同一套截断逻辑，`restore_files = false`。

## 8. 分包（基础分支 `feat/issue12-edit-message`）

**P0 基础（我来做，先提交）**：
- proto 按 §2，`make gen`，过 buf lint 和 FILE 级 breaking。
- store：新表 `turn_checkpoints(session_id, turn, phase, dir, mode, commit_sha)`、`turn_checkpoint_overrides(session_id, turn, phase, path, present, blob_sha)`（列名和现有表一样用 `session_id`），增删查、`ReferencedReviewBlobs()`；`DropCheckpoints` 和 `DeleteSession` 在同一事务里删两张表；`sessions` 表加 `resume_at` 列和 `PutResumeAt`。
- driver：`Input.ID`、`Spec.ResumeAt`、`Truncator.ResumePoint(cwd, handle, id) (string, bool, error)`。
- review：§5 的四个方法，签名加空实现；session 包的 `Reviewer` 接口跟上。
- `svc_session.go` 的 `PreviewEdit` / `EditMessage` 和会话层方法先放返回 `Unimplemented` 的桩；`Session.Interrupt` 改成 `Interrupt(ctx, withdrawIfOnlyThinking bool) (*nodev1.UserMessage, error)`，现有调用点传 `false`。
- 计划书放进 `docs/plans/issue12-edit-message.md`。

并行 4 包（都基于 P0，agy，`--watch`；原「驱动」包并进会话核心）：

| 包 | 范围 | 验收测试（只列必要的） |
|---|---|---|
| **P1 检查点** | `server/node/review/**`、节点启动和定时回收 | ① git 目录多轮改动、轮间外部又改了另一个文件：只退被丢轮改过的文件（含删掉新建的），外部文件不动，并发出 `ReviewChanged` ② 非 git 目录回退；超限返回 `TOO_LARGE`；commit 被清掉返回 `UNAVAILABLE` ③ worktree 会话回退，不影响主工作区的审阅 ④ 回收删孤儿 blob，保留仍被引用的 |
| **P2 驱动与会话核心** | `server/node/driver/{claude,codex}/**`、`server/node/session/**`、`svc_session.go`、`hub/testdata/fake{claude,codex}` | ① 运行中编辑（同时有排队消息和插话）：不死锁、中断后不抢跑、正确开新轮或只撤回；二次停止强制结束后编辑照常完成 ② RESET / NATIVE / REBUILD 三种截断的选择与预览；Claude 发消息带确定性 uuid、按锚点用 `--resume-session-at` 拉起；Codex 进程不在时先拉起再 revert，失败报错 ③ Claude 纯撤回 → 模拟节点重启（重载 store）→ 发新消息仍带 `--resume-session-at` ④ §6 的联动：置顶重新注入、交接恢复、watch 取消、用量保留、标题重置、讨论室拒绝 ⑤ 停止即撤回：只有思考（含 0 条、空白正文、Notice）且 RESET/NATIVE → 撤回并返回 `withdrawn_message`、排队消息不动；有工具调用 / 非空正文 / 插话 / ACP 第 2 轮起 → 正常停止；不带标志不撤回 |
| **P3 Web** | `web/**` | ① `earlier > 0` 收到带 remove 的事件返回 `"gap"` ② 入口只出现在每轮第一条用户消息上；编辑态进入、取消恢复草稿、发送失败留在编辑态、清空即撤回（轻确认）；弹窗覆盖 §1.4 各种情况；停止（按钮、Esc、侧栏）带标志，收到 `withdrawnMessage` 拼回输入框（已有输入在后），等待期间可二次停止 ③ `tsc` 和 vitest 通过，浏览器实测编辑重发、取消、撤回、两个标签页同步 |
| **P4 安卓** | `android/**` | ① `Timeline` 单测：`earlier > 0` 收到 remove 返回 `Step.Gap` ② 单测和 APK 编译通过，模拟器实测长按编辑、底部输入框编辑态、取消、清空即撤回、只思考时停止回到输入框 |

**合流后我来补**：经 hub 的端到端测试（假 CLI：编辑重发、只撤回、带文件回退），全量 `make test`；用真实 Claude、Codex、agy 各实测一次；更新 `docs/tech-route.md`（§5.4 的「fork 与 rewind」）和 wiki。照惯例不合 main、不 push，等你决定。

## 9. 拍板记录

2026-12-06 仓主：
- ACP 退到中间某轮：开新会话用对话记录重建，弹窗里明说（按推荐）。
- 弹窗「有事才弹」，不做「不再询问」（按推荐）。
- 安卓同轮做（按推荐）。
- 编辑方式改为：**去掉现有回滚按钮；消息上的编辑入口保留；文件询问不变；不做就地编辑，点编辑后消息回到底部输入框再改**（原第 3 点「就地编辑框放不放模型选择」因此取消）。我补充：按发送才截断、取消恢复草稿；清空再发送即纯撤回，不另设撤回按钮。
- Antigravity 第二轮评审全部采纳，唯一改动：它提的「编辑等待中再按停止就取消编辑并关进程」改成通用的「二次停止强制结束进程」，编辑照常完成（§3）。
- 2026-12-06 仓主认可定稿（含二次停止强制结束），补充「停止即撤回」（§1.6）。Antigravity 第三轮评审实测 agy 取消后的轮次仍留在原生上下文，定为：只在截断方式是 RESET/NATIVE 时撤回，REBUILD 正常停止。
