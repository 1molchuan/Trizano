# 自定义讨论模式编写指南

每个自定义讨论模式由两样东西组成：
1. **清单文件 `discussion-modes.json`**（JSONC，支持注释与尾逗号）——声明模式元数据、角色约束、默认预算和脚本路径。
2. **Starlark 脚本（`.star`）**——用 Python 风格语法组合原语，决定讨论怎么进行。

建房页和 IDE 可以直接新建、覆盖和编辑模式，也可以按以下格式手动维护文件。

## 1. 文件位置与覆盖顺序

- **仓库级**（可提交共享，优先级最高）：`<workspace>/.trizano/discussion-modes.json`
- **用户级**：`<node-root>/discussion-modes.json`（默认 `~/.trizano/node/discussion-modes.json`）
- **内置**：`committee`、`oxford`、`review`、`knockout`、`moderated`

同 `id` 按 **仓库 > 用户 > 内置** 覆盖。`script` 路径相对于所在 `discussion-modes.json` 的目录。

## 2. 清单格式 `discussion-modes.json`

```jsonc
{
  "modes": [
    {
      "id": "my-mode",                  // 必填：^[a-z0-9][a-z0-9_-]{0,63}$
      "title": "我的模式",              // 必填：显示名称
      "description": "简要说明玩法。",
      "writable": false,                // 可选：true 时建房开独立 worktree 分支 discussion/<id>，允许 ask(..., write=True) 写文件
      "script": "modes/my_mode.star",   // 必填：相对当前清单目录的 .star 路径
      "roles": [
        {
          "id": "member",               // 必填：同模式内唯一
          "label": "成员",
          "prompt": "你的角色定位和行为准则。",
          "canEdit": false,             // 旧兼容字段：等同 writable 且未传 write 时默认 True；新模式请用 writable + ask(write=True)
          "isChair": false,             // 可选：默认主席角色
          "minCount": 2,
          "maxCount": 6                 // 0 表示不限
        }
      ],
      "defaults": {
        "maxRounds": 4,                 // 必填：≥ 1，脚本循环靠轮数上限兜底结束
        "maxWallSeconds": 1800,
        "maxCostUsd": 0
      }
    }
  ]
}
```

- 顶层允许 `"$schema"`，不允许其他未知字段；模式条目中不能填写 `"scriptSource"`。
- `"writable": true` 的模式建房时会自动创建独立 git worktree（分支 `discussion/<id>`，若建房指定了 `worktree_path` 则直接复用），成员改动留在该分支且不自动提交；非 git 工作区建可写房间会直接报错。可写房间会按每步 `write` 自动切换成员姿态，**忽略建房页给成员单独选的模式**，且代理批准会去掉「总是允许」类选项以防权限跨步泄漏。
- 坏掉的模式不会影响同文件的其他模式，会在模式列表中附带错误原文。

## 3. Starlark 原语参考

脚本必须定义单参数顶层函数 `def run(room):`，可选定义 `def finale(room):`。

- 方言已开启 `while`、递归、`set`、全局重赋值。
- **注意 Starlark 特性**：没有 `try/except`，没有 `class`，没有 f-string（请用 `"%s" % x` 或 `"{}".format(x)`）。
- 只要定义了 `finale(room)`，无论 `run(room)` 正常 `return`、达到预算上限还是收到 `/summarize`，引擎都会在 5 分钟宽限期内调用 `finale(room)`（用户手动中断或脚本报错时不调用）。

### 3.1 只读成员

| 名称 | 类型 | 说明 |
|---|---|---|
| `room.topic` | `str` | 本次 run 的用户消息 |
| `room.participants` | `list[Participant]` | 参与本次 run 的人（`@` 两人以上时仅含被提及者与主席） |
| `room.chair` | `Participant` | 主席 |
| `room.by_role(id)` | `list[Participant]` | 指定角色的所有参与者 |
| `room.entries` | `list[Entry]` | 本次 run 的全部发言；空闲时 `/summarize` 进 `finale` 则为整房历史 |
| `room.rounds` | `int` | 已完成的 `ask` 批次数 |
| `room.cost` / `room.elapsed` | `float` / `int` | 本次 run 的费用（USD）和耗时（秒） |
| `room.budget` | `struct` | `max_rounds`、`max_wall_seconds`、`max_cost_usd` |
| `room.steers` | `list[str]` | 尚未送达的用户插话 |
| `room.dir` | `str` | 讨论室私有目录（节点数据目录 `<node-root>/discussions/<日期>-<会话 id>/`，绝对路径，不在 git 仓库内，首次写入时惰性创建） |
| `room.human` | `bool` | 是否开启人工关口（对应建房页「每轮结束后由我决定」） |

- `Participant` 字段：`id`、`name`、`role`、`agent`、`model`
- `Entry` 字段：`id`、`participant`、`stage`、`text`、`fields`（`dict`，包含 `outputs` 声明的每个键，解析缺失时值为 `None`）

### 3.2 阻塞动作

- **`room.ask(who, prompt, see="new", outputs={}, parallel=True, group="", write=False) -> list[Entry]`**
  - `who`：单个 `Participant` 或 `list[Participant]`。
  - `prompt`：本步指令（上下文头、角色 prompt、议题、可见发言、插话和输出字段要求由引擎自动拼接）。
  - `see`：每个参与者看到的他人发言（不含自己）：
    - `"none"`：不提供任何发言
    - `"new"`：该参与者尚未看过的发言（增量）
    - `"all"`：`room.entries` 全部
    - `list[Entry]`：指定条目列表
    - `fn(participant) -> list[Entry]`：按参与者动态筛选（适合暗信息玩法）
  - `outputs`：声明末尾 `<!-- discussion-meta -->` 结构化字段，例如 `{"SCORE": "number", "VOTE": ["A", "B"], "STANCE": "text", "OK": "bool"}`。
  - `parallel=False`：按顺序逐个发言，后一位可见前一位（受 `see` 约束）。
  - `group`：讨论树分组名（如一场对决）；同一次阶段访问内同名的分组会自动合并到一个分组节点下；不填且该阶段只有一次 `ask` 时直接挂在阶段下。
  - `write=True`：仅本步允许被问成员在讨论室的独立 worktree 分支里修改文件并运行命令，其余步骤自动切回只读；只能在 `"writable": true`（或含旧 `canEdit` 角色）的模式中使用，只读模式传 `write=True` 会报错。旧 `canEdit` 角色未显式传 `write` 时默认 `True`。多人并发写共享同一 worktree，通常建议 `parallel=False`。
  - 返回本批成功发言的 `Entry` 列表；整批全部失败时中止本次 run。
- **`room.ask_user(question, options=[], multi_select=False) -> struct(choice, choices, text)`**：在时间线发提问卡片等待用户回答（支持点选或自由输入），等待期间暂停墙钟预算。`multi_select=True` 时支持勾选多项并同时输入自由文本：命中 `options` 的项放进 `choices`（`choice` 取第一项），其余自由文本拼进 `text`。dry-run 时单选取第一项，多选取 `[第一项]` 且 `text` 为「（试跑追问）」。
- **`room.read(path) -> str | None`**：读取房间工作区内的文件（可写模式或指定 worktree 时即该 worktree；`path` 为工作区相对路径）；不存在返回 `None`，超过 256KB 或越出工作区报错。dry-run 时一律返回 `None`。
- **`room.write(path, text) -> str`**：写入节点私有目录 `room.dir` 内的文件（不在 git 仓库内；`path` 相对 `room.dir`，也接受以 `room.dir` 开头的绝对路径），越出 `room.dir` 报错；按需创建目录并覆盖写，返回绝对路径并去重登记到讨论树 `artifacts`（客户端只读预览，删讨论室时一并清理）。dry-run 时只登记不落盘。
- **`room.diff() -> str`**：返回讨论室 worktree 相对分支基线的 unified diff（含未提交改动与未跟踪文件，超过 256KB 截断并注明）；没有 worktree 的房间和 dry-run 返回 `""`。
- **`room.say(text)`**：主持人在时间线发一条提示消息。

### 3.3 显示原语

- `room.stage(name)`：设置当前阶段名，进度卡、发言标签与讨论树按它分组。
- `room.link(a, b, label="", kind="link")`：在讨论树上连接两条发言；`kind` 可取 `"link"`（默认）或 `"advance"`（锦标赛晋级实线高亮）。
- `room.mark(entry, state)`：标记节点状态，取 `"winner"`、`"eliminated"` 或 `"highlight"`。
- 发言中 `@参与者` 会自动推断 `reply` 边。

### 3.4 内置函数与辅助库

全局内置函数（无需 `load`）：

- `parse_mentions(text, participants) -> list[Participant]`：按 `@名称` / `@id` 从 `text` 解析被提及的参与者列表。

`load` 仅允许加载内置辅助库 `@trizano//discussion.star`：

```python
load("@trizano//discussion.star", "all_pass", "converged", "majority", "count", "can_stop", "checkpoint")
```

- `all_pass(entries)`：非空且全员 `STATUS == "PASS"`
- `converged(entries, key="STANCE")`：至少 2 人、无 `BLOCKED`，且 `key` 规范化后一致
- `majority(entries, key)`：严格过半的取值，否则 `None`
- `count(entries, key, value)`：统计 `fields[key] == value` 的条数
- `can_stop(room)`：等价于 `len(room.steers) == 0`
- `checkpoint(room, question="本轮结束，接下来？") -> bool`：`room.human` 为假时直接返回 `True`；为真时暂停询问用户，支持继续下一轮（返回 `True`）、现在总结（返回 `False`）、直接输入问题或 `@成员` 追问，以及多选指定成员追问（追问完成后回到关口）

## 4. 完整示例（内置 `committee`）

```python
load("@trizano//discussion.star", "all_pass", "converged", "can_stop", "checkpoint")

META = {
    "STANCE": "text",
    "CONFIDENCE": ["high", "medium", "low"],
    "STATUS": ["CONTINUE", "PASS", "BLOCKED"],
}

def run(room):
    room.stage("独立盲答")
    room.ask(
        room.participants,
        "请独立分析当前议题，给出你的方案、核心依据与风险评估，不要猜测他人观点。",
        see = "none",
        outputs = META,
    )
    if not checkpoint(room):
        return
    room.stage("交叉质询")
    while True:
        res = room.ask(
            room.participants,
            "请阅读其他成员的新发言，逐条回应具体论点并给出代码路径、事实或逻辑依据；没有实质反证不轻易改变原立场；若无新观点请将 STATUS 设为 PASS。",
            outputs = META,
        )
        if can_stop(room) and (all_pass(res) or converged(res, "STANCE")):
            return
        if not checkpoint(room):
            return

def finale(room):
    room.stage("主席总结")
    room.ask(
        room.chair,
        "作为主席，请综合全过程分三节输出定稿：1) 已达成共识；2) 仍有分歧的点与各方最强证据；3) 综合建议与下一步。",
        see = "all",
    )
```

### 进阶示例：可写模式（实现与评审）

清单中设置 `"writable": true`，定义 `coder`（实现者）和 `reviewer`（评审者），只有「代码实现」步骤传 `write = True`，其余步骤自动只读：

```python
load("@trizano//discussion.star", "all_pass", "can_stop", "checkpoint")

REVIEW_META = {"STATUS": ["CONTINUE", "PASS", "BLOCKED"]}

def run(room):
    coder = room.by_role("coder")
    reviewers = room.by_role("reviewer")
    room.stage("方案共识")
    room.ask(coder + reviewers, "先独立分析需求与改动范围，不要改文件。", see = "none")
    while True:
        room.stage("代码实现")
        room.ask(coder, "在当前讨论分支实现或按评审意见修改代码，并运行测试验证。", write = True, parallel = False)
        diff = room.diff()
        review_prompt = (
            "审查以下分支改动，无阻塞项请将 STATUS 设为 PASS：\n\n" + diff
            if diff else
            "结合实现者的说明审查本轮改动与测试覆盖（分支暂无 diff 或处于 dry-run 试跑），无阻塞项请将 STATUS 设为 PASS。"
        )
        room.stage("代码评审")
        res = room.ask(reviewers, review_prompt, outputs = REVIEW_META)
        if can_stop(room) and all_pass(res):
            return
        if not checkpoint(room):
            return

def finale(room):
    room.stage("改动摘要")
    res = room.ask(room.chair, "汇总本次分支的主要改动、测试结果与合并注意事项。", see = "all")
    room.write("summary.md", res[0].text)
```

### 进阶示例：红蓝审计（暗信息与人工介入）

需要定义 `red`（红队）与 `blue`（蓝队）两个角色，清单中设置 `"defaults": { "maxRounds": 6 }`：

```python
def run(room):
    red, blue = room.by_role("red"), room.by_role("blue")
    room.stage("红队暗探")
    room.ask(
        red,
        "秘密列出 3 条最高危的攻击路径。",
        see = "none",
        outputs = {"SEVERITY": ["LOW", "HIGH", "CRITICAL"]},
    )
    room.stage("蓝队盲审")
    room.ask(
        blue,
        "独立审计薄弱点。",
        see = lambda p: [e for e in room.entries if e.participant.role == "blue"],
    )
    room.stage("攻防对质")  # 红队暗探条目此时才经由 "new" 对蓝队揭晓
    for visit in range(1, 4):
        res = room.ask(
            red + blue,
            "对质并给出当前安全分。",
            outputs = {"SCORE": "number"},
            parallel = False,
        )
        scores = [e.fields["SCORE"] for e in res if e.fields["SCORE"] != None]
        if scores and min(scores) >= 8:
            return
        if visit >= 2 and scores and min(scores) <= 4:
            if room.ask_user("高危分歧未收敛，怎么办？", options = ["继续加固", "直接终审"]).choice == "直接终审":
                return

def finale(room):
    room.stage("终审报告")
    room.ask(room.chair, "综合攻防结果输出最终安全评估与整改清单。", see = "all")
```

## 5. 检查与试跑

写完清单和脚本后，先做静态校验，再用假参与者试跑，直到两项全部通过：

```bash
# 查看已发现的模式
"$TRIZANO_CLI" discuss modes

# 导出内置模式作为模板
"$TRIZANO_CLI" discuss modes --dump committee

# 静态校验用户级与当前工作区的清单和脚本（有错退出码非 0）
"$TRIZANO_CLI" discuss modes --check

# 用假参与者零 token 试跑，打印阶段轨迹、可见条目与结束原因
"$TRIZANO_CLI" discuss modes --dry-run my-mode [--participants claude,codex,...] [--seed N]
```
