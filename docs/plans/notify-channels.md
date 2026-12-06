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
