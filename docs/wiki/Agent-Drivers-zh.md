# 智能体驱动

> 🌐 [English](Agent-Drivers.md) · **简体中文**

本文介绍 Trizano 节点侧的智能体驱动层设计，涵盖 `driver.Driver` 核心与扩展接口、四种内置驱动实现、能力与额度探测、原生会话导入、空闲回收、事件归一化、自定义 ACP 智能体以及接入新内置 ACP 智能体的步骤，适合开发者与需要深度定制智能体的用户阅读。

## 总体架构

节点为每个会话维护一个独立的 actor 协程（`server/node/session/session.go`），通过 `driver.Driver` 和 `driver.Conn` 与具体智能体 CLI 解耦；各驱动把协议私有事件归一化为统一时间线条目，客户端无需感知底层智能体差异。

```mermaid
flowchart LR
    S["session.Session (actor)"] -->|"Agent / Probe / Start"| D["driver.Driver"]
    S -->|"Send / Interrupt / Answer / Apply"| C["driver.Conn"]
    C -->|"driver.Event (Upsert / Delta / ...)"| S
    D --> CL["claude (stream-json + control_request)"]
    D --> CX["codex (app-server JSON-RPC)"]
    D --> PI["pi (pi --mode rpc JSONL)"]
    D --> AC["acp (ACP v1 JSON-RPC 2.0)"]
    CX -.共用.-> RPC["driver/rpc"]
    AC -.共用.-> RPC
    D -->|"Interactive()"| T["TerminalService (PTY / tmux / ConPTY)"]
```

关于节点守护进程与会话 actor 的生命周期，见 [节点内部机制](Node-Internals-zh.md)；关于统一显示模型与跨端同步，见 [系统架构](Architecture-zh.md) 与 [事件同步](Event-Sync-zh.md)。

## 核心接口与可选扩展

驱动契约定义在 `server/node/driver/driver.go`，由 `Driver`（静态发现与启动）和 `Conn`（单个运行中会话连接）两组必选接口以及九个可选能力接口组成；会话层通过类型断言按需启用原生能力。

### 必选接口

- **`driver.Driver`**：
  - `Agent(ctx) *nodev1.Agent`：轻量检查可执行文件与版本号（或返回不可用原因），每次刷新都会调用。
  - `Probe(ctx) (*nodev1.Agent, error)`：在不发起对话轮次的前提下向 CLI 探测模型、选项、模式、默认配置与斜杠命令，结果由管理器按 CLI 版本缓存。
  - `Start(ctx, spec Spec) (Conn, error)`：启动或接入智能体子进程。`Spec` 携带工作目录 `Cwd`、续接句柄 `Resume`、原生分叉标记 `Fork`、截断锚点 `ResumeAt`、只读标记 `ReadOnly`、设置 `Settings`（模型、模式、Plan 与自定义选项）、进程级环境变量 `Env`、每会话身份环境变量 `SessionEnv`、进程合用分组键 `Pool`、每会话包装脚本路径 `SessionCLI` 以及持久化的会话级放行规则 `SessionAllows`。
  - `Interactive() []string`：声明打开该智能体原生交互界面的命令行。
- **`driver.Conn`**：
  - `Events() <-chan Event` 与 `Err() error`：输出归一化事件流；进程退出后关闭通道，`Err()` 返回退出原因。
  - `Send(in Input) error`：启动新轮次，`Input` 支持文本与附件列表（图片按各驱动字节与 MIME 上限内联 base64，其余文件以路径附加到正文）。
  - `Interrupt() error`：中断当前运行中的轮次。
  - `Answer(prompt, option, text) error`：回应批准、提问或计划卡片；若提示已在驱动侧失效返回 `ErrPromptNotPending`。
  - `Apply(s Settings) <-chan error`：在线更新模型、模式、Plan 或选项；若该项只能靠重启进程生效（如切换 Claude 扩展思考开关或 Antigravity 跳过权限模式），返回 `driver.ErrRestart`，由会话层自动重启并用原生句柄续接。
  - `Resumable() bool`：声明关闭本连接后能否凭原生句柄无损续接对话。
  - `Close() error`：关闭本会话连接（独占进程时终止子进程，合用进程时仅结束本会话）。

### 可选扩展接口

以下接口均定义在 `server/node/driver/driver.go`，由各驱动按自身协议能力选择性实现：

| 接口 | 挂载对象 | 方法 | 作用 | 实现方 |
|---|---|---|---|---|
| `Importer` | `Driver` | `Conversations(ctx, cwd)`、`Read(ctx, cwd, handle)` | 列出并回放智能体自管的历史会话 | `acp`、`pi` |
| `RateLimitReader` | `Driver` | `ReadRateLimits(ctx)` | 主动查询当前账号的订阅额度窗口 | `claude`、`codex`、`acp`（仅 Antigravity） |
| `Truncator` | `Driver` | `ResumePoint(cwd, handle, id)` | 查找被丢弃轮次前的原生续接锚点，供下次启动原地截断续接 | `claude` |
| `Sharer` | `Driver` | `Shares()` | 声明该智能体是否支持在同一个进程内托管多个会话 | `codex`、`acp`（仅 Antigravity） |
| `Tasks` | `Conn` | `StopTask(id)`、`TaskOutput(id)` | 停止后台任务并读取尾部输出 | `claude`、`codex` |
| `Steerer` | `Conn` | `Steer(in Input)` | 轮次进行中直接插话而不中断当前轮次（不可插话时可返回 `ErrSteerQueue` 退回排队） | `claude`、`codex`、讨论室 `Conn` |
| `WatchReceiver` | `Conn` | `DeliverWatch(callbacks)` | 会话处于 `RUNNING` 时直接消费 watch 回调，不必等轮次空闲 | 讨论室 `Conn` |
| `Forker` | `Conn` | `Fork(ctx) (string, error)` | 在活跃会话上原地分叉并返回新原生句柄 | `codex` |
| `Rollbacker` | `Conn` | `Rollback(ctx, numTurns)` | 原生回退最近 `numTurns` 轮（用于消息编辑与撤回） | `codex` |

注：Claude 的分叉通过启动参数 `--resume <id> --fork-session` 实现，Pi 通过 `--fork <path>` 实现，不走 `Forker` 接口；不支持 `Steerer` 的驱动在插话时由会话层先中断当前轮次再重发。

## 四种内置驱动实现

节点在 `server/node/settings.go` 的 `factories()` 中注册驱动工厂：`claude`、`codex`、`pi`、`acp.Agents` 中的全部内置 ACP 智能体，以及 `NodeSettings.custom_agents` 里的自定义 ACP 智能体；所有驱动的可执行文件路径均可在节点设置中覆盖。

### `claude`（`server/node/driver/claude/`）

Claude 驱动直接启动 `claude` CLI 并通过 stdio 双向通信，复用 Claude Agent SDK 底层的 stream-json 与控制协议：

- **启动参数**：`claude -p --output-format stream-json --verbose --input-format stream-json --permission-prompt-tool=stdio --include-partial-messages --thinking-display summarized`，并按 `Spec` 附加 `--model`、`--effort`、`--settings '{"fastMode":...}'`、`--permission-mode`、`--thinking disabled`、`--session-id` / `--resume` / `--fork-session` / `--resume-session-at`；只读会话额外附加 `--disallowedTools Edit,Write,NotebookEdit`。发出用户消息时附带由条目 ID 推出的确定性 UUID，截断后经 `Truncator.ResumePoint` 找到锚点并用 `--resume-session-at` 原地续接。
- **控制协议**：驱动发出的 `control_request` 涵盖 `initialize`、`get_settings`、`set_model`、`set_permission_mode`、`apply_flag_settings`、`interrupt`、`stop_task` 与 `get_usage`；CLI 反向发来的 `control_request` 涵盖工具审批 `can_use_tool` 与表单询问 `elicitation`，均经 `control_response` 回应。轮次中插话使用带 `priority: "now"` 的用户消息帧。
- **后台子代理续写**：主 `result` 到达时若仍有后台子代理（`TASK_KIND_AGENT` 且 `background=true`）在运行，驱动暂不发 `TurnEnded`；待子代理结束触发 `origin=task-notification` 续写且无存活后台子代理时才结轮并累加用量。后台 shell 任务不阻塞结轮。
- **root 运行分支**（`server/node/driver/claude/catalog.go`）：Claude Code 在 root 身份下默认拒绝跳过权限检查。驱动通过 `asRoot = os.Geteuid() == 0` 识别 root 环境；此时 `bypassPermissionsAvailable()` 仅在进程或会话环境变量设置 `IS_SANDBOX=1` 或真值 `CLAUDE_CODE_BUBBLEWRAP`（`1`/`true`/`yes`/`on`）时才暴露 `bypassPermissions` 模式并附加 `--allow-dangerously-skip-permissions`，否则自动隐藏该模式。

### `codex`（`server/node/driver/codex/`）

Codex 驱动拉起 `codex app-server`，经共用包 `server/node/driver/rpc` 在 stdio 上收发不带 `"jsonrpc"` 字段的 JSONL JSON-RPC 消息：

- **会话握手与轮次**：依次调用 `initialize`、通知 `initialized`、读取 `config/read`，再执行 `thread/start` 或 `thread/resume`。发消息走 `turn/start`，插话走 `turn/steer`，中断走 `turn/interrupt`，在线修改设置走 `thread/settings/update`，分叉走 `thread/fork`，消息编辑与撤回走 `thread/revert`。
- 计划模式下，驱动将 `item/tool/requestUserInput` 和带 `delivery: "async"` 与 `questions` 的助手消息都显示为问答卡片。异步提问期间 Codex 可继续工作。提交时驱动通过 `turn/steer` 把回答发回提问的轮次，跳过或轮次结束后卡片关闭。
- 速度档位取自当前提供方的 `serviceTiers`，结合 Codex 的功能开关和管理策略筛选。旧版本缺少该字段时读取 `additionalSpeedTiers`。Fast 使用 `priority`，Ultrafast 使用 `ultrafast`。实际处理速度取决于上游服务。
- **权限模式映射**（`server/node/driver/codex/settings.go`）：提供四种模式：`read-only`（只读沙箱、`untrusted`）、`default`（`workspace-write`、`on-request`）、`auto`（`workspace-write` + `auto_review` 审核员）、`full-access`（`danger-full-access` + 细粒度放行策略，保留 MCP elicitation 提示）。
- **后台任务**：仅后台 shell 命令声明 `Task.stoppable = true`，可通过 `Tasks` 接口停止和读输出。
- Codex 内置子代理在父会话的时间线里各有一张卡片。点开可查看子线程上报的步骤和回复。轮次结束后，展开该轮的工作记录可找到卡片。旧节点漏记的卡片可从本机保留的 Codex 记录中恢复任务说明和最终回复。
- **进程合用**（`server/node/driver/codex/host.go`）：实现 `driver.Sharer`（`Shares() = true`）。`spec.Pool` 非空时按 `(Pool, ReadOnly, 排序后的 Env)` 共用一个 `codex app-server` 宿主进程；每会话身份变量（`TRIZANO_SESSION`、`TRIZANO_SESSION_TOKEN`）连同 `TRIZANO_CLI`、`TRIZANO_SOCKET`、`TRIZANO_NODE` 不进进程环境，而是在 `thread/start` 和 `thread/resume` 时经 `config.shell_environment_policy.set` 按对话注入。Codex 的沙箱按对话生效，各对话写权限彼此隔离；关闭合用对话时若轮次仍在运行先发 `turn/interrupt`，再调 `thread/unsubscribe`。

### `pi`（`server/node/driver/pi/`）

Pi 驱动直接对接 Pi 原生 JSONL RPC（`pi --mode rpc --no-themes`），而不经 ACP 桥接，从而完整保留用户的 `~/.pi/agent/` 配置、扩展、技能与提示词模板，不做侵入式修改：

- **安装与更新**：通过 `npm i -g @earendil-works/pi-coding-agent` 安装。Pi 无强制自更新器；短命能力探测时传入 `--no-session --offline`，避免写出会话文件或在探测时轮换 OAuth token。
- **三种权限模式**：Pi 本身没有内置权限模式，Trizano 在其上提供三档模式：
  - `default`（`MODE_LEVEL_FULL_ACCESS`，完全放行）：原样启动 Pi，不注入任何扩展，完全沿用用户原有配置与插件。
  - `ask`（`MODE_LEVEL_ASK`，逐项询问）：读类工具（`read`、`grep`、`find`、`ls`）直接放行，修改文件和执行命令前弹出审批。
  - `read-only`（`MODE_LEVEL_READ_ONLY`，只读模式）：直接拦截 `edit`/`write`，其余非只读工具（如 `bash`）走确认流程以便由节点只读策略把关。
- **守卫扩展**：内置守卫扩展源码位于 `server/node/driver/pi/guard.js`，节点启动时落盘到 `<root>/pi/trizano-guard.js`（`ensurePiGuard`）。该扩展**仅在 `ask` 和 `read-only` 模式下**经 `-e`（配合环境变量 `TRIZANO_PI_MODE`）挂载；`default` 模式下完全不挂载。用户自有 Pi 扩展发出的交互提示照常弹出。
- **续接、分叉与导入**：续接使用 `--session <path>`，分叉使用 `--fork <path>`；`driver/pi/import.go` 实现 `driver.Importer`，直接只读扫描磁盘上的 Pi JSONL 会话文件，无需启动子进程。

### `acp`（`server/node/driver/acp/`）

ACP 驱动实现 Agent Client Protocol v1 客户端，与 `codex` 共用 `server/node/driver/rpc`（ACP 发送 `"jsonrpc": "2.0"`），用于接入所有支持 ACP 的编码智能体。

内置注册表定义在 `server/node/driver/acp/acp.go` 的声明式 `Agents` 切片中：

| 智能体 ID | 显示名称 | 安装方式 | 启动命令 | 禁用自动更新 / 关键环境与参数 |
|---|---|---|---|---|
| `antigravity` | Antigravity | Antigravity CLI（`agy`） | `agy acp` | `AGY_CLI_DISABLE_AUTO_UPDATE=true`；自动用 `--add-dir` 挂载 `<root>/orch/` |
| `opencode` | OpenCode | OpenCode CLI（`opencode`） | `opencode acp` | `OPENCODE_CLIENT=acp`、`OPENCODE_ENABLE_QUESTION_TOOL=false` |
| `copilot` | GitHub Copilot | GitHub Copilot CLI（`copilot`） | `copilot --acp` | 启动前清除 `COPILOT_ALLOW_ALL`（`-COPILOT_ALLOW_ALL`） |
| `kimi` | Kimi Code | `npm i -g @moonshot-ai/kimi-code` | `kimi acp` | `KIMI_CODE_NO_AUTO_UPDATE=1`；映射 `plan`/`yolo`/`auto` 权限级别 |
| `grok` | Grok Build | `npm i -g @xai-official/grok` | `grok --no-auto-update agent stdio` | `--no-auto-update`；尾部 `Subcommand: ["agent","stdio"]` 使 `--permission-mode plan` 与 `--add-dir` 位于 `agent` 之前；`yolo` 通过 `SessionMeta: {"yoloMode": true}` 启用 |
| `omp` | oh-my-pi | GitHub Releases 单二进制 `omp` 或 `bun i -g @oh-my-pi/pi-coding-agent` | `omp acp` | 无通用禁更环境变量；注入 `PI_NO_PTY=1`、支持 `--add-dir`，探测时附带 `--session-dir <probeDir>` |
| `hermes` | Hermes Agent | 官方安装脚本或社区 npm 封装 `npm i -g hermes-agent` | `hermes acp` | 无通用禁更环境变量（npm 桥支持 `HERMES_NPM_AUTO_SETUP=0`）；`ask` 与 `workspace_session` 标为 `AUTO`，`session` 为 `FULL_ACCESS` |
| `zcode` | ZCode | 安装官方 ZCode 桌面版和 Node.js 22+，再执行 `npm i -g zcode-acp-server` 安装第三方桥接器 [william0wang/zcode-acp](https://github.com/william0wang/zcode-acp) | `zcode-acp-server server` | 桥接器无自更新；注入 `ZCODE_ACP_REMOTE=0`、`ZCODE_ACP_RUNTIME=node`；`Interactive()` 启动 `zcode-acp` |

实现要点：

- **声明式 `acp.Agent` 字段**：各智能体的差异收编为 `acp.Agent` 的声明式字段（`Subcommand`、`InteractiveArgs`、`Env`/`ProbeEnv`、`ProbeSessionDirFlag`、`AddDirFlag`、`LaunchModes` 含启动参数与 `SessionMeta`、`ModeLevels`、`AllowedImageTypes`、`InputTokensExcludeCache`、`Shares`、`SessionOpenMeta`），驱动内部不按智能体 ID 分散特判。
- **会话打开与恢复**：`initialize` 后优先按能力选择 `session/resume`，其次 `session/load`（加载期间忽略历史回放 `session/update`，避免重复写入节点已持久化的条目）。恢复失败时，Hermes 提示用户在终端续接原会话，其他驱动发出警告并调用 `session/new`。
- **权限、表单与通知**：客户端不声明文件系统和终端代理能力，智能体使用自有工具，需要授权时发 `session/request_permission`（及可选 `elicitation` 表单）映射为 `Prompt` 卡片；轮次结束或中断时按协议取消未决请求。驱动同时声明 `session.notices` 渲染 `notice` 通知，并在空闲自主轮次结束时自动封口流式条目（Kimi 的 `usage_update`、Grok 的顶层 `_x.ai/session_notification` `turn_completed`）。
- **配置协商**：解析 `configOptions`（`category` 或 `id` 为 `model`/`mode`/`thought_level`/`thinking`/`model_config` 等，兼容旧版 `models`/`modes`），通过 `driver.Catalog` 与 `driver.Selection` 动态更新可用目录。
- **Grok 只读计划模式**：在 `--permission-mode plan` 下，模型写完计划会反向发起 `_x.ai/exit_plan_mode` 请求；驱动回复 `{"approved": false, "abandoned": false}`，使会话保持在只读计划模式并正常结束本轮而不挂起。
- **Antigravity 专项适配**：自动将 `<root>/orch/` 目录经 `--add-dir` 传入沙箱以便直接调用 `"$TRIZANO_CLI"`，支持通过 `systemPrompt.append` 注入编排指引，提供 `dangerously-skip-permissions` 模式（切换时返回 `ErrRestart` 以重启并续接），也是目前唯一打开 `Shares: true`（进程合用）的内置 ACP 智能体。合用时，会话专属包装脚本目录 `<root>/orch/s/<会话 id>/` 会通过 `additionalDirectories` 挂入沙箱，`systemPrompt.append` 会告知它用该包装路径代替 `"$TRIZANO_CLI"`（且禁止读取或打印包装脚本与令牌），`conn.cliPath` 也切为 `spec.SessionCLI` 供权限自动放行识别。需要注意 Antigravity 的沙箱是进程级的，合用同一个 `agy acp` 进程的会话之间不隔离。

### 智能体进程合用（`acp/pool.go`、`codex/host.go`）

主流编码智能体 CLI 单个常驻进程往往占用数百 MB 内存。实现 `driver.Sharer` 的驱动可以让多个会话合用同一个智能体进程：

- **范围设置（`NodeSettings.agent_pool_scope`）**：在 Web / 桌面端的 **设置 → 智能体** 中按机器配置（安卓端暂无此设置项）：
  - `AGENT_POOL_SCOPE_NONE`（不合用）：每个会话独占一个进程。
  - `AGENT_POOL_SCOPE_REPO`（同一个仓库，默认）：同一个 Git 仓库的主工作区与所有 worktree（经 `git.CommonDir` 判定）归为一组；不在 Git 仓库里的目录按规范化路径分组。
  - `AGENT_POOL_SCOPE_ALL`（全部）：该节点上符合条件的会话全部合用，不区分工作目录。
- **支持范围**：目前 **Antigravity**（`acp`）和 **Codex**（`codex`）打开；Claude Code 和 Pi 的协议不支持单进程多会话；其余内置 ACP 智能体与自定义 ACP 智能体因未实测，默认 `Shares = false` 不合用。
- **分组与消息分发**：智能体、启动模式（ACP `launchMode`）、只读与否（`ReadOnly`）、合用范围给出的分组值（`Spec.Pool`）及进程级环境全部相同的会话进入同一个进程宿主（`host`）。合用进程以 `orch/` 目录（`TRIZANO_SOCKET` 所在目录）为工作目录（未传 `TRIZANO_SOCKET` 时 ACP 退用 `os.TempDir()`，Codex 退用 `spec.Cwd`）。每个宿主只有一条 stdout 读取协程，按会话 ID（ACP 的 `sessionId`、Codex 的 `threadId`）把通知与反向请求投递到各会话自己的不设上限队列，避免单个慢会话堵住兄弟会话；不带会话/线程 ID 的取消或已决通知（`$/cancel_request`、`serverRequest/resolved`）按已记录的 `requestId` 找归属。
- **生命周期与上限**：关闭单个会话只结束本会话（ACP 运行中先发 `session/cancel` 再发 `session/close`；Codex 有活跃轮次先发 `turn/interrupt` 再发 `thread/unsubscribe`）。因为两种智能体关会话都不退内存，最后一个会话离开后宿主宽限 `pooledIdleGrace = 30 秒` 无新会话才退出；单个宿主累计接过 `maxPooledSessions = 16` 个会话后即退休、不再接新会话，最后一个会话离开后立刻退出。宿主进程退出时，其上所有会话同时收到退出事件。
- **实测内存效果（Linux，真实消息）**：
  - `agy` 1.5.25：每会话独立进程约 340 MB，单进程 4 个跑过消息的会话共 **308 MB**（RSS）。
  - `codex` 0.172.0：4 个跑过消息的会话合用 1 个 `codex app-server` 占 **269 MB**（PSS），4 个独立进程合计 **473–720 MB**（PSS，其中 4 个空对话进程 473 MB、都跑过消息约 620–720 MB）。

### 共用 JSON-RPC 层（`server/node/driver/rpc/rpc.go`）

`rpc.Peer` 封装了行分隔双向 JSON-RPC：用原子递增 ID 配对请求与应答、把对端主动发来的请求和通知分发给 `rpc.Handler`，并在子进程退出或上下文取消时立即唤醒挂起调用（返回 `rpc.ErrExited` 或 `ctx.Err()`）。对于 CLI 偶发打印到 stdout 的非 JSON 噪声行或迟到响应，`Dispatch` 会记录调试日志并跳过，不会误杀存活会话。

## 能力探测与订阅额度查询

模型列表、思考力度、Fast / 速度档位、权限模式与斜杠命令一律从 CLI 实时探测，不写死在客户端或节点中。

### 能力探测（各驱动 `probe.go`）

节点管理器（`server/node/session/manager.go`）在启动及刷新时异步调用各驱动的 `Probe(ctx)`，按 CLI 版本缓存目录，最长有效期为 `catalogMaxAge = 1h`。空目录和带警告的目录在 1 分钟后可重新探测。手动刷新时，`ListAgents` 先返回缓存和各智能体的 `catalog_refreshing` 状态，`AgentsChanged` 陆续推送结果。默认探测超时为 `claude` 20 秒、`codex` 15 秒、`acp` 45 秒。

- **Claude**（`server/node/driver/claude/probe.go`）：在临时目录起短命无持久化进程（`--no-session-persistence --strict-mcp-config --settings '{"disableAllHooks":true}' --permission-mode default`），并发发送 `initialize` 和 `get_settings`，提取模型、思考力度、Fast、Ultracode、扩展思考开关及斜杠命令。
- **Codex**（`server/node/driver/codex/probe.go`）：起短命 `codex app-server`，依次调用 `model/list`（含分页）、`config/read`、`account/read`、可选 `collaborationMode/list` 与技能列表，映射模型的 `reasoningEffort`、`serviceTier`、是否支持 Plan 模式及未登录提醒。
- **Pi**（`server/node/driver/pi/probe.go`）：在临时目录起短命离线 RPC 进程（`pi --mode rpc --no-themes --no-session --offline`），依次查询 `get_state`、`get_available_models` 与 `get_commands`，同时保留用户原有扩展、技能与提示词模板。
- **ACP**（`server/node/driver/acp/probe.go`）：在持久化的探针目录启动进程，调用 `initialize` 与 `session/new`（收到错误码 `-32000` 时报告需登录警告）；若有 `model` 配置项，会在 30 秒 `learnBudget` 内依次切换各模型读取其专属选项，最后恢复默认模型并调用 `session/delete` 或 `session/close` 清理探针会话。

### 订阅额度查询

驱动可选择实现 `driver.RateLimitReader`，由节点端的单 owner 协程 `rateLimits`（`server/node/rate_limits.go`）统一管理快照：

- **Claude**（`server/node/driver/claude/rate_limits.go`）：复用 `probeControl` 发送 `initialize` + `get_usage` 获取 5 小时、7 天、按模型配额及月度额外用量；运行中会话收到 `rate_limit_event` 时被动合并更新。
- **Codex**（`server/node/driver/codex/rate_limits.go`）：起短命 `codex app-server` 调用 `account/read` + `account/rateLimits/read`；API Key 计费账号标为 `USAGE_BILLED`；运行中会话收到 `account/rateLimits/updated` 时被动更新。
- **Antigravity**（`server/node/driver/acp/rate_limits.go`）：运行 `agy usage --json`（agy 1.5.24 起提供），每个模型组（如 Gemini、Claude 与 GPT）各有 5 小时和每周两个窗口，窗口名写作「组名 · 时长」；`agy usage` 不报账号邮箱，节点从 agy 保存的登录信息里读 `id_token_email`：macOS 经 `/usr/bin/security` 读钥匙串条目 `gemini`/`antigravity`，Windows 读凭据管理器目标 `gemini:antigravity`，其余读 `~/.gemini/antigravity-cli/antigravity-oauth-token`。客户端据此把同一账号跨节点合并；读不到邮箱时按节点区分。只有 antigravity 用一个包了一层的驱动类型实现该接口，其他 ACP 智能体不读额度。
- **刷新时机**：仅在节点启动、轮次结束、收到被动事件或客户端调用 `UsageService.GetRateLimits(refresh=true)` 时更新，不做后台定时轮询；单次读取超时 20 秒，失败时保留上次窗口并置 `ERROR` 状态。

## 原生 TUI（`Interactive()`）

打开智能体原生终端界面并非独立驱动，而是复用节点终端服务（`TerminalService.CreateTerminal`）实现的「智能体终端」。会话管理器调用 `driver.Interactive()` 获取命令（如 `["claude"]`、`["codex"]`、`["pi"]`、`["agy"]`、`["opencode"]`、`["copilot"]`、`["kimi"]`、`["grok"]`、`["omp"]`、`["hermes"]` 或 `["zcode-acp"]`），在工作区 PTY 中直接启动原生 TUI，与普通 shell 终端共用最近 256 KiB 输出快照、WebSocket 桥接以及 Unix 下的 tmux 持久化能力。详见 [节点内部机制](Node-Internals-zh.md) 与 [日常使用](Daily-Use-zh.md)。

## 原生会话发现与导入

Trizano 允许将节点本机在面板外启动过的历史对话导入为普通的、可继续续聊的 Trizano 会话，实现在 `server/node/session/discover.go`：

- **发现（`DiscoverNativeSessions`）**：
  - **Claude Code、Codex 与 Pi**：直接只读扫描磁盘 transcript（`~/.claude/projects/*/*.jsonl`、`~/.codex/sessions/**`，以及经 `driver/pi/import.go` 扫描的 `~/.pi/agent/sessions/**`），匹配规范化后的工作区路径，不启动任何子进程；文件最近 3 秒内有写入时会标记活跃状态。
  - **ACP 智能体**：并行调用已启用且实现 `driver.Importer` 的驱动的 `Conversations(ctx, cwd)`，经 `session/list` 拉取列表并在会话层按工作区路径过滤。未声明 `list` 与 `loadSession` 能力或尚未登录的智能体不返回条目。
- **导入与增量刷新（`ImportNativeSession`）**：
  - 首次导入时，Claude/Codex 解析本地 transcript、ACP 经 `driver.Importer.Read` 执行 `session/load` 并复用同一套事件归一化逻辑得到历史 `Item` 列表，随后在节点库中创建一条绑定 `native_handle` 的普通 `IDLE` 会话；之后用户发送新消息即可直接通过原生句柄续接对话。
  - 若目标原生会话已经导入过且请求携带 `refresh=true`，节点要求该会话当前不在运行中，重新读取原生历史后仅把 `sess.index` 中尚不存在的新条目追加进时间线、递增 `rev` 并推送 `ItemsChanged` 事件，实现增量同步。

## 空闲回收

为避免长期运行的节点被历史会话或委派子会话耗尽内存、进程数与 inotify 句柄，`session.Session`（`server/node/session/session.go`）内置两级空闲定时器：

- **时间线内存回收（`timelineIdle = 2 分钟`）**：节点启动时仅加载会话元数据，时间线按需从 SQLite 载入内存；无存活智能体进程的会话若 2 分钟无访问，会释放内存中的时间线条目（列出会话、置顶、归档、快照、`GetItemDetails` 与 `SearchItems` 走轻量 `look()` 通道，不会唤醒时间线）。
- **驱动的工具表在轮次结束时清理**：各驱动为了把后续更新合并进同一条工具条目，各有一张按 id 存完整条目的表（`acp`、`claude`、`pi` 的 `c.tools`，`codex` 的 `c.items`）。一轮结束时删掉已到终态的条目，只留还在运行的工具（跨轮的后台命令之后还会收到更新）和子智能体的父工具（任务类，后台子智能体的步骤靠它归属）；`codex` 的表里还有文本、思考和审批提示，流式未结束的和仍待回答的保留。这样长时间运行的连接不再攥着每一次工具调用的完整输出。
- **智能体进程回收（`agentIdle = 10 分钟` / `nonResumableAgentIdle = 30 分钟` / `childAgentIdle = 30 秒`）**：当会话空闲（非 `RUNNING`、无运行中后台任务、无待回答批准或提问、无排队消息或待处理插话/编辑、未在 watch 其他会话、且非进行中讨论室参与者）时，可续接的连接（已拿到 `native_handle` 且 `Conn.Resumable()` 为真）闲置 10 分钟关闭，不可续接的连接保持 30 分钟；委派子会话在轮次结束且 watch 回调投递给父会话后，宽限 30 秒关闭进程。关闭连接同时让时间线休眠；下次发消息自动按 `native_handle` 重新拉起，并经 `Spec.SessionAllows` 带回节点侧保留的会话级放行规则。

## 事件归一化、Diff 生成与工具摘要形态

驱动层把底层 CLI 输出翻译为 `driver.Event`，会话 actor 完成归一化、封顶、摘要、合批、持久化与广播（`server/node/session/session.go`、`tool_output.go`）：

1. **驱动事件类型**：`Upsert`（新增或整体替换条目）、`Delta`（向指定条目追加流式文本）、`Handle`（持久化原生续接句柄）、`Catalog`/`Selection`（更新目录与当前选中项）、`Context`（上下文窗口占用）、`TaskUpdate`、`Commands`、`RateLimits`、`TurnEnded`（结轮并汇总 token/费用/吞吐率）。
2. **Diff 生成（`server/node/driver/diff`）**：`diff.Unified(path, before, after)` 先裁掉前后相同的行（前后相同直接返回空串），中间部分用编辑距离上限 `myersMaxD = 1000` 的 Myers O(ND) 算法（最坏 `int32` 回溯切片约 4 MiB，超限退化为仅替换裁后的中间段），输出标准多 hunk unified diff：每处改动上下各留 3 行上下文，hunk 头带真实行号（整文件输入如 Antigravity 和 Codex 新增/删除对应文件行号，片段输入如 Claude 对应片段内行号）。
3. **工具入参清理与输出封顶（`capToolItem`）**：会话入口把单条工具输出封顶在 256 KiB（保留头 32 KiB + 省略标记 + 尾 224 KiB），按行内 diff 补算 `FileChange.additions`/`deletions`；当编辑类条目已带 `file_changes` 明细，或命令类条目已带非空 `shell.command` 时，不再存储冗余的 `ToolCall.input`。
4. **工具摘要形态**：终态工具输出超过 2 KiB（`TOOL_KIND_TASK` 任务类除外）时，条目只保留头尾各 1 KiB（`output`、`output_tail`）并写总字节数 `output_total_bytes`；单文件改动 diff 超过 16 KiB 时拿掉正文并记录 `diff_bytes`；运行中的工具不做摘要。醒着的会话内存和事件流只持摘要形态，完整内容存在节点 SQLite 的 `item_details` 表中（见 [节点内部机制](Node-Internals-zh.md) 与 [事件同步](Event-Sync-zh.md)）。
5. **统一 `Item` 模型**（`proto/trizano/node/v1/item.proto`）：每个条目带会话内唯一 `id`、所属 `turn`、创建时间及可选 `parent_tool_id`（用于把原生子代理内部步骤归属到父工具调用下）；`body` 为 `UserMessage`、`AssistantText`、`Reasoning`（流式结束时节点自动补算思考耗时 `duration`）、`ToolCall`（含 `ShellDetail`、`FileChangesDetail`、`SubagentDetail`）、`Prompt`（工具批准、提问、计划）、`TodoList`、`Notice`、`TurnEnd` 以及讨论室专用条目。
6. **待办来源**：每轮最多一条 `TodoList`，随变化原地更新。Claude 用 `TaskCreate` / `TaskUpdate` 逐条改任务，节点不把这两个工具显示成工具行，而是在每次调用返回后读回 CLI 存的 `<配置目录>/tasks/<会话 id>/*.json`（配置目录取 `CLAUDE_CONFIG_DIR`，默认 `~/.claude`），按编号整份展示，所以 `--resume` 之后列表也完整；子代理的 `TodoWrite` 不覆盖主会话的待办。Codex 来自 `turn/plan/updated`，ACP 智能体来自标准 `plan` 更新，Antigravity 另有自带的 `update_steps` 工具（每次传完整列表）也转成待办。
7. **50ms 流式攒批**：`Delta` 文本不会逐字广播，而是暂存在内存缓冲中，最多攒 `streamWindow = 50ms` 后按条目合并成一条 `ItemDelta` 事件发送；若期间收到非 `Delta` 事件或外部请求则立即刷出，确保流式增量与 `rev` 顺序严格一致。

## 自定义 ACP 智能体（设置页配置）

任何支持标准 ACP 的 CLI 都可以在 Web 或桌面端的**设置 → 智能体**中直接添加，无需改代码。保存后写入节点的 `NodeSettings.custom_agents`，节点会立即通过 ACP 探测其模型、模式与斜杠命令：

- **ID**：唯一标识，仅支持小写字母、数字和短横线（`[a-z0-9-]+`），不能与内置智能体 ID 冲突，同时也用作 `#智能体` 委派标识。
- **名称（Title）**：客户端展示名称。
- **命令（Command）**：`PATH` 中的可执行文件名或绝对路径。
- **参数（Args）**：启动参数，每行一个（留空表示无参数）。
- **环境变量（Env）**：额外环境变量，每行一项，格式为 `KEY=VALUE`。

已知局限：

- **权限级别推断**：自定义智能体没有专属 `ModeLevels` 映射表，权限级别只能按模式 ID 的通用规则推断（`server/node/driver/acp/config.go` 中的 `modeLevel()`）。
- **讨论室只读保障**：由于无法确知自定义智能体的模式语义或底层是否强制拦截写操作，讨论室的只读不一定能保证。当只读参与者解析出的模式既不是 `READ_ONLY` 也不是 `ASK`（含级别未知）时，讨论室仍会创建会话并在时间线上发出一条 `WARNING` 提示。
- **安卓端限制**：安卓端可以正常使用已配置的自定义 ACP 智能体，但暂不支持新增或编辑（需在 Web 或桌面端设置页操作）。
- **进程合用**：自定义 ACP 智能体默认 `Shares = false`（不合用进程），因为任意 CLI 的多会话并发与沙箱隔离未经实测。

## 如何接入一个新的内置 ACP 智能体

只要目标 CLI 实现了标准 ACP（stdio JSON-RPC 2.0）且需要内置支持（如自定义模式级别、启动参数或品牌图标），接入通常只需修改少量注册代码：

1. **注册 ACP 智能体条目**：在 `server/node/driver/acp/acp.go` 的 `Agents` 切片中新增一项 `Agent`（填写 `ID`、`Title`、`Command`、`Args` 以及按需配置 `Subcommand`、`InteractiveArgs`、`Env`、`ProbeEnv`、`ProbeSessionDirFlag`、`AddDirFlag`、`LaunchModes`、`ModeLevels`、`InputTokensExcludeCache` 等声明式字段）。`server/node/settings.go` 的 `factories()` 会自动遍历 `acp.Agents` 生成驱动工厂，跨节点 `#node/agent` 识别也直接从已注册驱动派生，无需改动路由或 proto。
2. **核对模式级别与用量口径（按需）**：
   - 若该智能体的模式实际行为与 `server/node/driver/acp/config.go` 中 `modeLevel()` 的默认规则不一致，在 `Agent.ModeLevels` 中显式映射，以便委派与只读讨论室正确选模。
   - 若该智能体在 `session/prompt` 返回的 `usage.inputTokens` 不含缓存 token 且未提供 `totalTokens`，设置 `Agent.InputTokensExcludeCache: true`。
3. **补充客户端品牌图标（可选）**：Web 端在 `web/src/components/AgentIcon.tsx`、安卓端在 `android/app/src/main/kotlin/top/onemolchuan/code/ui/AgentBrand.kt` 为该 ID 添加图标；未添加时会回退到按 ID 哈希配色的首字母徽章。
4. **重新构建与测试**：按 [开发指南](Development-zh.md) 重新构建 `trizano-h3`（含 `bin/dist/*`）并验证 `Probe`、对话、审批与导入流程。
