# 讨论模式编写教程

> 🌐 [English](Discussion-Modes-Guide.md) · **简体中文**

本教程从零开始，用可直接复制运行的短小示例，讲清楚怎么自己写 Trizano 的讨论室模式：从改两句提示词起步，一直到控制暗信息、加人工拍板、让智能体在独立分支改代码再做只读评审，最后附本地试跑排查与完整原语速查。

> [!TIP]
> 想先了解讨论室与普通委派的区别、底层架构、只读审批机制以及五种内置模式概览，请看 [讨论室](Discussion-Rooms-zh.md)。

---

## 1. 5 分钟上手：改一个现成模式

这一章解决的问题是：**不学一堆概念，5 分钟内跑通你的第一个自定义讨论模式**。

一个自定义模式只需要两样文件：

1. **清单文件 `discussion-modes.json`**：告诉建房页这个模式叫什么、需要几个人、各自是什么角色、最多跑几轮。
2. **脚本文件 `*.star`**：用类似 Python 的语法，一行行写清楚「先问谁、让谁看到谁的话、什么时候停、最后谁来总结」。

最快上手有两条路：

- **最省事（Web 端）**：打开新建讨论室页，点网格末尾的「新建自定义模式」。可以选「空白骨架」或复制任意内置模式直接改，也可以切到「**让智能体帮我写**」，用大白话描述想要的流程，Trizano 会自动把编写指南和校验命令预填进 IDE 对话框，让智能体帮你写完并跑通试跑。
- **手动写（本地目录）**：直接抄内置模式改（`trizano-h3 discuss modes --dump committee` 可以打印任意模式的清单和脚本），或者把下面这个最小例子放进仓库的 `.trizano/` 目录里。

### 示例 1：双人快评（`quick-review`——改提示词就能用）

先在工作区里建两个文件：`.trizano/discussion-modes.json` 和 `.trizano/modes/quick_review.star`。把里面的三句提示词换成「安全排查」「文档校对」或「接口评审」，立刻就是一套新流程。

```jsonc
// <工作区>/.trizano/discussion-modes.json
{
  "modes": [
    {
      "id": "quick-review",
      "title": "双人快评",
      "description": "先独立给意见，再互评一轮，最后由主席定稿。改两句提示词就能变成任意评审流程。",
      "script": "modes/quick_review.star",
      "roles": [
        {
          "id": "member",
          "label": "评审员",
          "prompt": "请结合代码事实给出具体结论，避免空泛表态。",
          "minCount": 2,
          "maxCount": 4,
        },
      ],
      "defaults": { "maxRounds": 3, "maxWallSeconds": 900 },
    },
  ],
}
```

```python
# <工作区>/.trizano/modes/quick_review.star
load("@trizano//discussion.star", "all_pass", "can_stop")

META = {"STANCE": "text", "STATUS": ["CONTINUE", "PASS"]}

def run(room):
    room.stage("独立盲答")
    room.ask(
        room.participants,
        "请独立分析当前议题，给出你的结论与关键依据。",
        see = "none",
        outputs = META,
    )
    room.stage("交叉互评")
    while True:
        res = room.ask(
            room.participants,
            "看看其他人的新发言，指出漏洞或补充证据；没有新意见请把 STATUS 设为 PASS。",
            outputs = META,
        )
        if can_stop(room) and all_pass(res):
            return

def finale(room):
    room.stage("主席定稿")
    room.ask(room.chair, "汇总共识、分歧和最终行动建议。", see = "all")
```

保存后，在工作区根目录跑两条本地命令（不花一分钱 token，也不需要会话 token）：

```bash
# 1. 检查清单和脚本语法有没有写错
trizano-h3 discuss modes --check

# 2. 用假参与者零 token 试跑一遍，看阶段和讨论树对不对
trizano-h3 discuss modes --dry-run quick-review --seed 42
```

看到 `独立盲答 → 交叉互评 → 主席定稿` 正常跑完，回到建房页刷新就能看到「双人快评」卡片。

> [!NOTE]
> **改了脚本为什么老房间没变化？** 建房时会把当时的清单和脚本源码冻结进房间快照，所以修改 `.trizano/` 不会影响已经开好的讨论室——新建一个讨论室才会用上新版脚本。

---

## 2. 清单文件怎么写（`discussion-modes.json`）

这一章解决的问题是：**搞清楚文件该放哪、怎么共享给团队，以及清单里每个字段是干嘛的**。

### 放哪里？谁覆盖谁？

Trizano 按从低到高的优先级读取三层清单，同一个 `id` 以后者为准（**仓库 > 用户 > 内置**）：

| 层级 | 路径 | 适用场景 |
|---|---|---|
| 内置 | 二进制内嵌（`committee`、`oxford`、`review`、`knockout`、`moderated`） | 开箱即用 |
| 用户级 | `~/.trizano/node/discussion-modes.json`（`<node-root>/discussion-modes.json`） | 自己跨所有项目复用 |
| 仓库级 | `<工作区>/.trizano/discussion-modes.json` | 提交进 Git，和团队共享 |

清单采用 **JSONC**（允许 `//` 注释和尾逗号）。顶层只允许 `"$schema"` 和 `"modes"` 两个键。每个模式单独校验——就算某一条写坏了，也只在那张卡片上标红报错，不会影响同文件里的其他模式。

### 常用字段一览

**模式条目字段：**

| 字段 | 必填 | 说明 |
|---|---|---|
| `id` | 是 | 唯一标识，只允许小写字母、数字、`-`、`_`，且以字母或数字开头（`^[a-z0-9][a-z0-9_-]{0,63}$`） |
| `title` | 是 | 建房页卡片上显示的中文/英文名称 |
| `description` | 否 | 一句话说明玩法，显示在卡片下方 |
| `script` | 是 | `.star` 脚本路径，**相对于当前清单文件所在目录** |
| `writable` | 否 | 默认 `false`（只读模式）。设为 `true` 后建房会开独立 Git 分支，允许脚本按步放开写权限（见第 7 章） |
| `roles` | 是 | 角色数组，至少 1 个角色 |
| `defaults` | 是 | 默认预算（`maxRounds` 必填且 ≥ 1；`maxWallSeconds` 秒数；`maxCostUsd` 美元上限，0 表示不限） |

**角色条目（`roles[]`）字段：**

| 字段 | 必填 | 说明 |
|---|---|---|
| `id` | 是 | 角色 ID（同模式内唯一），脚本里用 `room.by_role("...")` 按它找人 |
| `label` | 否 | 界面显示的中文/英文角色名 |
| `prompt` | 否 | 角色定位与行为准则，引擎每次提问时会自动拼进该角色的提示词 |
| `isChair` | 否 | 设为 `true` 时，该角色的成员默认担任主席（`room.chair`） |
| `minCount` / `maxCount` | 否 | 人数下限与上限；`maxCount` 为 `0` 表示不限 |

**不指定角色时怎么自动分配？** 如果建房或 `--dry-run` 没给参与者逐个标角色，引擎会按 `roles` 声明顺序先把每个角色的 `minCount` 填满，剩下的人再依次分给第一个还没到 `maxCount` 的角色。

两条小提醒：
- 清单里**不能**写 `scriptSource`（那是建房快照的内部字段，手写会报错）。
- 旧的角色字段 `canEdit: true` 仅为兼容保留；写新模式请统一用模式级 `"writable": true` 搭配脚本里的 `write=True`。

---

## 3. 脚本基础：会写 Python 就会写 `.star`

这一章解决的问题是：**弄清脚本的入口、生命周期，以及 Starlark 和普通 Python 仅有的几个区别**。

模式脚本用的是 **Starlark**——你可以把它当成「去掉危险功能的 Python 子集」。它不能自己联网，也不能绕过引擎直接读写硬盘；所有操作都通过传入的 `room` 对象交给讨论室引擎执行。

### 两个入口函数：`run` 和 `finale`

- **`def run(room):`（必填）**：讨论主流程。引擎从这里开始跑。
- **`def finale(room):`（可选）**：收尾阶段（通常是让主席做总结）。无论 `run(room)` 是正常 `return`、达到了轮数/时间/费用上限，还是用户在聊天框发了 `/summarize`，引擎都会停掉主流程、再进 `finale(room)`，并给 `finale` **5 分钟独立宽限期**（不受常规预算打断）。只有用户手动点「停止」或脚本自己报错时，才不会执行 `finale`。

### 最常用的几行写法

回头看示例 1 的 `quick_review.star`，基本套路就是四件事：

1. **找人**：`room.participants` 是本次参与的所有人，`room.by_role("reviewer")` 按角色筛人，`room.chair` 是主席。
2. **提问**：`entries = room.ask(who, prompt, ...)`。默认 `parallel=True` 全员并行发言、同批互不可见；传 `parallel=False` 改成按列表顺序一个接一个说。
3. **写 `prompt` 别啰嗦**：讨论议题、角色 `prompt`、建房页给成员写的补充指示、只读/可写规则、别人刚说的可见发言、用户中途插话、以及 `outputs` 格式要求，**全都是引擎自动拼上去的**。脚本里的 `prompt` 只写「这一步你要他干什么」就行。
4. **放心地写 `while True`**：每一批 `ask` 结束后引擎都会检查 `defaults.maxRounds`、墙钟和费用，任一到线就会自动停掉 `run` 转去执行 `finale`，所以 `while True` 不会无限烧钱。

### Starlark 和 Python 的 4 个区别（避坑清单）

| 习惯写法（Python） | Starlark 里该怎么写 |
|---|---|
| `f"第 {i} 轮：{a.name}"`（无 f-string） | `"第 %d 轮：%s" % (i, a.name)` 或 `"第 {} 轮：{}".format(i, a.name)` |
| `try: ... except: ...`（无异常捕获） | 预期内的缺失直接判 `None`，如 `if e.fields["SCORE"] != None:` |
| `class Match:`（无类定义） | 用 `dict` 和普通函数组织数据 |
| `import json` / `load("./util.star", ...)` | 禁止导入外部模块，**只允许** `load("@trizano//discussion.star", ...)` |

（`while`、递归、`set`、列表推导式、全局变量重赋值都已经开启，可以照常写。）

---

## 4. 控制「谁看到什么」与「怎么收口」（`see` 与 `outputs`）

这一章解决的问题是：**防止智能体一上来互相抄答案，并让脚本能看懂智能体的表态来自动结束循环**。

### 用 `see` 控制每人能看到哪些发言

`room.ask` 的 `see` 参数决定「这一次提问，引擎把哪些历史发言贴进该成员的上下文里」（不含他自己的发言）：

| `see` 写法 | 大白话含义 | 典型场景 |
|---|---|---|
| `"none"` | 闭卷考试，什么都不给 | 首轮独立盲答、防止锚定效应 |
| `"new"`（默认） | 只给「上次之后他还没看过」的新发言 | 交叉质询、答辩复审（省 token、不重复） |
| `"all"` | 给本次讨论至今的全部发言 | `finale` 里让主席通览全局写总结 |
| `list[Entry]` | 只给指定的几条发言 | 裁判只看本场对决两人的发言（`see = es`） |
| `fn(participant) -> list[Entry]` | 按人动态发不同材料 | **暗信息玩法**：不同阵营只看本队记录 |

> [!IMPORTANT]
> **`see = fn` 搭配 `parallel = False` 时注意求值时机**：`fn(participant)` 是在整批派发开始前一次性算完的，所以如果你同时传了 `parallel = False`，`fn` 看不到同批前一位刚说出的新发言。想要「按顺序轮流说、后一位立即可见前一位」，直接用默认的 `see = "new"` 就行。

### 用 `outputs` 让智能体交「结构化回执」

想在脚本里做条件判断（比如「全员通过就停」「安全分 ≥ 8 分就停」），不要自己写正则去抠正文，直接给 `room.ask` 传 `outputs`：

```python
outputs = {
    "STANCE": "text",                        # 短文本
    "SCORE": "number",                       # 数字（解析为 float）
    "DONE": "bool",                          # true / false
    "STATUS": ["CONTINUE", "PASS", "BLOCKED"],  # 枚举（不区分大小写，自动归一）
}
```

引擎会自动在提示词末尾追加 `<!-- discussion-meta -->` 格式要求，并用容错解析器提取进每条发言的 `entry.fields` 字典里（正文里会自动剥掉这个尾块，时间线上显示成胶囊标签）。如果模型漏写或格式不对，对应键的值就是 `None`，不会让脚本崩溃。

### 收口助手（`@trizano//discussion.star`）

常用的收敛判断不用自己重写，直接从内置辅助库 `load`：

- `all_pass(res)`：非空且每人 `STATUS == "PASS"`
- `converged(res, "STANCE")`：至少 2 人、没人 `BLOCKED`，且规范化后的立场完全一致
- `majority(res, "VOTE")`：严格过半的取值，否则返回 `None`
- `count(res, "STATUS", "BLOCKED")`：统计某字段等于某值的人数
- `can_stop(room)`：检查用户是不是刚发了中途插话（等价于 `len(room.steers) == 0`）。**准备提前 `return` 前最好都加上 `can_stop(room)`**，免得用户刚插话就被脚本直接收尾吞掉了。

### 示例 2：红蓝暗信息审计（`red-blue-audit`）

下面这个模式演示完整的「信息隔离 → 队内合议 → 暗信息揭晓 → 轮流对质打分」流程。核心在于「队内合议」只用一次 `ask`，靠 `see = lambda p: ...` 把红队和蓝队隔开；到了「攻防对质」，默认 `see = "new"` 会把之前藏住的对方发言一次性补发到位。

```jsonc
// 放入 .trizano/discussion-modes.json 的 "modes" 数组中
{
  "id": "red-blue-audit",
  "title": "红蓝暗信息审计",
  "description": "红队先暗中找漏洞，蓝队在看不到红队的前提下独立审计，队内合议后再当面对质打分。",
  "script": "modes/red_blue_audit.star",
  "roles": [
    { "id": "red",   "label": "红队", "minCount": 1, "maxCount": 2, "prompt": "专门找可利用的边界漏洞与攻击路径。" },
    { "id": "blue",  "label": "蓝队", "minCount": 1, "maxCount": 2, "prompt": "独立排查防御薄弱点并给出加固方案。" },
    { "id": "judge", "label": "裁判", "minCount": 1, "maxCount": 1, "isChair": true, "prompt": "综合攻防证据给出风险评级与整改优先级。" },
  ],
  "defaults": { "maxRounds": 6, "maxWallSeconds": 1800 },
}
```

```python
# <工作区>/.trizano/modes/red_blue_audit.star
load("@trizano//discussion.star", "can_stop")

def run(room):
    red = room.by_role("red")
    blue = room.by_role("blue")

    room.stage("红队暗探")
    room.ask(
        red,
        "秘密找出 3 条最高危的漏洞或边界问题，附上文件路径与复现思路。",
        see = "none",
        outputs = {"SEVERITY": ["LOW", "HIGH", "CRITICAL"]},
    )

    room.stage("蓝队盲审")
    room.ask(
        blue,
        "独立审计现有防线与薄弱点，给出加固方案。",
        see = "none",
    )

    room.stage("队内合议")
    # 关键：红队只看红队历史，蓝队只看蓝队历史，两队仍然互相保密
    room.ask(
        red + blue,
        "补充或合并本队发现，列出最关键的 3 个要点（此时仍看不到对方队伍的记录）。",
        see = lambda p: [e for e in room.entries if e.participant.role == p.role],
    )

    room.stage("攻防对质")
    # 默认 see="new"：两队此时才第一次收到对方之前的全部暗信息，正式对质
    for _ in range(3):
        res = room.ask(
            red + blue,
            "针对对方刚揭晓的发现逐条对质，并给出当前方案的安全评分（1-10 分）。",
            outputs = {"SCORE": "number"},
            parallel = False,
        )
        scores = [e.fields["SCORE"] for e in res if e.fields["SCORE"] != None]
        if can_stop(room) and scores and min(scores) >= 8:
            return

def finale(room):
    room.stage("终审报告")
    room.ask(room.chair, "综合攻防交锋结果，输出风险分级与整改清单。", see = "all")
```

用 5 个人试跑一次（`trizano-h3 discuss modes --dry-run red-blue-audit --participants claude,codex,opencode,copilot,claude --seed 42`），可以直接在输出里验证暗信息到底有没有漏：

```text
[阶段] 队内合议（第 3 轮）
  - p1 (claude/red) -> e5 | 看到: e2
  - p4 (copilot/red) -> e6 | 看到: e1
  - p2 (codex/blue) -> e7 | 看到: e4
  - p5 (claude/blue) -> e8 | 看到: e3

[阶段] 攻防对质（第 4 轮）
  - p1 (claude/red) -> e9 | 看到: e3, e4, e6, e7, e8 | 字段: SCORE=8
  - p4 (copilot/red) -> e10 | 看到: e3, e4, e5, e7, e8, e9 | 字段: SCORE=4
  - p2 (codex/blue) -> e11 | 看到: e1, e2, e5, e6, e8, e9, e10 | 字段: SCORE=9
  - p5 (claude/blue) -> e12 | 看到: e1, e2, e5, e6, e7, e9, e10, e11 | 字段: SCORE=10
```

可以看到：第 3 轮红队（`p1`/`p4`）和蓝队（`p2`/`p5`）完全隔离；第 4 轮 `see="new"` 揭晓对方暗信息，同时因为 `parallel=False`，后发言者还能立刻看到同轮前一位的新发言。

---

## 5. 把讨论画清楚：阶段、分组与讨论树

这一章解决的问题是：**让复杂的分组对决、多轮分支在讨论树画布上清晰易读，而不用手写任何画图代码**。

讨论树是由引擎顺着你的脚本执行轨迹自动长出来的，你只需要在合适的地方调四个轻量原语：

- **`room.stage("阶段名")`**：切一个新阶段，作为讨论树主干。讨论开始时引擎会自动预演一次，把还没走到的阶段画成虚线「待到」节点，走完自动去掉。
- **`group = "分组名"`**（`room.ask` 的参数）：同一阶段内，`group` 同名的多次 `ask` 会归进同一个分组框里（比如「A vs B」一场对决的选手发言 + 裁判裁决）。
- **`room.link(a, b, label="", kind="link")`**：在两条 `Entry` 之间连一条交叉边；`kind="advance"` 会画成晋级高亮实线。
- **`room.mark(entry, state)`**：给某条发言标上 `"winner"`（胜出）、`"eliminated"`（淘汰）或 `"highlight"`（高亮）。
- 此外，只要发言正文里 `@` 了其他成员，引擎会自动补一条 `reply` 边连到对方最近的一条可见发言，不用脚本操心。

### 参考内置片段 1：分组对决与晋级边（节选自 `knockout`）

想看完整代码可以随时跑 `trizano-h3 discuss modes --dump knockout`。核心就是这十几行：

```python
g = "%s vs %s" % (a.name, b.name)
es = room.ask([a, b], "阐述你的方案并对比对手。", see = _match_see(prev_win, a, b), group = g)

# 把晋级选手上一轮的胜出节点，连一条“晋级”高亮边到本轮发言
for p in [a, b]:
    if p.id in prev_win:
        cur = _find_entry(es, p.id)
        if cur != None:
            room.link(prev_win[p.id], cur, label = "晋级", kind = "advance")

# 裁判和两位选手共享同一个 group，树上自动收进同一场对决框里
verdict = room.ask(room.chair, "裁定本场胜者。", see = es, outputs = {"WINNER": [a.id, b.id]}, group = g)
for e in es:
    room.mark(e, "winner" if e.participant.id == win else "eliminated")
```

### 参考内置片段 2：主持人动态点名（节选自 `moderated`）

不用写死固定顺序——把候选成员的 ID 放进 `outputs` 枚举里，就能让主持人自己点名下一位发言者（完整版可用 `trizano-h3 discuss modes --dump moderated` 导出）：

```python
host_outputs = {"NEXT": [m.id for m in members], "DONE": "bool"}
h = room.ask(host, "提出下一个问题并在 NEXT 中点名下一位发言成员。", outputs = host_outputs)
done = h[0].fields["DONE"]
nxt_id = h[0].fields["NEXT"]
if step > 1 and can_stop(room) and done == True:
    return
target = _find_member(members, nxt_id) or _pick_least_spoken(members, counts)
room.ask(target, "主持人已点名你发言，请紧扣问题回应。", see = "new")
```

---

## 6. 把人请进流程：人工关口与追问

这一章解决的问题是：**不想让智能体一口气跑偏，怎么在关键节点停下来问你一句，或者让你随时插手拍板**。

把人请进流程有两种方式，按需二选一（也可以混用）：

1. **可选关口 `checkpoint(room)`**：只写一行 `if not checkpoint(room): return`。用户在建房页**打开**「每轮结束后由我决定」（此时 `room.human` 为 `True`）时才会暂停，提供「继续下一轮 / 追问指定成员 / 现在总结 / 直接输入问题」四个动作；默认关着时它直接返回 `True`，保持全自动。
2. **定制关口 `room.ask_user(question, options=[], multi_select=False)`**：不管 `room.human` 开没开，走到这里一定在时间线上弹出一张提问卡片等你回答。等待期间**暂停墙钟计时**，不会白烧时间预算。返回值是一个对象，有三个字段：`choice`（单选命中的项）、`choices`（多选命中的所有项列表）、`text`（自由输入的文本）。

### 示例 3：人工选案深化（`human-gate-design`）

先让所有成员独立出方案，停下来让你选一个最满意的主方案；被选中的人继续深化，其余人负责评审，每轮结束后再挂一行可选的 `checkpoint(room)`。

```jsonc
// 放入 .trizano/discussion-modes.json 的 "modes" 数组中
{
  "id": "human-gate-design",
  "title": "人工选案深化",
  "description": "先让成员各自出方案，由你拍板选定主方案，再由该成员深化、其余成员评审。",
  "script": "modes/human_gate_design.star",
  "roles": [
    { "id": "member", "label": "设计师", "minCount": 2, "maxCount": 5, "prompt": "给出可执行的技术方案，写清取舍与改动范围。" },
  ],
  "defaults": { "maxRounds": 6, "maxWallSeconds": 1800 },
}
```

```python
# <工作区>/.trizano/modes/human_gate_design.star
load("@trizano//discussion.star", "all_pass", "can_stop", "checkpoint")

META = {"STATUS": ["CONTINUE", "PASS"]}

def run(room):
    room.stage("方案征集")
    room.ask(room.participants, "独立提出你的技术方案与核心取舍。", see = "none")

    room.stage("人工选定")
    ans = room.ask_user("选择要深化的主方案：", options = [p.name for p in room.participants])
    owner = room.chair
    for p in room.participants:
        if p.name == ans.choice:
            owner = p
    others = [p for p in room.participants if p != owner]

    room.stage("深化与评审")
    while True:
        room.ask(owner, "按你的主方案深化细节并回应评审意见。")
        res = room.ask(others, "评审主方案的边界与风险；无阻塞问题请把 STATUS 设为 PASS。", outputs = META)
        if can_stop(room) and all_pass(res):
            return
        if not checkpoint(room):
            return

def finale(room):
    room.stage("最终定稿")
    room.ask(room.chair, "汇总最终选定方案、关键取舍和实施步骤。", see = "all")
```

### 进阶技巧：多选成员追问与解析 `@成员`

如果除了单选拍板，你还想让用户「勾选几个人 + 输入一句追问」，传 `multi_select = True` 就行：

```python
picked = room.ask_user("勾选要追问的成员并写下问题：", options = [p.name for p in room.participants], multi_select = True)
targets = [p for p in room.participants if p.name in picked.choices]
room.ask(targets, "用户追问：" + picked.text, group = "人工追问")
```

或者直接让用户在文本框里 `@成员`（例如 `@Claude 解释一下并发锁`），用全局内置函数 `parse_mentions` 一行解析出对应参与者（没 `@` 任何人时回退成全员）：

```python
targets = parse_mentions(ans.text, room.participants) or room.participants
room.ask(targets, "用户追问：" + ans.text, group = "人工追问")
```

---

## 7. 让智能体真改代码：可写讨论、`write=True` 与 `room.diff`

这一章解决的问题是：**怎么让讨论室里的智能体真的改代码、跑测试，再由别人只读评审，同时保证绝不弄乱你当前分支**。

模式默认是只读的（建房页模式卡片上标「只读」）。要允许写代码，只需理解三条规则（底层 worktree 与权限切换机制见 [讨论室](Discussion-Rooms-zh.md#参与者子会话与批准代理)）：

1. **先在清单声明 `"writable": true`**：建房时节点会自动在仓库里拉出一个独立的 Git worktree（分支名 `discussion/<会话 id>`），全员都在这个分支里跑，**不动你当前分支，也绝不自动 commit**。讨论结束后你可以在 Git 窗格审阅、提交、合并或直接删掉它。（注意：非 Git 工作区建可写房间会直接报错。）
2. **脚本用 `write = True` 按步放权**：哪怕在可写房间里，平时每一步也默认是只读的；只有传了 `room.ask(..., write = True)` 的那一步、那些成员才能改文件和跑命令，下一步引擎会自动把他们切回只读。如果有多人要写同一个分支，建议配 `parallel = False` 排队改，免得互相覆盖。
3. **可写房间的两个特别行为**：
   - 建房页给单个成员手选的权限模式在可写房间里会被忽略——谁哪一步能写，统一由脚本的 `write = True/False` 说了算；
   - 写步里转给你的批准卡片会自动去掉「总是允许」选项，防止写步点了永久放行后泄漏到后面的只读步骤。

### 拿改动与写产出：`room.diff()`、`room.read()`、`room.write()`

- **`room.diff()`**：直接返回当前讨论分支相对基线的 unified diff（包含未提交改动和未跟踪文件，超过 256KB 自动截断并注明），拿来直接拼进只读评审者的 prompt 最顺手。没有 worktree 的房间和 `--dry-run` 下会返回空字符串 `""`。
- **`room.read(path)`**：读房间工作区（有 worktree 时即该 worktree）里的文件，参数是工作区相对路径；文件不存在返回 `None`，超过 256KB 或用 `..` 越界会报错；`--dry-run` 一律返回 `None`。
- **`room.write(path, text)`**：把报告或摘要写进讨论室**私有目录 `room.dir`**（在节点数据目录下，**不在 Git 仓库里**，不会污染分支），返回绝对路径，并自动登记到讨论树卡片的「产出」胶囊供点击预览，删除讨论室时一并清理。

> [!WARNING]
> **写 `room.diff()` 时的一个常见小坑**：因为 `--dry-run`（以及建房页和进行中的阶段预览）里 `room.diff()` 总是返回 `""`，**不要**写 `if not diff: return`——否则试跑走到「代码实现」后就会直接提前结束，连「只读评审」阶段都演不到。像下面示例这样在 `diff` 为空时给一段兜底提示词即可。

### 示例 4：讨论实现与评审（`code-and-review`）

先只读统一方案 → 实现者在独立分支 `write=True` 写代码跑测试 → 拿 `room.diff()` 交给只读评审者逐条审 → 有问题打回重写，全员 `PASS` 后主席汇总并把变更说明落盘成产出物 `summary.md`。

```jsonc
// 放入 .trizano/discussion-modes.json 的 "modes" 数组中
{
  "id": "code-and-review",
  "title": "讨论实现与评审",
  "description": "先在只读下统一改动方案，再在独立分支写代码跑测试，最后用 room.diff() 做只读评审并沉淀改动说明。",
  "writable": true,
  "script": "modes/code_and_review.star",
  "roles": [
    { "id": "coder",    "label": "实现者", "minCount": 1, "maxCount": 1, "isChair": true, "prompt": "负责在独立讨论分支落代码、跑测试，并根据评审意见修改。" },
    { "id": "reviewer", "label": "评审者", "minCount": 1, "maxCount": 3, "prompt": "保持只读审查分支改动，关注正确性、边界条件与回归风险。" },
  ],
  "defaults": { "maxRounds": 6, "maxWallSeconds": 2400 },
}
```

```python
# <工作区>/.trizano/modes/code_and_review.star
load("@trizano//discussion.star", "all_pass", "can_stop", "checkpoint")

REVIEW_META = {"STATUS": ["CONTINUE", "PASS", "BLOCKED"]}

def run(room):
    coders = room.by_role("coder")
    reviewers = room.by_role("reviewer")

    room.stage("方案共识")
    # 未传 write=True：本步全员自动处于只读姿态，不会改代码
    room.ask(
        coders + reviewers,
        "先只读分析需求、列出要改的文件与验证方法，这一步不要改代码。",
        see = "none",
    )

    while True:
        room.stage("代码实现")
        # 仅这一步放开写权限：实现者在独立分支 discussion/<id> 中改代码并跑测试
        room.ask(
            coders,
            "请按方案（及最新评审意见）修改代码并运行测试，汇报改动内容和测试结果。",
            write = True,
            parallel = False,
        )

        # 读取讨论分支相对基线的 unified diff（dry-run 下返回空串 ""）
        diff = room.diff()
        review_prompt = (
            "你当前为只读评审，请审查以下分支改动；若无阻塞问题请把 STATUS 设为 PASS：\n\n" + diff
            if diff else
            "你当前为只读评审（分支暂无 diff 或处于试跑模式），请结合实现者的说明审查方案与测试覆盖；无阻塞问题请把 STATUS 设为 PASS。"
        )

        room.stage("只读评审")
        res = room.ask(reviewers, review_prompt, outputs = REVIEW_META)
        if can_stop(room) and all_pass(res):
            return
        if not checkpoint(room):
            return

def finale(room):
    room.stage("改动摘要")
    res = room.ask(
        room.chair,
        "整理本次分支的主要改动、测试结果与合并前注意事项。",
        see = "all",
    )
    # 写入讨论室私有目录（不在 git 仓库内），讨论树卡片会展示「产出」胶囊供预览
    room.write("summary.md", res[0].text)
```

---

## 8. 调试、试跑与常见报错排查

这一章解决的问题是：**不花真实 token 就能把脚本测干净，遇到报错一眼定位怎么改**。

### 标准调试三步走

`trizano-h3 discuss modes` 在本地直接运行，不需要启动会话、也不需要 token：

```bash
# 1. 列出已识别的全部模式（看有没有被覆盖、有没有报错）
trizano-h3 discuss modes

# 2. 静态检查清单和脚本（JSONC、字段、角色、Starlark 语法与 def run；有错退出码非 0）
trizano-h3 discuss modes --check

# 3. 用假参与者零 token 跑完整个脚本，换人数和随机种子多测几条分支
trizano-h3 discuss modes --dry-run code-and-review --participants claude,codex,opencode --seed 1
```

以 `code-and-review` 3 人试跑为例，终端会直接打出完整的阶段轨迹、产出物和 ASCII 讨论树：

```text
结束原因：已达到轮数上限（6 轮）
产出：dryrun/summary.md

讨论树：
dry-run 试跑议题
├── 方案共识
│   ├── e1 claude (实现者)
│   ├── e2 codex (评审者)
│   └── e3 opencode (评审者)
├── 代码实现
│   └── e4 claude (实现者)
├── 只读评审
│   ├── e5 codex (评审者 · PASS)
│   └── e6 opencode (评审者 · CONTINUE)
├── 代码实现（第 2 次）
│   └── e7 claude (实现者)
...
└── 改动摘要
    └── e11 claude (实现者)
```

在 **Web 端内置 IDE** 打开 `.trizano/discussion-modes.json` 或任何 `.star` 脚本时，顶部会自动出现「模式预览条」：每次保存自动重跑校验与试跑，出错时直接点文件名和行号跳行（详见 [讨论室](Discussion-Rooms-zh.md#web-端新建与编辑讨论模式)）。嫌手写麻烦的话，也可以直接在建房页点「新建自定义模式 → 让智能体帮我写」，让智能体顺着 `--guide` 写完并帮你把 `--check` 和 `--dry-run` 跑绿。

### 常见报错速查表

下面每一条都是 `trizano-h3 discuss modes --check` 或 `--dry-run` 的真实报错原文：

| 报错原文 | 出现时机 | 原因与改法 |
|---|---|---|
| `脚本语法错误：modes/test.star:2:35: got string literal, want ','` | `--check` | 写了 Python 的 f-string（如 `f"hello {x}"`）。Starlark 不支持 f-string，改成 `"hello %s" % x` 或 `"hello {}".format(x)`。 |
| `modes/test.star:1:1: load 仅允许加载 "@trizano//discussion.star"（收到 "\"other.star\""）` | `--check` | `load` 了其他文件。目前只允许加载内置辅助库 `"@trizano//discussion.star"`。 |
| `modes/test.star: 缺少顶层函数 def run(room)` | `--check` | 脚本里没有顶层单参数 `def run(room):`（拼错函数名或参数个数不对都会报类似错误）。 |
| `Error: room has no .participant field or method (did you mean .participants?)` | `--dry-run` | 拼错了属性或方法名。Starlark 没有静态类型检查，**写完一定要跑一次 `--dry-run`** 才能提前暴露拼写错。 |
| `Error in room.ask: room.ask: 只读讨论模式不支持 write=True，请在模式清单中设置 writable: true` | `--dry-run` | 脚本里传了 `write = True`，但清单条目忘了加 `"writable": true`。 |
| `Error in room.read: room.read: 路径 "../secret.txt" 越出工作区` | `--dry-run` | `room.read` 只能读工作区内的相对路径，不能用 `..` 或绝对路径跳出工作区。 |
| `Error in room.write: room.write: 路径 "../escape.md" 越出讨论室目录 ...` | `--dry-run` | `room.write` 只能写进 `room.dir` 讨论室私有目录（推荐直接传 `"summary.md"` 或 `"reports/a.md"` 这种相对路径）。 |
| `Error: Starlark computation cancelled: too many steps` | `--dry-run` | 写了死循环却没调 `room.ask`（例如 `while True: pass`），超过单阶段 100 万步执行上限。 |

另外，如果在 `--dry-run` 里发现 `room.read(...)` 总是 `None` 或 `room.diff()` 总是 `""`，这是正常现象（试跑不读磁盘也不开真实 worktree），按第 7 章的提示写好空值兜底即可。

---

## 9. 原语与辅助库速查表

这一章解决的问题是：**写脚本时忘掉字段名、参数默认值或返回值类型，翻这一页就够了**（全部与 `server/node/session/discussion/script.go` 和 `modes/discussion.star` 一一对应）。

### `room` 只读属性

| 属性 | 类型 | 说明 |
|---|---|---|
| `room.topic` | `str` | 本次 run 的用户消息 |
| `room.participants` | `list[Participant]` | 参与本次 run 的人（`@` 两人以上时仅含被提及者与主席） |
| `room.chair` | `Participant` | 主席 |
| `room.entries` | `list[Entry]` | 本次 run 至今的全部发言（空闲时 `/summarize` 进 `finale` 则为整房历史） |
| `room.rounds` | `int` | 本次 run 已完成的 `ask` 批次数 |
| `room.cost` | `float` | 本次 run 累计费用（美元） |
| `room.elapsed` | `int` | 本次 run 累计耗时（秒，已扣除等待 `ask_user` 的暂停时间） |
| `room.budget` | `Budget` | 预算上限：`max_rounds`、`max_wall_seconds`、`max_cost_usd` |
| `room.steers` | `list[str]` | 尚未送达的用户中途插话 |
| `room.dir` | `str` | 讨论室私有目录绝对路径（`<node-root>/discussions/<日期>-<会话 id>`，仓库外） |
| `room.human` | `bool` | 是否开启人工关口（对应建房页「每轮结束后由我决定」） |

### `room` 方法

| 方法签名 | 返回值 | 说明 |
|---|---|---|
| `room.by_role(role_id)` | `list[Participant]` | 返回指定角色 ID 的所有参与者 |
| `room.ask(who, prompt, see="new", outputs=None, parallel=True, group="", write=None)` | `list[Entry]` | 向单个或列表参与者提问；`who` 为空列表时直接返回 `[]` 且不计轮数；整批全部失败时中止本次 run |
| `room.ask_user(question, options=None, multi_select=False)` | `AskUserResult` | 在时间线发提问卡片等用户回答，等待期间暂停墙钟计时 |
| `room.read(path)` | `str \| None` | 读工作区（或 worktree）相对路径文件；不存在返回 `None`；> 256KB 或越界报错；dry-run 返回 `None` |
| `room.write(path, text)` | `str` | 写入 `room.dir` 内文件（相对 `room.dir` 或以 `room.dir` 开头的绝对路径），返回绝对路径并登记 `artifacts`；dry-run 只登记不落盘 |
| `room.diff()` | `str` | 返回讨论分支相对基线的 unified diff（含未提交和未跟踪，> 256KB 截断）；无 worktree 或 dry-run 返回 `""` |
| `room.say(text)` | `None` | 主持人在时间线发一条提示消息 |
| `room.stage(name)` | `None` | 切换当前阶段名（进度卡、发言标签与讨论树按此分组） |
| `room.link(a, b, label="", kind="link")` | `None` | 在两条 `Entry` 间连边；`kind` 取 `"link"` 或 `"advance"` |
| `room.mark(entry, state)` | `None` | 标节点状态：`state` 取 `"winner"`、`"eliminated"` 或 `"highlight"` |

### 数据对象字段

| 类型 | 字段 | 备注 |
|---|---|---|
| `Participant` | `id`、`name`、`role`、`agent`、`model` | 支持 `==` / `!=` 比较，也可作 `dict` 键或 `set` 元素 |
| `Entry` | `id`、`participant`、`stage`、`text`、`fields` | `fields` 是不可变 `dict`，含每个声明的 `outputs` 键，缺失为 `None` |
| `Budget` | `max_rounds`（`int`）、`max_wall_seconds`（`int`）、`max_cost_usd`（`float`） | 通过 `room.budget` 获取 |
| `AskUserResult` | `choice`（`str`）、`choices`（`list[str]`）、`text`（`str`） | `multi_select=True` 时命中项进 `choices`（`choice` 取首项），自由文本进 `text` |

### 全局内置函数与辅助库

- **全局内置（无需 `load`）**：`parse_mentions(text, participants) -> list[Participant]`——按 `@名称` / `@id` 解析文本中被提及的参与者。
- **`load("@trizano//discussion.star", ...)`**（唯一允许 `load` 的模块）：
  - `all_pass(entries) -> bool`：非空且全员 `STATUS == "PASS"`
  - `converged(entries, key="STANCE") -> bool`：至少 2 人、无 `BLOCKED`，且规范化后 `key` 一致
  - `majority(entries, key) -> value | None`：严格过半的取值，否则 `None`
  - `count(entries, key, value) -> int`：统计 `fields[key] == value` 的条数
  - `can_stop(room) -> bool`：等价于 `len(room.steers) == 0`
  - `checkpoint(room, question="本轮结束，接下来？") -> bool`：`room.human` 为假直接返回 `True`；为真时暂停询问继续 / 追问 / 总结（选「现在总结」返回 `False`）

### 常用上限常数

- `room.read` 文件上限：**256 KB**（超过报错）
- `room.diff` 输出上限：**256 KB**（超过截断并注明）
- 单阶段 Starlark 执行步数上限：**1,000,000 步**（`run` 与 `finale` 各自独立计算）
- `finale(room)` 宽限期：**5 分钟**（不受常规墙钟/轮数预算打断）
- 模式 `id` 规则：`^[a-z0-9][a-z0-9_-]{0,63}$`
