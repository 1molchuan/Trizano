# IM 通知渠道

让各节点上会话的“等你确认 / 已完成 / 失败”推到 Telegram、飞书和各类 webhook（Server酱、飞书或企业微信群机器人、钉钉、ntfy）。Telegram 和飞书机器人还能把按钮点击和引用回复送回会话。微信（ClawBot / iLink）放第二期，见第 7 节。

参考过 codeg（Rust，三个渠道全部主动外拉）、orca（经自营云中转）、paseo（在场不推）、openchamber（已处理即撤回）、magpie（Go 写的单向推送）。

## 0. 定稿决定与分包

**定稿决定**

- **在 hub 上做**，不在节点上做。只有 hub 能看到所有节点；同一个 Telegram bot 只能有一个 `getUpdates` 消费者，飞书长连接在多个连接之间随机投递。
- **配置只存本入口**的 store，不同步到其他入口。同一个 bot 不要在两个入口同时启用，设置页上要提示。
- **只出不进**：Telegram 用长轮询，飞书用 WebSocket 长连接，都不需要公网入口。
- **IM 里只做三件事**：
  - 审批：只放 ALLOW_ONCE 和 DENY 两个按钮，和安卓通知一致。
  - 单个单选问题：每个选项一个按钮。
  - 引用回复某条通知：追问对应会话。
  - 计划确认、多问题、多选只给深链。不做斜杠命令集，不能从 IM 新建会话。
- **绑定**：Web 上生成 6 位码，在 IM 里发 `/bind <码>`。之后只认绑定那个人，chat id 和 user id 都要对上。每个渠道都可设为“仅通知”（`allow_inbound=false`）。凭据只写不读。
- hub 端另写一份 Go 版通知规则，不改成 hub 算好再下发给客户端。客户端的投递要看本地的焦点、前后台。

**基础提交**（分支 `feat/notify-channels`）

- `proto/trizano/hub/v1/notify.proto`，以及 `event.proto` 新增的 `NotifyChannelsChanged notify_channels = 19`，生成的代码一并提交。
- `server/hub/notify/channel.go`：`Notice`、`Channel`、`Editor`、`Receiver`、`Inbox` 接口，是核心和各渠道之间的契约。

**分包**（都基于 `feat/notify-channels` 并行开发）

| 包 | 分支 | 范围 |
|---|---|---|
| C 核心 | `feat/nc-core` | store 迁移、follower 抽取、watcher 与规则、manager（实现 Inbox、路由表）、`NotifyService`、webhook 渠道、hub 接线；测试 1、2 |
| T Telegram | `feat/nc-telegram` | `server/hub/notify/telegram.go`；测试 3 |
| L 飞书 | `feat/nc-lark` | `server/hub/notify/lark.go`、`lark_frame.go`；测试 4 |
| W Web | `feat/nc-web` | 设置页、事件接入；只跑 tsc |

T、L 只依赖 `channel.go`，用自己的假服务器和假 Inbox 测试。C 合并后，再补一条经 hub 的 Telegram 端到端测试（测试 5）。

## 1. 通知规则（C）

`rule.go` 里的纯函数，参照 `web/src/lib/notifications.ts` 的 `noticeOf`，并做了收紧：

- 以下情况不推：
  - 没有旧状态的（新出现的会话）；
  - 已归档的（`archive_time` 有值）；
  - 委派子会话（`parent.session` 非空），不管父会话还在不在。父智能体自己会收到 watch 回调。
- `attention` 由 false 变 true → INPUT。
- `state` 变成 FAILED（之前不是）→ FAILED。
- RUNNING → IDLE，且 `last_turn_outcome` 不是 `TURN_OUTCOME_INTERRUPTED` → COMPLETED。

**基线与重连**

- hub 启动时没有旧快照，只建基线，不推。
- 节点流的 `hello.resumed=false`（节点重启，或反向连接断线后 boot 变了）时，hub 还留着这个节点的旧快照。这时用 `ListSessions` 取新状态，与旧快照逐个比较：断线期间 RUNNING→IDLE 的照推，`attention` 一直为 true 的不重推。
- 节点下线不清快照，节点被删除才清。

**INPUT 的延迟与判重**

- `attention` 变 true 后等 `input_delay_seconds`（按渠道取，最短的先到）。到点 `attention` 仍为 true 才放行。
- 放行时用 `GetSessionView(last_turns=1)` 找到 PENDING 的 prompt。路由表里已有这个 `(node, session, item)` 的渠道不再发。hub 自升级重启前推过的不会重推；重启那段时间里新冒出来的提示，重启后在建基线时补推。这是基线“不推”的唯一例外：基线里 `attention=true`、路由表里又没有记录的，照常走延迟。

**通知内容**（`Notice` 各字段都是纯文本，由各渠道负责转义和排版）

| 字段 | 取值 |
|---|---|
| `Title` | `<会话标题> 已完成 / 失败了 / 需要权限确认 / 有问题要问你 / 提出了计划，等你确认`，和 Web 的 `noticeText` 一致 |
| `Body` | COMPLETED 取最后一条助手消息；FAILED 取 `session.error`；INPUT 取问题文本或 prompt 的 body。超过 `MaxBody` 时保留首尾，中间换成 `…` |
| `Location` | `<节点标题> · <工作区标题>` |
| `URL` | `<Config.Origin>/s/<node>/<session id>`；没有 origin 就留空 |
| `Buttons` | TOOL_APPROVAL 取 kind 为 ALLOW_ONCE、DENY 的选项标签。QUESTION 只有一个问题且不是多选时，取各选项的 label；提交时 option 用 ALLOW_ONCE 选项的 id，`answers=[[label]]`。其他情况为空 |

## 2. hub 内部结构（C）

**follower 复用**

- 把 `hub/events.go` 的 `followers`/`follower` 抽成 hub 包内可复用的类型，`EventService.Watch` 和 notifier 都用它。
- 行为不变：入口事件里节点上线就跟随，节点被删就停。

**watcher**

- 常驻运行，单 goroutine。它独占三样东西：会话快照 `map[node]map[session]*Session`、工作区标题，以及 INPUT 延迟定时器。
- 定时器用 `time.AfterFunc`，到点后把复核消息投回主循环。
- 放行的通知交给 manager。
- 它只依赖 `nodes.Registry`、hub 事件日志和 manager，不碰 HTTP。

**manager**

- 每个启用的渠道各有一个 goroutine，串行执行 Send / Edit，队列有界。实现了 `Receiver` 的渠道，在需要收消息时另开一个 goroutine 跑 Receive。需要收消息指：正在绑定，或者已绑定且 `allow_inbound`。
- 渠道设置或绑定一变，就取消旧渠道、用新配置重新构造。
- `Receive` 提前返回时（凭据被拒），状态置为 ERROR，带上错误。
- 实现 `Inbox`，规则如下：
  - `/bind <码>`：码有效、没过期，就记下 `From` 作为绑定，回复“已绑定”。码错了或过期了，回复说明。
  - 不是绑定者发来的，一律不理（回复为空）。
  - `Press`：按 route 找到按钮对应的答复，调节点的 `AnswerPrompt`。节点拒绝时（提示已处理），把 Connect 错误的信息原样回复。
  - 引用回复 `Text`：按 `(channel, chat, quoted)` 找到路由。若那条 INPUT 通知的提示仍是 PENDING，并且是单个问题，就把文字作为自由回答，`answers=[[text]]`。否则调 `SendMessage(SEND_MODE_QUEUE)` 作为追问。
  - 没引用、或者引用的消息找不到路由：回复用法说明。
- watcher 看到 `attention` 由 true 变 false 时，按 `(node, session, item)` 反查路由。对实现了 `Editor` 的渠道调 Edit：拿原 Notice，清掉 `Buttons`，`Handled` 设为“已处理”。
- 按钮回调本身不改消息，改消息只走这一条路径。

**存储**（`server/hub/store` 加一条迁移）

- `notify_channels`：
  - `id TEXT PRIMARY KEY, title, kind TEXT, enabled, allow_inbound, input_delay_s`
  - `events TEXT`：JSON
  - `config BLOB`：去掉凭据的 config，用 protojson 存
  - `secrets BLOB`：JSON
  - `binding BLOB`：protojson
  - `bot TEXT, created, updated`
- `notify_routes`：
  - `id INTEGER PRIMARY KEY AUTOINCREMENT`
  - `channel_id TEXT REFERENCES notify_channels(id) ON DELETE CASCADE`
  - `chat_id, msg_id`：发送前为空
  - `node_id, session, item`：COMPLETED / FAILED 时 item 为空
  - `notice BLOB`：原 Notice 的 JSON，Edit 时要用
  - `answers BLOB`：与 Buttons 一一对应的 `{option, answers}`
  - `created`
  - 索引：`UNIQUE(channel_id, chat_id, msg_id)`（msg_id 非空时），以及 `INDEX(node_id, session, item)`。
- 每次发送顺序：先插一行拿到 route id，再调 `Send(n, route)`，最后回填 chat_id 和 msg_id。webhook 也插行，用于判重。
- 启动时和每 24 小时清理一次：删掉 7 天前的行。

**`NotifyService`**

- 在 `hub.go` 里注册，走设备登录。
- Create / Update 先构造渠道并调 `Check`：失败就以 `InvalidArgument` 返回平台的错误；成功就把返回值存进 `bot`。
- Update 时，空着的只写字段沿用旧值。
- 响应里一律清掉只写字段，只填 `has_*`。
- 任何变化都 `publish` 一条 `NotifyChannelsChanged`，携带全部渠道。
- `StartBinding` 只对 Telegram 和飞书有效，码 5 分钟内有效；webhook 调用时返回 `FailedPrecondition`。
- `TestChannel` 发一条 `Title="Trizano 测试通知"` 的 Notice，不写路由。

## 3. 渠道

### 3.1 通用 Webhook（C）

- 对应 `WebhookConfig`。没有接收、没有编辑，`Check` 什么都不做。
- 预设的请求格式写死在代码里：

| 预设 | 请求格式 |
|---|---|
| `SERVERCHAN` | POST 表单 `title`、`desp`（desp 放 Body、Location 和 URL，Markdown） |
| `LARK_BOT` | POST `{"msg_type":"text","content":{"text":…}}`；有 `sign_secret` 时带 `timestamp` 和 `sign`：以 `timestamp+"\n"+secret` 为 key，对空串做 HMAC-SHA256，再 Base64 |
| `WECOM_BOT` | POST `{"msgtype":"text","text":{"content":…}}` |
| `DINGTALK` | POST `{"msgtype":"text","text":{"content":…}}`；有 `sign_secret` 时，在 URL 上加 `timestamp` 和 `sign`：以 secret 为 key，对 `timestamp+"\n"+secret` 做 HMAC-SHA256，Base64 后再 URL 转义 |
| `NTFY` | POST 纯文本 Body，加 `Title` 头，有 URL 时加 `Click` 头 |
| `CUSTOM` | 用 `text/template` 渲染 `body_template`，字段有 `.Kind .Title .Body .Location .URL`，并提供 `json` 函数（输出带引号的 JSON 字符串）；请求头取 `headers` |

- HTTP 状态码不是 2xx 时，以及钉钉、企业微信、飞书返回体里 `errcode`/`code` 非 0 时，把返回体原样作为错误。

### 3.2 Telegram（T）

- 只用 `net/http`，不引入 SDK。
- 构造时按 `proxy_url` 设置 `Transport.Proxy = http.ProxyURL(u)`，net/http 原生支持 http、https 和 socks5 代理。`api_base` 为空时用 `https://api.telegram.org`。
- `Check`：`getMe`，返回 `@username`。
- `Send`：`sendMessage`，`parse_mode=HTML`，要转义 `& < >`。
  - 正文排版：标题加粗，正文放进 `<blockquote expandable>`，位置和链接各占一行。
  - 有按钮时用 `inline_keyboard`，每行两个，`callback_data="p:<route>:<idx>"`。
  - 返回 `Ref{chat, message_id}`。
- `Edit`：`editMessageText`，同样的排版；`Handled` 替换按钮所在的位置，`reply_markup` 置空。
- `Receive`：`getUpdates` 长轮询，`timeout=30`，`allowed_updates=["message","callback_query"]`，offset 递增。
  - 文本消息：调 `in.Text(from, reply_to_message.message_id, text)`。
  - `callback_query`：先 `answerCallbackQuery`，然后 `in.Press`。
  - Inbox 回复非空时，用 `sendMessage` 发回去，`reply_to_message_id` 设为原消息。
  - 连接失败时退避重连（1s 起，翻倍，上限 30s），并报 `CONNECTING`。收到 401/404（token 无效）直接返回错误。
- 429：读 `parameters.retry_after`，等待后重试同一个请求。

### 3.3 飞书（L）

- 自建应用加长连接，只用 `net/http`、go.mod 里已有的 `github.com/coder/websocket`，以及 `google.golang.org/protobuf/encoding/protowire`。不引入飞书 SDK，也不往 `proto/` 里加文件。
- `api_base` 为空时用 `https://open.feishu.cn`。
- **token**：`POST /open-apis/auth/v3/tenant_access_token/internal`，缓存起来，过期前 5 分钟刷新。`Check` 就是取一次 token，返回值为空：飞书机器人名称要另外调接口，不取。
- **长连接**：
  - 先 `POST /callback/ws/endpoint`，body 为 `{"AppID","AppSecret"}`，拿到 `URL` 和 `ClientConfig`（含 ping 间隔、重连参数）。
  - 帧是 pbbp2 的 `Frame`。字段号按 codeg `backends/lark.rs` 或飞书官方 SDK 的 `ws/pbbp2.proto` 核对，在 `lark_frame.go` 里用 protowire 手写编解码。
  - 处理：control 帧的 ping/pong；data 帧按 `sum/seq` 重组分片；每个 data 帧都要回 ACK（payload 为 `{"code":200}`，带上原 headers 和 `biz_rt`）。
- **事件**：
  - `im.message.receive_v1`：只处理 `message_type=text`，从 content JSON 里取 `text`，去掉 @机器人 的占位。调 `in.Text(from{chat_id, sender.open_id}, parent_id, text)`。
  - `card.action.trigger`：在 ACK 的响应 payload 里立即返回 Toast（`{"toast":{"type":"info","content":"已提交"}}`），然后在新的 goroutine 里调 `in.Press`，回复非空时另发一条消息。不在 3 秒期限内等节点。
- **发送**：
  - `Send`：`POST /open-apis/im/v1/messages?receive_id_type=chat_id`，`msg_type=interactive`。卡片结构：
    - 标题按 Kind 着色：INPUT 橙、COMPLETED 绿、FAILED 红；
    - 正文、位置、链接一律用 `plain_text`，防止注入；
    - 按钮的 `value` 为 `{"r":route,"i":idx}`。
  - 返回 `Ref{chat_id, message_id}`。
  - `Edit`：`PATCH /open-apis/im/v1/messages/{message_id}`，内容是新卡片。
  - 回复：`POST /open-apis/im/v1/messages/{message_id}/reply`。
- 重连：退避，1s 起，上限 30s，报 `CONNECTING`。token 接口返回 app 凭据错误时直接返回错误。
- 设置页要给出飞书后台的配置步骤：
  1. 创建企业自建应用，开启机器人能力；
  2. 开通权限：`im:message`、`im:message:send_as_bot`，以及读取单聊消息的权限；
  3. 事件订阅选“使用长连接接收事件”，添加 `im.message.receive_v1`；
  4. 回调订阅同样选长连接，添加卡片回传交互；
  5. 发布版本。

## 4. Web 设置页（W）

- 新增 `web/src/components/settings/NotifySettings.tsx`，在 `settingsIndex.ts` 的“连接”分组下加一项“通知渠道”（id 为 `notify`），并在 `SettingsModal.tsx` 里注册。
- 数据：打开页面时调 `ListChannels`。`sync.ts` 收到 `notifyChannels` 入口事件时，把渠道写进 store（新加一个 `notifyChannels` 切片）；入口状态需要重新加载时也一起重拉。
- 页面结构：
  - 顶部提示：“渠道只在当前入口生效；同一个机器人不要在多个入口同时启用。”
  - 渠道列表：名称、类型、状态徽章（未启用 / 连接中 / 正常 / 出错，出错时显示 `status.error`）、bot 名、绑定人、启用开关，以及“测试”“编辑”“删除”。
  - 新建和编辑用同一个对话框：
    - 类型：Telegram / 飞书 / Webhook。Webhook 还要选预设。
    - 凭据输入框：已设置时占位文字为“已设置，留空不改”。
    - 勾选要推的事件，填 INPUT 的等待秒数。
    - Telegram 和飞书有“接受按钮和回复”开关。
    - Telegram 还有代理和 API 地址两项（放在“高级”里折叠）；飞书有 API 地址（飞书或 Lark）和配置步骤说明；CUSTOM 预设有请求头和模板编辑框。
  - 绑定：已保存、尚未绑定的 bot 渠道显示“绑定”按钮。点击后调 `StartBinding`，显示 `/bind 123456`、倒计时和“发给 @bot”的提示；绑定完成时渠道列表通过事件刷新，提示随之消失。
- 不写测试，跑 tsc 即可。

## 5. 测试（只写这些）

1. C：`server/hub/notify/rule_test.go`，表驱动，覆盖：顶层会话三种通知各一条；委派子会话；已归档；手动中断；重连对比时补推 COMPLETED，`attention` 一直为 true 的不重推。
2. C：经 hub 的端到端，放在 `server/hub/notify_e2e_test.go`，复用 `startHub` 和 fakeclaude。
   - 建一个指向 `httptest` 的 CUSTOM webhook 渠道（`input_delay_seconds=0`）。
   - 让 fakeclaude 先发起一个权限请求，断言 webhook 收到 INPUT；再让它结束这一轮，断言收到 COMPLETED。
3. T：`server/hub/notify/telegram_test.go`，假 Bot API（`httptest`）加假 Inbox，覆盖：getMe；`/bind` 文本到达 Inbox；Send 带按钮，`callback_data` 格式正确；回调到达 Press，且已 answerCallbackQuery；Edit；遇到一次 429 后按 retry_after 重试成功。
4. L：`server/hub/notify/lark_test.go`，假 REST 加假 WS 服务器（用 pbbp2 帧）和假 Inbox，覆盖：取 token；文本事件到达 Text，且已 ACK；卡片回调立即带 Toast 回包，之后 Press 被调用；Send 和 Edit 的请求体。
5. C 合并后由 T 补：经 hub 的 Telegram 端到端。流程为绑定 → 权限请求 → 收到带按钮的消息 → 模拟点击 → 节点上的提示被回答 → 消息被编辑。

## 6. 顺手修的旧问题

安卓 `notify/ConnectionService.kt` 的 watch 有三处漏过滤：委派子会话的完成和失败、已归档的会话、手动中断的轮次。规则对齐第 1 节。

## 7. 第二期：微信 ClawBot（iLink）

- **平台限制**：
  - 机器人只能在用户上一条消息之后 24 小时内发消息，用户再发一条才能重新收到。腾讯维护者在 Tencent/openclaw-weixin#204 里确认，这是平台规则。
  - 社区报告每个窗口最多约 10 条主动消息，官方没有确认；超出和窗口关闭返回同一个 ret=-2。
  - 官方插件只把 context_token 持久化，没有保活。机器人自己发消息不续期窗口。
- **做法**：
  - 扫码登录，二维码复用 go.mod 里已有的 `rsc.io/qr`。
  - 每个绑定落库三样东西：context_token、最后一次入站时间、本窗口已发条数。
  - 用户的每条消息都会打开新窗口、重置额度。
  - 距最后一次入站约 20 小时时，提醒一句“回任意消息保持通知畅通”。若那时本来就要发通知，就附在通知后面，不单独发。
  - 额度快用完或窗口已关时，改走用户指定的兜底渠道，并记下错过的条数。用户下次说话时回一条汇总：错过 N 条，外加当前仍待确认的提示。不逐条补发。
  - 30 秒内的多条通知合成一条发。
  - 引用路由：入站消息 `ref_msg.svr_id` 对 `sendmessage` 响应里的 `message_id`，能否对上要实测。审批靠引用通知后回序号。
  - ret/errcode=-14 时，渠道状态置为 ERROR，提示重新扫码。

## 8. 第一期落地记录

和前文规范不同的地方：

- **watcher 的位置**：watcher 放在 hub 包（`server/hub/notify.go`），这样能和 `EventService.Watch` 共用 `newFollowers`/`followOnline`。规则、manager 和各渠道在 `server/hub/notify`，这个包不 import hub。
- **INPUT 延迟**：每个不同的延迟值各起一个定时器。到点时只发给设了这个延迟的渠道；设了更短延迟、早先发过的渠道，靠路由表判重跳过。
- **绑定成功后**：立即用新的绑定重建发送端，接收端不动，所以“已绑定”这条回复不会被打断。不需要收消息时（`allow_inbound=false`），等 2 秒再停掉接收端。
- **“已处理”的编辑**：`SessionChanged` 里没有 item id，所以 attention 由 true 变 false 时，查出这个会话所有带 item 的路由，跳过已标记处理的，编辑成功后把新的 Notice 写回路由表。hub 重启后也能编辑重启前发出的消息。
- **Telegram**：
  - 首次连接和每次重连后，第一次 `getUpdates` 用 `timeout=0`，让状态尽快变成 READY。
  - 关闭链接预览。
  - 没填代理时显式不读环境变量里的代理。
- **飞书**：
  - 收到的文本事件和卡片回调一样，先回 ACK，再在新的 goroutine 里交给 Inbox，免得节点慢了超过 3 秒、被重复投递。
  - 卡片回调的 ACK 格式为 `{"code":200,"data":base64(Toast)}`。
  - 卡片声明了 `update_multi`，否则 PATCH 改不了。
  - 不理会服务端下发的 `ReconnectCount`，一直重连。
- **ntfy**：标题和链接放在 query 参数里。请求头带中文要用 RFC 2047 编码，query 参数直接支持 UTF-8。
- **命令审批的正文**：去掉 Markdown 代码块的包裹，和安卓通知的做法一致。

没做或没实测的：

- 真实的 Telegram 和飞书都还没有实测，测试只用了假服务器。待实测的是：飞书 1.0 卡片的按钮回调能否经长连接的 `card.action.trigger` 送到；`update_multi` 卡片能否正常编辑。
- 绑定码没有限制输错次数。按“个人自托管”的安全强度暂不加：只有在绑定时这个窗口才开着，而且平台本身限制发消息的速率。

## 9. 第二期规格：微信 ClawBot（iLink）

第 7 节的平台限制都成立。第二期的分包与范围：

| 包 | 分支 | 范围 |
|---|---|---|
| X 后端 | `feat/nw-backend` | `server/hub/notify/weixin.go`；manager 的扫码绑定、兜底渠道、窗口状态、序号回复；store 迁移；9.6 节的测试 |
| Y Web | `feat/nw-web` | 设置页的微信类型、二维码、验证数字、窗口状态；只跑 tsc |

基础提交在 `feat/notify-weixin` 上，包含：proto 加了 `WeixinConfig`、`NotifyWindow`、`NotifyChannelStatus` 新增的几个字段、`SubmitBindingCode` RPC；manager 里加了这两处的桩，现在返回 Unimplemented。

### 9.1 iLink 接口

以下按官方插件 `@tencent-weixin/openclaw-weixin` 2.4.10 的源码核对过。

- **公共请求头**：
  - `Content-Type: application/json`
  - `AuthorizationType: ilink_bot_token`
  - `X-WECHAT-UIN`：随机 uint32 转成十进制字符串，再做 base64，每次请求重新生成
  - `iLink-App-Id: bot`
  - `iLink-App-ClientVersion: 132106`（即 2.4.10 编码成 `major<<16|minor<<8|patch`）
  - 有 token 时加 `Authorization: Bearer <bot_token>`
- **POST 请求体**都带 `"base_info":{"channel_version":"2.4.10","bot_agent":"Trizano"}`。
- **扫码登录**，固定走 `api_base`（默认 `https://ilinkai.weixin.qq.com`）：
  - `POST /ilink/bot/get_bot_qrcode?bot_type=3`，body 为 `{"local_token_list":[<已有 token>]}`，返回 `{qrcode, qrcode_img_content}`。`qrcode_img_content` 就是二维码里要放的链接。
  - `GET /ilink/bot/get_qrcode_status?qrcode=<qrcode>[&verify_code=<数字>]` 是长轮询，客户端超时 35 秒；超时就当作 `wait`，接着轮询。`status` 的取值和处理：
    - `wait`、`scaned`：继续轮询。
    - `need_verifycode`：状态里置 `bind_needs_code=true`，等 `SubmitBindingCode` 交来数字，下一次轮询带上 `verify_code`。又一次 `need_verifycode` 说明数字不对，继续等。
    - `verify_code_blocked` 或 `expired`：重新取二维码，最多刷新 3 次，超过就结束，报错误。
    - `scaned_but_redirect`：换成 `https://<redirect_host>` 继续轮询。
    - `binded_redirect`：这个 ClawBot 已经连过，保留现有绑定，结束。
    - `confirmed`：拿到 `bot_token`、`baseurl`、`ilink_bot_id`、`ilink_user_id`（扫码人）。
  - 绑定码同样 5 分钟有效。超时或再次调用 `StartBinding` 都结束上一次轮询。
- **收消息**：`POST <baseurl>/ilink/bot/getupdates`，body 为 `{"get_updates_buf":<上次的值>, base_info}`，客户端超时 35 秒，超时按空结果处理。返回 `{ret, errcode, msgs, get_updates_buf}`，`get_updates_buf` 要保存下来，下次带上。`ret` 或 `errcode` 为 -14 表示登录失效，Receive 直接返回错误，提示重新扫码。
- **入站消息**：用 `from_user_id` 和 `context_token`。正文取 `item_list` 里 `type=1` 那项的 `text_item.text`；语音取 `voice_item` 的转写文字（字段名照官方插件 `inbound.ts` 核对）。引用的消息在某个 item 的 `ref_msg` 里，ID 优先取 `svr_id`，没有再取 `message_item.msg_id`。
- **发消息**：`POST <baseurl>/ilink/bot/sendmessage`，body 为 `{"msg":{"from_user_id":"","to_user_id":<绑定者>,"client_id":"trizano-<随机>","message_type":2,"message_state":2,"context_token":<最近一次的>,"item_list":[{"type":1,"text_item":{"text":...}}]}, base_info}`，返回 `{ret, errmsg, message_id}`。`message_id` 和对方引用时的 `svr_id` 是同一个值（官方插件的引用缓存就是这么对应的），作为 `Ref.Message` 保存。`ret=-2` 表示窗口关闭或超了条数。
- **notifystart / notifystop**：Receive 开始时调 `POST <baseurl>/ilink/bot/msg/notifystart`，失败只记日志；不调 notifystop。

### 9.2 绑定

- 微信渠道没有用户要填的凭据，`Check` 不发请求，返回空串。
- `StartBinding` 时由 manager 起一个 goroutine 走扫码流程，二维码用 `rsc.io/qr` 生成 PNG，放进 `status.bind_qr_png`，`status.bind_qr_url` 放链接；每有进展就发一次 `NotifyChannelsChanged`。
- `confirmed` 之后：
  - `bot_token` 和 `baseurl` 存进 secrets；
  - binding 设为 `{chat_id: ilink_user_id, user_id: ilink_user_id, display_name: "微信"}`；
  - 清掉绑定状态，重建渠道。
- 微信渠道只要启用并且已绑定，就一直跑 Receive：入站消息要刷新窗口。`allow_inbound` 只决定 Inbox 理不理这些消息。

### 9.3 窗口

- **状态**：每个微信渠道持有一份窗口状态，在 manager 里，发送端和接收端共用同一个指针，存进 `notify_channels` 新增的 `state` 列（JSON）。状态包括：`context_token`、`last_inbound`、`sent`、`closed`、`reminded`、`missed`（最多留 20 条标题）、`get_updates_buf`。每次变化就保存，并发一次 `NotifyChannelsChanged`，让设置页上的窗口状态跟着更新。
- **规则**：
  - 只有绑定者的消息算数，别人发来的直接丢弃，Inbox 也不交。
  - 入站消息到达时：更新 `context_token` 和 `last_inbound`，`sent` 清零，`closed` 和 `reminded` 复位。若 `missed` 非空，先回一条汇总，再把消息交给 Inbox。汇总内容：“窗口关闭期间有 N 条通知（已转到兜底渠道 / 没有兜底渠道），最近的：”，后面逐行列标题，最多 10 行。汇总也计入 `sent`。
  - 窗口开着的条件：有 token、`now < last_inbound+24h`、`sent < 10`、没有 `closed`。
  - 窗口关着时 Send：把标题记进 `missed`，返回 `ErrWindowClosed`，不发请求。`sendmessage` 返回 -2 也一样，同时把 `closed` 置为 true。
  - 发通知时，若剩余时间不到 4 小时，或者 `sent >= 8`，就在末尾加一行“回复任意消息续期通知窗口（还剩 X 小时 / Y 条）”，同时把 `reminded` 置为 true。
  - Receive 每轮长轮询之后检查一次：`now >= last_inbound+20h`、窗口还开着、本窗口还没提醒过，就单独发一条上面那句提醒。
- **兜底**：manager 的发送 op 收到 `errors.Is(err, ErrWindowClosed)` 时，若配置了 `fallback_channel`，并且那个渠道能发这类通知，就把同一个 Delivery 交给它：建自己的路由，按钮照常带上。`build()` 时校验兜底渠道：必须存在，不能是自己，也不能是微信渠道。删除渠道时，把以它为兜底的渠道的 `fallback_channel` 清空。
- **状态下发**：`status.window` 照窗口状态填，`limit` 固定为 10。

### 9.4 内容与回复

- 微信只发纯文本：标题、正文、位置、链接各占一行。有按钮时追加“引用这条消息回复序号：1 仅允许本次　2 拒绝”。
- 微信不能编辑消息，不实现 `Editor`，“已处理”在微信里不改。
- **序号回复**（manager 通用逻辑，Telegram 和飞书也适用）：`Inbox.Text` 收到引用回复时，若路由带按钮答复，并且文本是 1 到 N 之间的整数，就按 `Press(idx-1)` 处理，不当追问发出去。

### 9.5 Web（Y）

- 渠道类型加“微信”。表单内容：
  - 兜底渠道下拉框：列出当前入口的非微信渠道，加一项“不转发”；
  - “高级”里放 iLink 地址；
  - 一段说明：要先在手机微信里开通 ClawBot；机器人只能在你最近一次给它发消息后 24 小时内发通知，每个窗口约 10 条；关闭期间的通知转到兜底渠道，下次你说话时补一条汇总。
- 微信渠道的“绑定”按钮叫“扫码绑定”。点了以后显示 `bind_qr_png`（`data:image/png;base64,...`），配“在手机上打开”的链接（`bind_qr_url`）和倒计时。`bind_needs_code` 为 true 时，显示数字输入框和提交按钮（调 `SubmitBindingCode`）。绑定完成后提示“给 ClawBot 发一句话以打开通知窗口”。
- 渠道行的状态里加窗口信息：
  - 没有 `window.expire_time`：“等你给 ClawBot 发第一句话”；
  - 窗口开着：“通知窗口还剩 X 小时 · 已发 sent/limit”；
  - 窗口已关：“窗口已关闭，错过 N 条，给 ClawBot 发任意消息恢复”。
- 测试按钮对微信同样要求已绑定。

### 9.6 测试（只写这些）

1. X：`server/hub/notify/weixin_test.go`，用假 iLink（`httptest`）和假 Inbox，覆盖：
   - 扫码流程：`wait → need_verifycode → 提交数字 → confirmed`，拿到 token、baseurl 和 user；
   - 入站消息打开窗口，Inbox 收到的 `quoted` 是 `svr_id`；
   - Send 带上 context_token，按钮渲染成序号；
   - 返回 -2 之后，Send 返回 `ErrWindowClosed` 并记下 missed；
   - 下一条入站消息先触发汇总；
   - 剩余时间不到 4 小时时追加提醒行（窗口状态里的 `now` 可以换成测试时钟）；
   - getupdates 返回 -14 时 Receive 返回错误。
2. X：`server/hub/notify_weixin_e2e_test.go`，经 hub，用假 iLink 加一个 CUSTOM webhook 作兜底：
   - 建微信渠道，`StartBinding`，状态里有二维码，假服务器确认后出现 binding；
   - 注入一条入站消息，fakeclaude 发起权限请求，sendmessage 的正文带序号；
   - 注入一条引用回复“1”，提示被回答；
   - 让假服务器对 sendmessage 返回 -2，下一条完成通知进了 webhook；
   - 再注入一条入站消息，收到汇总。

## 10. 插件化（第三期，取代内置渠道）

2026-12-07 用户决定：所有通知渠道统一做成插件，由 hub 按需下载。插件化对体积没有好处：三个内置渠道合计约 0.5 MB，而一个 Go 写的插件就有 6～8 MB。它的好处是：社区可以自己加渠道；微信这类借用官方 OpenClaw 插件身份的灰色协议，不进核心。设计和 Antigravity 讨论过一轮。

### 10.1 定稿

- **核心与插件的分工**：
  - hub 核心管：什么时候推（watcher）、判重和路由表、`/bind` 码、谁可以回复、按钮和回复做什么、“已处理”时改消息、兜底渠道。
  - 插件只管和平台打交道：发消息、改消息、收消息、扫码登录、回复窗口。
- **进程模型**：每个渠道一个插件进程，用 JSON-RPC 2.0 通信，一行一条消息，走 stdin 和 stdout；stderr 是插件的日志，hub 逐行转进自己的日志。
- **插件开发包 `server/notify/plugin`**（基础提交里已经实现并测过）：
  - 纯 Go 类型，不依赖 hubv1。
  - 插件的 main 调用 `plugin.Serve(info, open)`。
  - hub 用 `plugin.Start` 启动插件，拿到 `*plugin.Process`，它有 `Open`、`Check`、`Send`、`Edit`、`Receive`、`BindQR`、`SubmitCode`、`Close`、`Exited`、`Err` 这些方法；插件的回调交给启动时传入的 `plugin.Host`。
  - 协议的方法名和参数见 `wire.go`。第三方插件照这份协议用任何语言都能写。
- **`Send` 带收件人**：发给谁（绑定的 chat）由核心在每次 Send 时传进去，插件不记绑定，绑定变了也不用重启插件。
- **插件状态**：插件自己的状态，比如微信的窗口、各会话的 context_token、拉消息的游标，用 `Host.SaveState` 交给 hub，存进 `notify_channels.state`，下次 Open 时原样带回。扫码得到的凭据用 `Host.Bound` 交给 hub，存进渠道的 secrets。
- **窗口关闭**：`Send` 返回 `plugin.ErrWindowClosed`（协议错误码 -32010），由核心转给 `fallback_channel`。`fallback_channel` 是渠道的通用字段，任何渠道都能设。
- **官方插件**有四个：`telegram`、`lark`、`webhook`、`weixin`。
  - 渠道代码放 `server/notify/<name>/`，main 放 `server/cmd/trizano-notify-<name>/`。
  - 插件单独发一个 Release，标签 `notify-v<版本>`，和主 Release `v<版本>` 指向同一个提交。每个插件、每个平台单独一个文件：`trizano-notify-<name>_<os>_<arch>`，Windows 加 `.exe`。平台包括 linux、darwin 的 amd64 和 arm64，以及 windows/amd64。这个 Release 有自己的 SHA256SUMS。
- **安装位置**：
  - 官方插件下载到 `<data>/plugins/<hub 版本>/`。不能放安装目录，`hub/selfupdate` 要求安装目录里只有固定的几个文件。
  - 开发构建用 `--notify-plugins <dir>` 指定插件目录，不下载。
  - 离线时，手动把文件放进对应目录即可。
- **第三方插件**：在设置里填可执行文件的路径，hub 启动它跑一次 `initialize`，拿到它的名字和表单。不做插件市场，也不验签。

### 10.2 契约（基础提交是增量的，H 包收尾）

- 基础提交给 `NotifyChannel` 加了 `plugin`、`values`、`secrets_set`、`fallback_channel` 四个字段，加了 `NotifyPlugin`、`NotifyField`、`NotifyCapabilities` 三个消息，加了 `ListPlugins`、`InstallPlugin`、`RemovePlugin` 三个 RPC（现在是桩）。
- H 包要删掉：`oneof config`，`TelegramConfig`、`LarkConfig`、`WebhookConfig`、`WeixinConfig` 四个消息，以及 `WebhookPreset`。webhook 的预设变成 webhook 插件里一个 select 字段的选项。第一期还没合进 main，notify.proto 可以直接删改。
- secret 类型字段的值只写不读：响应里不带这些值，只在 `secrets_set` 里列出已经设置的键；更新时留空表示保持原值。

### 10.3 hub 宿主（H）

- **插件目录与安装**：
  - `ListPlugins` 返回内置目录（四个官方插件的名字、标题、说明，安装前也能列出）、已安装的官方插件和第三方插件。
  - 插件的 `Info` 在安装时，或者 hub 启动后第一次用到时，由 `plugin.Describe` 取得，缓存在内存里。
  - 第三方插件记在新表 `notify_plugins(name, path, added)` 里，名字不能和官方插件重名。
  - `InstallPlugin` 下载官方插件：
    - 地址是 `https://github.com/<repo>/releases/download/notify-v<版本>/<文件>`，用同一个 Release 的 SHA256SUMS 校验；
    - 先下载到临时文件，校验通过后改名放进目录，Unix 上加可执行权限；
    - 开发构建（没有发布版本号）又没给 `--notify-plugins` 时，报错“开发构建请用 --notify-plugins 指定插件目录”。
  - 下载代码从 `hub/selfupdate` 里抽出共用的部分，不要复制一份。
  - Release 的地址做成可配置，测试里换成假服务器。
- **渠道进程**：
  - 每个启用的渠道一个 `*plugin.Process`。正在绑定、但渠道没启用时，也要起进程。
  - 启动顺序：`Start` → `Open(values 加 secrets, state)`。
  - 新建或修改渠道时，用新配置起一个新进程，调 `Check`；成功后替换旧进程，失败就关掉新进程，把平台的错误以 `InvalidArgument` 返回。不再为 Check 起临时实例。
  - `TestChannel` 用正在跑的进程。
- **收消息**：插件有 `receive` 能力时，以下两种情况跑 `Receive`：正在用 `/bind` 码绑定；或者渠道已启用、已绑定，并且（`allow_inbound` 打开，或者插件有 `window` 能力）。
- **绑定**：
  - 插件有 `bind_qr` 能力时，`StartBinding` 跑 `BindQR`，5 分钟后取消。`BindProgress` 写进 `status` 的 `bind_qr_png`、`bind_qr_url`、`bind_needs_code`。`SubmitBindingCode` 转给 `SubmitCode`。
  - `Bound` 时：把凭据并进 secrets，把 binding 存起来，然后用新配置重启进程。
  - 其他插件还是用 `/bind` 码。
- **进程退出**：
  - `Start`、`initialize` 或 `Open` 失败（文件不在、协议版本不对、配置错）时，状态置为 ERROR，把错误写进 `status.error`，不自动重试，等配置改了再起。
  - 正常跑起来以后进程意外退出，按 1 秒起、翻倍、上限 30 秒的退避重启（这算连接层）。重启时 `status.error` 显示 `Process.Err()`，里面带 stderr 的最后几行。
- **Host 的实现**：
  - `State`、`Text`、`Press` 沿用第一期 `Inbox` 的逻辑，包括序号回复（9.4）。
  - `SaveState` 写 `state` 列。
  - `Window` 写进 `status.window` 并发事件。
  - `BindProgress` 和 `Bound` 见上文。
- **兜底**：发送 op 收到 `errors.Is(err, plugin.ErrWindowClosed)` 时，转给 `fallback_channel`，复用给单个渠道建路由、入队的那段逻辑。校验 `fallback_channel` 时，被引用的渠道必须存在、不能是自己、它的插件不能有 `window` 能力。删除渠道时，清空以它为兜底的其他渠道的 `fallback_channel`。
- **store**：第一期的 notify 迁移还没发布，可以直接改：
  - `notify_channels`：`kind` 换成 `plugin`；`config` 存非 secret 的 values（JSON）；`secrets` 存 secret 的 values（JSON）；新增 `state`、`fallback_channel` 两列。
  - 新表 `notify_plugins`。
- **自升级**：`selfupdate.Config` 加一个钩子。在 `stageAndSwap` 换目录之前，把正在用的官方插件预先下载到 `<data>/plugins/<目标版本>/`，失败只记日志。hub 启动时，等当前版本把在用的插件都备齐了，再删掉其他版本的目录。
- **命令行**：`trizano-carbon` 加 `--notify-plugins`，传给 `hub.Config.NotifyPluginDir`。桌面端独立模式不传，走下载。
- **搬迁**：
  - 用 `git mv` 把 `hub/notify/telegram.go`、`webhook.go` 和它们的测试搬到 `server/notify/telegram`、`server/notify/webhook`，改成实现 `plugin.Channel` 等接口，写好 main（`server/cmd/trizano-notify-{telegram,webhook}`）。
  - webhook 去掉 `text/template`，CUSTOM 模板改成占位符 `{{kind}} {{title}} {{body}} {{location}} {{url}}`，替换成转义好的 JSON 字符串内容（不带外层引号）。
  - 删除 `hub/notify/lark.go`、`lark_frame.go` 和它们的测试（由 P 包重建为插件）。
  - `channel.go` 里的 `Notice`、`Ref`、`From` 改用 `plugin` 包的类型。
- **测试**：
  - 第一期的 `notify_e2e_test.go`（webhook）和 `notify_telegram_e2e_test.go` 改成走插件。插件程序在 `TestMain` 里从 `./cmd/trizano-notify-{webhook,telegram}` `go build` 到临时目录，作为 `NotifyPluginDir`。
  - 新增一条兜底测试：一个假的带窗口插件（`server/hub/testdata/fakewindow`，用开发包写），Send 返回 `ErrWindowClosed`，通知进了 webhook。
  - 新增一条下载测试：假 Release 服务器提供插件文件和 SHA256SUMS，`InstallPlugin` 能装上；校验和不对时报错。

### 10.4 官方插件（P）

- 飞书：从基础提交里的 `hub/notify/lark.go`、`lark_frame.go` 和它们的测试，重建为 `server/notify/lark` 和 `server/cmd/trizano-notify-lark`，改成实现开发包的接口；平台逻辑不改。
- 字段定义：

| 插件 | 字段 | 能力 |
|---|---|---|
| telegram | `bot_token`（secret，必填）；`proxy_url`、`api_base`（advanced） | receive、edit |
| lark | `app_id`（必填）、`app_secret`（secret，必填）、`api_base`（advanced）；description 写飞书后台的配置步骤 | receive、edit |
| webhook | `preset`（select：serverchan、lark_bot、wecom_bot、dingtalk、ntfy、custom）、`url`（secret，必填）；`sign_secret`（secret，只在 lark_bot、dingtalk 时显示）；`headers`（text，只在 custom 时显示）；`body_template`（text，只在 custom 时显示） | 无 |
| weixin | `api_base`（advanced）；description 写 ClawBot 的说明 | receive、bind_qr、window |

  telegram 和 webhook 的字段定义由 H 写，P 照这张表核对。
- 微信：等另一个会话按内置方式写完 `weixin.go`（第 9 节），再改成插件 `server/notify/weixin`：
  - context_token 按用户分别保存，Send 时按 `to` 选用；
  - 窗口状态和游标用 `SaveState` 保存，用 `Window` 上报；
  - 扫码流程放进 `BindQR`，进展用 `BindProgress` 报，拿到凭据后调 `Bound`。
- 构建与发布：
  - `Makefile` 的 `build` 把四个插件构建到 `bin/plugins/`（本机平台），供 `make dev` 用，`make dev` 给 hub 加上 `--notify-plugins bin/plugins`；
  - `plugins-release` 和 `.github/workflows/desktop.yml` 为五个平台构建四个插件，发布到插件 Release `notify-v<版本>`。

### 10.5 Web（W）

- 设置页改成按插件描述动态生成表单，删掉写死的各渠道表单：
  - 添加渠道时，先从 `ListPlugins` 里选插件。没安装的显示“下载插件”，点了调 `InstallPlugin`，期间转圈。
  - 选好插件后，按 `fields` 渲染表单：string 用输入框，secret 用密码框（已设置时占位文字为“已设置，留空不改”），select 用下拉框，text 用多行文本框；`advanced` 的字段折进“高级”；`show_if` 控制显隐；`required` 必填。表单上方用现有的 Markdown 组件渲染插件的 `description`。
  - 插件有 `window` 能力时，显示兜底渠道下拉框，选项是没有 `window` 能力的其他渠道。
- 绑定和状态按 capabilities 通用显示：
  - 有 `receive`、没有 `bind_qr`：显示 `/bind` 码提示。
  - 有 `bind_qr`：显示二维码提示，就是第二期的 `WeixinBindPrompt`，改成通用组件。
  - 有 `window`：显示窗口状态。
- “自定义插件”区：填路径，调 `InstallPlugin{path}` 添加；列出已添加的插件，可以移除。
- 只跑 tsc。

### 10.6 分包

| 包 | 分支 | 范围 |
|---|---|---|
| H | `feat/np-host` | 10.2、10.3 |
| P | `feat/np-plugins` | 10.4（不含微信）。等 X 交付后再做微信 |
| W | `feat/np-web` | 10.5 |

三个包都基于 `feat/notify-plugins` 的基础提交。合并顺序：H → P → W，最后迁入微信。

### 10.7 落地记录

- **manager**：每个渠道一个 `*plugin.Process`。新建或修改渠道时，先用新配置起进程跑 Check，通过后再替换旧进程。五处“起进程并挂接”合成一个 `startChannel`；“加锁改状态再发事件”合成 `updateRun`。精简后 manager.go 为 1728 行。
- **兜底**：兜底渠道不需要自己订阅这类通知，可以建一个只作兜底的渠道。同一次投递已经发过的渠道不重复发。
- **微信插件**：
  - 重新扫码时 `local_token_list` 传空数组。
  - 窗口提前关闭（返回 -2）时，上报 `Sent=Limit`、`Expire=LastInbound`，设置页据此显示“已关闭”。
  - 插件不知道 hub 有没有配兜底渠道，所以汇总文案是中性的“窗口关闭期间有 N 条通知，最近的：”。
  - 要求输入数字时，`BindProgress` 仍带着二维码。
- **官方插件的文件名**：插件目录里，`trizano-notify-<name>` 和 Release 里的原名 `trizano-notify-<name>_<os>_<arch>` 都认，离线时直接拖进去不用改名。
- **发版**：`build-plugins` 是独立的 job，不依赖 hub 归档那个 job。桌面端独立模式的 hub 也要按版本去下载插件，所以每次发版都必须带上插件。
- **插件单独发 Release**（2026-12-08 用户决定，v0.13.0 之后生效）：20 个插件文件挤在主 Release 里不好找安装包，所以 `publish-release` 把它们分出来，先发到 `notify-v<版本>`（`--latest=false`，否则会抢走 hub 自升级和安装脚本用的“最新 Release”），再往主 Release 传安装包。插件和 hub 仍然同版本，不需要兼容握手；有第三方插件作者或插件需要单独频繁发版时，再考虑拆成独立仓库并给插件协议加版本号。
- **验证**：
  - 经 hub 的端到端测试有 5 条：Webhook、Telegram、微信、兜底、下载；连跑 4 遍都通过；全量 `go test -race ./...` 通过。
  - 浏览器走查用了假 Telegram 和假 iLink，走完了“选插件 → 动态表单 → 绑定 → 按钮或序号审批 → 已处理 → 窗口关闭转兜底 → 汇总”。
  - 走查时误连了真实 iLink，`get_bot_qrcode` 正常返回了二维码，说明请求头和请求体被真实服务端接受。
- **没实测的**：真实的 Telegram、飞书机器人和微信扫码。
