# 自定义讨论模式 P1b / P1c：实施计划

> 设计见 [discussion-modes.md](discussion-modes.md)（下称「方案」）§5.3、§7、§8，P1a 的落地情况见 [discussion-modes-p1a.md](discussion-modes-p1a.md)。本文只讲 P1b（讨论树）和 P1c（新的内置玩法）怎么做。工作规则与 P1a 完全相同（不写防御性代码；只写本文列出的测试；worktree 里不跑任何 pnpm；Go 检查手动全量跑；提交用英文 Conventional Commits；不推送、不合并到 main）。

## 1. 要定下来的界面形态

- **讨论树长什么样**：从左往右的树。最左列是本次 run 的议题，第二列依次是每次 `stage`（同名阶段再次进入算新节点，标「第 n 次」），第三列是分组，第四列是发言。叶子按时间从上往下排，所以讨论越长树越高，宽度却固定在三到四列，在手机上上下滑就能看完。
  - 分组只在需要时出现：`ask(..., group="A vs B")` 显式给了名字，或者同一阶段里有多次 `ask`。只有一次 `ask` 且没给名字时，发言直接挂在阶段下面，不多一层。同一次阶段访问里，同名的分组归到同一个分组节点下（淘汰赛每场对决的选手 `ask` 和裁判 `ask` 共用一个分组）。
  - 脚本没调 `stage` 就 `ask` 或 `ask_user` 时，自动补一个默认阶段节点。
  - `ask_user` 是挂在阶段下的一个节点：标题是问题，副标题是回答；等待中为 `active`，回答后为 `done`，被取消为 `failed`。
  - 正在发言的人先占一个 `active` 节点，发言落地后变成 `done` 并带上 `entry_id`；失败的变成 `failed`。
  - 交叉边分三种：`reply`（由 `@` 推断，虚线）、`link`（`room.link`）、`advance`（`room.link(..., kind="advance")`，锦标赛晋级，实线高亮）。交叉边大多连接同一列上下两个节点，客户端一律画成从两个节点右侧向外凸的弧线（纵向跨度越大，外凸越多），不能穿过中间的节点框。布局在有交叉边时给 `width` 右侧留出弧线的空间。
  - `room.mark(entry, state)` 改的是该发言节点的 `state`（`winner` / `eliminated` / `highlight`）。
- **时间线里的卡片**：每个 run 开头一张「讨论树」卡片，只有两种状态：
  - 收起：一行阶段胶囊（当前阶段高亮，阶段多时这一行可横向滚动），加上「N 个阶段 · M 条发言」，右侧一个「查看讨论树」按钮。
  - 展开：在弹窗里画完整的树，宽屏是大弹窗，手机全屏。支持拖动平移、滚轮或双指缩放，初始状态适配宽度。点发言节点：关掉弹窗并滚到时间线里对应的条目。点节点上的「子会话」：跳到该参与者的子会话。
  - 不做时间线内嵌的缩略图预览。小尺寸下字看不清，还和时间线滚动抢手势。

## 2. 契约（`item.proto`，只加不删）

```protobuf
message Item {
  oneof body {
    // ...
    DiscussionGraph discussion_graph = 20;   // one per run, upserted in place
  }
}

message DiscussionGraph {
  string run_id = 1;
  repeated string stages = 2;      // stage visit titles in order, for the collapsed card
  int32 active_stage = 3;          // index into stages; -1 before the first stage and once the run ended
  int32 entry_count = 4;
  float width = 5;
  float height = 6;
  repeated GraphNode nodes = 7;
  repeated GraphEdge edges = 8;
}

message GraphNode {
  string id = 1;
  string kind = 2;        // "topic" | "stage" | "group" | "entry" | "ask_user"
  string title = 3;
  string subtitle = 4;
  string state = 5;       // "active" | "done" | "failed" | "winner" | "eliminated" | "highlight"
  string agent = 6;       // brand icon for entry nodes
  string item_id = 7;     // tap: scroll to this timeline item (entry or ask_user prompt)
  string session = 8;     // tap: open the participant child session
  float x = 9;
  float y = 10;
  float w = 11;
  float h = 12;
}

message GraphEdge {
  string from = 1;
  string to = 2;
  string label = 3;
  string kind = 4;        // "tree" | "reply" | "link" | "advance"
}
```

## 3. Q1 节点端：轨迹、三个显示原语、布局（agy，主 worktree）

- **原语**：`room.ask` 加 `group=""` 参数；新增 `room.link(a, b, label="", kind="link")` 和 `room.mark(entry, state)`。参数校验只在 `script.go` 的入口做。
- **轨迹**：在 `Conn` 里维护本次 run 的树（只由 loop 修改），并在以下时机整体重算布局，然后 `Upsert` 同一个 `discussion_graph` item（id 用 `dgraph-<run id>`）：
  - 初始图在 `prepareParticipants` 成功后才发，避免全员初始化失败时留下一张空卡片。`@` 单人定向（`singleDirect`）不发讨论树。
  - 之后的时机：`stage`、每批派发（一批里的 `active` 节点全部建好后，在循环外只发一次，和 `emitProgress` 一样）、每条发言落地或失败、`ask_user` 发出与回答、`link`、`mark`、run 结束。
  - `cancelActiveSpeakers`（`/summarize`、墙钟超时转 `finale`、中断）当场把被中断的 `active` 节点改成 `failed` 并重发图，不要等到 `finishRun`。run 结束时 `active_stage` 置为 -1。
  - 节点重启后旧图里残留的 `active` 节点不管（旧 run 已标为中断）。
- **`reply` 推断**：派发时把每个发言者的可见条目记在 `activeSpeaker` 上（`dispatchSpeakerBatch` 里算出的 `visible` 现在算完就丢了）。发言落地时，用 `mention.go` 找出被 `@` 的参与者 X（跳过 `@` 自己），连到 X 在本条发言可见范围内最近的一条。没有 `@` 就不连。
- **布局**：新文件 `discussion/layout.go`。纯函数：树结构进，带坐标的 `DiscussionGraph` 出。从左往右分列，固定方框尺寸（建议 200×56，列间距 56，行间距 12），父节点纵向居中于子节点，结果确定（同输入同输出）。交叉边不参与布局。
- **dry-run**：`--dry-run` 末尾用同一份树结构打 ASCII 树（缩进文本，标出 `winner` / `eliminated` 和交叉边），不依赖布局坐标。
- **GUIDE.md**：`group`、`link`、`mark` 已经写过，补上 `link` 的 `kind` 取值（`"link"` / `"advance"`），并说明同名分组会合并。
- **测试（只有这些）**：
  - `layout.go`：一棵有分组、`ask_user` 和交叉边的树，断言节点不重叠、列 x 坐标递增、两次调用结果相同。
  - 引擎：committee 跑完后，`discussion_graph` 的节点种类和数量符合预期，最后一次 `Upsert` 中没有 `active` 节点。
  - 引擎：`link`、`mark` 和 `@` 推断出的 `reply` 各在图里出现（一个用例里覆盖）。

## 4. Q2 客户端（另开 agy 会话，Q1 的 proto 提交后在独立 worktree 做）

- **Web**：
  - `workLog.ts` 在 `rowOf()` 里加 `discussionGraph` 分支，并把新行类型 `discussion-graph` 加进 `stays()`。
  - 新组件 `DiscussionGraphCard`（收起态）和 `DiscussionGraphDialog`（SVG）。SVG 用 CSS 变量取主题色；平移缩放自己写（pointer 事件加 wheel，双指用两个 pointer 的距离），不引新依赖。
  - 点发言节点或 `ask_user` 节点：用 `GraphNode.item_id` 调 `Timeline.tsx` 现有的 `jumpToItem`；点子会话：沿用 `DiscussionEntryRow` 里打开子会话的方式。
  - 收起态的判断用 `0 <= activeStage < stages.length`。
  - 测试：`discussion.test.ts` 加 1 例，断言 `deriveRows` 保留 `discussion-graph` 行。
- **安卓**：
  - `Timeline.kt` 渲染同样的收起卡片；全屏 `Dialog` 里用 Compose `Canvas` 画树，`detectTransformGestures` 平移缩放，`detectTapGestures` 按坐标命中节点；点发言节点时关掉弹窗，并按 `item_id` 滚到时间线里对应的条目（`LazyColumn` 的 key 就是 `Item.id`）。
  - 两端的颜色、节点状态样式和边样式要一致。
  - 不加测试，只要求编译和现有单测通过。

## 5. Q3 新的内置玩法（agy，主 worktree，Q1 之后）

- **方案淘汰赛 `knockout`**：
  - 角色：`contender`（选手，2–8 人）、`judge`（裁判，主席，1 人）。默认 `maxRounds: 16`、`maxWallSeconds: 3600`。
  - 脚本以方案 §5.5 为底稿，用 `group` 给每场对决命名，`mark` 标胜负，`link(..., kind="advance")` 把胜者上一场的发言连到这一场的发言。
  - 可见范围：首次上场（第 1 轮，或者轮空后第一次比赛）用 `see="none"`；之后显式传入对手上一场的胜出发言，不用 `"new"`，否则别的场次的发言会漏进来。
  - 裁判的 `WINNER` 不是本组选手时，用 `ask_user` 让用户选，选项显示选手名字，按名字映射回 id。回答不是选项之一（自由输入或留空）就再问一次，不静默兜底。
  - `finale` 由裁判点评冠军方案。
- **主持人点名 `moderated`**：
  - 角色：`host`（主持人，主席，1 人）、`member`（成员，2–6 人）。默认 `maxRounds: 12`。
  - 循环每一步都是主持人先发言（第一次就是开场），输出 `NEXT`（成员 id 枚举）和 `DONE`（bool）；然后被点到的成员发言，能看到所有新发言。主持人和成员严格交替。
  - 结束条件：主持人给出 `DONE: true`，或者没有待处理插话时 `NEXT` 连续两次点到同一人。`NEXT` 解析不出来时，点发言次数最少的成员（并列时取靠前的）。
  - `finale` 由主持人总结。
- **红蓝审计**：只作为示例写进 `GUIDE.md`，不做成内置模式。
- **测试（只有这些）**：
  - dry-run：4 人和 5 人淘汰赛（含轮空），断言最终恰好一名 `winner`，每场对决都有分组。
  - 引擎：裁判输出无效 `WINNER` 时会发出 `ask_user`，回答后胜者按用户选择晋级（用测试里的 `fakeBackend`）。
  - dry-run：`moderated` 跑完，断言主持人发言和成员发言交替出现。

## 6. 收尾（我来做）

- rebase 到最新的 main（不合并）。
- 全量 Go、Web、安卓检查。
- 改写 `tech-route.md` §5.6 与 M11 行。
- 浏览器截图：committee 和淘汰赛的讨论树弹窗、收起卡片、手机宽度。
