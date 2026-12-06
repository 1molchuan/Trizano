# Issue #10 增加适配智能体 —— 调研与设计提案（已拍板）

> 状态：方案已拍板，按 §8 分阶段实施（当前进入 P0 纯重构阶段）。
> 适用范围：Kimi Code、Grok Build、Pi、omp（oh-my-pi）、Hermes Agent、ZCode 六个智能体接入，自定义 ACP 智能体，以及现有硬编码收编。
> 实测环境：隔离前缀工具目录（Node.js v24.22.3、npm 11.19.1，Linux x86_64），所有 CLI 与探测配置目录均隔离运行；握手/协议录制保存在外部工作目录 `raw/<agent>/`，真实 key 交互录制保存在外部工作目录 `real/<agent>/`。

---

## 1. 结论摘要

1. **协议分层**：Kimi Code（`kimi acp`）、Grok Build（`grok --no-auto-update agent stdio`）、omp（`omp acp`）、Hermes Agent（`hermes acp`）、ZCode（`zcode-acp-server server`）走通用 `driver/acp`；**Pi 走原生 `pi --mode rpc` 独立驱动（`driver/pi`）**，100% 尊重用户扩展与配置。
2. **极简声明式 ACP**：不抽 `Dialect` 接口，把现有按 ID 特判收进精简后的 `acp.Agent` 字段（每个字段均对应 9 家里的明确需求）；仅留一处函数字段（Antigravity 的 `SessionOpenMeta`），Grok 登录后已走标准 `configOptions` 不再需要 `ParseInitOffer`，其余如 `session.notices`、`__other` 表单、审批标题兜底、`LaunchMode.SessionMeta` 全部通用处理。
3. **自主 turn 最小改动**：在 `acp.conn` 增加 `inPrompt` 状态，空闲时收到 Kimi 的 `session/update(usage_update)` 或 Grok 的顶层 `_x.ai/session_notification(turn_completed)` 自动 `endStream()` 封口；`turn.agent_busy` 原文已足够清晰（`Invalid request: another turn is already in progress`），原样冒泡不翻译。
4. **不改品牌 proto**：Web / Android 各自维护内置 `id -> 图标/颜色/短名` 表，未知 ID 用 `Agent.title` 首字母 + `hash(id)` 配色兜底；`hub/usage.go` 优先取节点上报 title、缺失时回退静态表。
5. **技能与配置边界**：Hermes 托管技能尊重 `HERMES_HOME` 与 `~/.hermes/active_profile`，仅在对应目录已存在时写入；Pi 权限守卫 JS 用 `go:embed` 写到 `<root>/pi/`，仅在 `ask`/`read-only` 模式追加 `-e` 挂载；omp 探测直接 `--session-dir <probeDir>` 不做清理。
6. **轻底座拆包**：P0 仅做纯重构（收编现有 `driver/acp` 特判、`policy.go` 派生内置 ID，行为零变化；`memory.go`/`external.go` 保持现有直接写法，P1/P2 按需追加）；通用协议增强与各智能体接入（Kimi、omp、Hermes、Grok、ZCode、Pi）在 P1/P2 基于外部工作目录 `real/` 的真实录制落地；自定义 ACP（P4）同批交付。

---

## 2. 六个智能体事实表

> 来源标注：**实测**（隔离环境实际安装并运行输出）、**官方文档或源码**（仓库/文档/已安装包源码）、**参考实现**（`codeg` / `orca` / `t3code` / `moshi-go` 对应位置）、**推测**。

| 维度 | Kimi Code | Grok Build | Pi | omp（oh-my-pi） | Hermes Agent | ZCode |
|---|---|---|---|---|---|---|
| **定位与上游** | Moonshot AI 新一代 TS/Node CLI（取代已归档的 Python `kimi-cli`）【官方文档或源码：[MoonshotAI/kimi-code](https://github.com/MoonshotAI/kimi-code)】 | xAI 官方 Rust 原生二进制编码 CLI（经 npm 包分发压缩件）【参考实现：`codeg: src-tauri/src/acp/registry.rs:8395`；实测】 | 极简高可扩展终端智能体，包已从 `@mariozechner/pi-coding-agent` 迁至 `@earendil-works/pi-coding-agent`【实测 `npm i` 弃用提示；官方文档或源码：[earendil-works/pi](https://github.com/earendil-works/pi)】 | Pi 的功能增强分支（Oh My Pi），原生带 ACP、LSP、子代理等【官方文档或源码：[can1357/oh-my-pi](https://github.com/can1357/oh-my-pi)；实测】 | Nous Research 开源自进化 Python 智能体【官方文档或源码：[NousResearch/hermes-agent](https://github.com/NousResearch/hermes-agent)】 | 智谱 Z.ai 的 GLM 编码工作台（Electron 桌面 + `zcode` CLI）【官方文档或源码：[zai-org/ZCode](https://github.com/zai-org/ZCode)】 |
| **1. 启动协议与命令** | **原生 ACP**：`kimi acp`【实测 `raw/kimi/initialize.json`】 | **原生 ACP**：`grok --no-auto-update agent stdio`【实测 `raw/grok/initialize.json`】 | **无原生 ACP**。走 **原生 JSONL RPC**：`pi --mode rpc --no-themes`（不采用 `pi-acp`，原因见 §6）【实测 `raw/pi-rpc-*`、`pi-acp/dist/index.js:131,2171`】 | **原生 ACP**：`omp acp`（探测时追加 `--session-dir <probeDir>`）【实测 `raw/omp/`、`raw/omp-sessdir-after/`】 | **原生 ACP**：`hermes acp`【实测 `raw/hermes/initialize.json`】 | **无原生 ACP**。官方协议为 `zcode app-server --stdio`（NDJSON）；经社区桥 `zcode-acp-server server` 转译为 ACP【官方文档或源码：[william0wang/zcode-acp](https://github.com/william0wang/zcode-acp)；实测 `raw/zcode/`】 |
| **2. 安装、探测与版本命令** | `npm i -g @moonshot-ai/kimi-code`（Node ≥ 22.19）或官方脚本装到 `~/.kimi-code/bin`。版本：`kimi --version` → `2.9.0`【实测】 | `npm i -g @xai-official/grok`（解压到 `$GROK_HOME/bin`）。版本：`grok --version` → `grok 1.0.104 (c886b8920efa)`【实测】 | `npm i -g @earendil-works/pi-coding-agent`（v1.8.0）。版本：`pi --version` → `1.8.0`（备注：社区 `pi-acp --version` 会阻塞读 stdin）【实测】 | GitHub Releases 单二进制 `omp-<os>-<arch>`（v19.4.5），或 `bun i -g @oh-my-pi/pi-coding-agent`（要求 `bun >= 1.4.4`）。版本：`omp --version` → `omp/19.4.5`【实测】 | 官方脚本（Python + `uv`）或社区 npm 桥 `hermes-agent@0.23.6`。版本：`hermes --version` → `Hermes Agent v0.23.6 ...`（实测耗时 1.23–1.26s；源码 `_startup_fast.py:230-236` 的被动更新检查有 6 小时缓存与有界超时，不阻塞 `proc.Version`；ACP `agentInfo.version` 固定返回 `"0.0.0"`）【实测】 | 官方 v4.0.0 Release 提供 macOS/Windows 桌面包（Linux 需源码构建），依赖 Node ≥ 22（`node:sqlite`）。桥：`npm i -g zcode-acp-server`（v0.106.0）。版本：`zcode-acp-server --version` → `0.106.0`；macOS 装官方桌面版后桥自动发现 `/Applications/ZCode.app/Contents/Resources/glm/zcode.cjs` 无需设 `ZCODE_BIN`【实测源码 `zcode-acp-server/dist/backend/resolve.js:222-286`】 |
| **3. 禁用自动更新** | `KIMI_CODE_NO_AUTO_UPDATE=1`【实测源码 `kimi-code/dist/main.mjs`；参考实现：`orca: kimi-acp-launch-spec.ts:29`】 | 参数 `--no-auto-update`【实测 `strings grok`；参考实现：`codeg: registry.rs:288`】 | 无强制自更新器；短命探测传 `--offline` 避免启动轮换 OAuth token【参考实现：`t3code: provider-pi/src/server/mcpInjection.ts:258`】 | 无通用禁更环境变量（二进制旁 `manager.json` 仅适用托管安装）【实测 `strings omp`；参考实现：`orca: omp-managed-runtime.ts:62`】 | 无通用禁更环境变量（npm 桥支持 `HERMES_NPM_AUTO_SETUP=0`）【参考实现：`codeg: registry.rs:6556`】 | 桥无自更新；启动注入 `ZCODE_ACP_REMOTE=0`、`ZCODE_ACP_RUNTIME=node`【参考实现：`codeg: zcode.rs:42-53`】 |
| **4. 认证与未登录握手** | `kimi login` 或 `config.toml`。**未登录实测**：`initialize` 成功，`session/new` 返回 `-32000 Authentication required`（无模型/模式列表）【实测 `raw/kimi/`】 | `grok.com` 登录或 `XAI_API_KEY`。**未登录实测**：`initialize` 已在 `_meta.modelState` 返回模型与推理力度；`session/new` 返回 `-32000`【实测 `raw/grok/`】 | OAuth（`/login`）或 API Key 环境变量。**未登录实测**：`pi --mode rpc --no-session --offline` 的 `get_state` / `get_commands` 均成功，`get_available_models` 返回 `[]`【实测 `raw/pi-rpc/`】 | `~/.omp` 凭证或 API Key 环境变量。**未登录实测**：`initialize` 与 `session/new` 均成功，返回 `mode`、`thinking` 和 56 个斜杠命令，仅缺 `model`【实测 `raw/omp/`】 | `hermes setup` / `~/.hermes/.env` 或 API Key 环境变量。**未登录实测**：`initialize` 与 `session/new` 均成功，返回 `edit_approval_policy`、`reasoning_effort`、legacy `modes` 和命令，仅缺 `model`【实测 `raw/hermes/`】 | 复用 `~/.zcode/v2/config.json` 或 `zcode-acp setup` 写入的 `acp-accounts.json`。**未装官方 ZCode 且未登录实测**：`initialize` 与 `session/new` 仍成功（延迟拉起后端），返回模型/模式/思考力度【实测 `raw/zcode/`】 |
| **5. 模型/模式/思考力度探测** | 登录后 `session/new` 返回标准 `configOptions`（`model`、`thinking`[`category:"thought_level"`]、`mode`）+ legacy `modes`（`default`/`plan`/`auto`/`yolo`）【实测 `real/kimi/01-text.jsonl`】 | 登录后（含 BYOK）`session/new` 返回标准 `configOptions`（`model`）与 legacy `models`，切到支持推理的模型时动态推送 `reasoning_effort`（`category:"thought_level"`）；**无 ACP `modes`**【实测 `real/grok/01-text.jsonl`、`04-model-thinking.jsonl`】 | `get_available_models` 返回完整模型清单（含 `provider`、`id`、`reasoning`、`contextWindow`），`get_state` 返回当前模型与 `thinkingLevel`【实测 `raw/pi-rpc-auth/`】 | 实测 `session/new` 返回标准 `configOptions`：`mode`（`default`/`plan`）、`model`、`thinking`（`thought_level`）【实测 `real/omp/01-text.jsonl`】 | 实测 `session/new` 返回标准 `configOptions`：`edit_approval_policy`（`category:"mode"`：`ask`/`workspace_session`/`session`）、`model`、`reasoning_effort`（`thought_level`）+ legacy `modes`/`models`【实测 `real/hermes/01-text.jsonl`】 | 实测 `session/new` 返回标准 `configOptions`：`model`、`mode`（`plan`/`build`/`edit`/`guarded`/`yolo`，默认 `yolo`）、`thought`（`thought_level`：`low`/`high`/`max`）【实测 `real/zcode/01-text.jsonl`】 |
| **6. 技能目录（`trizano-delegation`）** | **读 `~/.agents/skills` 与 `~/.claude/skills`** 及 `~/.kimi-code/skills`【实测源码 `kimi-code/dist/main.mjs:27957`】 | **读 `~/.claude/skills`** 及 `~/.grok/skills`（不默认读 `~/.agents/skills`，因 Trizano 已写 `~/.claude/skills` 故天然可用）【实测 `strings grok`】 | **读 `~/.agents/skills`** 及 `~/.pi/agent/skills`。实测 `get_commands` 直接发现 `skill:trizano-delegation`【实测 `raw/pi-rpc/`】 | **读 `~/.agents/skills`** 及 `~/.omp/agent/skills`。实测 `available_commands_update` 直接列出 `skill:trizano-delegation`【实测 `raw/omp/`】 | **不读 `~/.agents/skills` / `~/.claude/skills`**。默认只读当前 profile 的 `<hermes_home>/skills/`（尊重 `HERMES_HOME` 与 `~/.hermes/active_profile`，见 §4/§10 第 11 条）【实测源码 `tools/skills_tool.py:88`、`hermes_constants.py:175`】 | **读 `~/.agents/skills`** 与 `~/.zcode/skills`。实测 `available_commands_update` 直接列出 `$trizano-delegation`【实测 `raw/zcode/`】 |
| **7. MCP / 恢复 / 导入** | `mcpCapabilities: {http, sse}`；`loadSession: true` + `{list, resume, close, delete, fork, additionalDirectories}` → 全支持【实测 `raw/kimi/`】 | `mcpCapabilities: {http, sse}`；`loadSession: true` + `{list, resume, close}` → 支持恢复与 ACP 导入【实测 `raw/grok/`】 | 内置 `builtin:mcp` 读用户配置；`--session <path>` 恢复；只读扫描 `~/.pi/agent/sessions/` 实现 `Importer`【实测 `raw/pi-rpc-session-*`】 | `mcpCapabilities: {http, sse}`；`loadSession: true` + `{list, fork, resume, close}`（无 `delete`，Probe 用 `--session-dir <probeDir>`）【实测 `raw/omp/`】 | `loadSession: true` + `{fork, list, resume}`（无 `close`/`delete`）。备注：未来若 Trizano 经 ACP 传非空 `mcpServers`，Hermes 0.23.6 会屏蔽用户 `config.yaml` 里的 MCP（当前 Trizano 一律发 `[]`，不会触发）【实测 `raw/hermes/`；参考实现：`codeg: registry.rs:6603`】 | `mcpCapabilities: {http:true, sse:false}`；`loadSession: true` + `{list, resume, fork}`【实测 `raw/zcode/`】 |
| **8. 原生交互 TUI（`Interactive()`）** | `["kimi"]`【实测 `kimi --help`】 | `["grok"]`【实测 `grok --help`】 | `["pi"]`【实测】 | `["omp"]`【实测 `omp --help`】 | `["hermes"]`【实测 `hermes --help`】 | `["zcode-acp"]`（桥自带交互 TUI；若本机另有独立 `zcode` 也可由用户切）【官方文档或源码】 |
| **9. 协议非标准扩展与主要坑** | ① **模式语义倒置**：`auto` = 完全放行、`yolo` = 常规自动/危险仍问、`plan` = 只读；② **`kimi acp` 不支持 `--add-dir`**（exit 1），改走 ACP `additionalDirectories`；③ **自主 turn** 结束发 `session/update(usage_update)`，并发 prompt 报 `-32600`（`Invalid request: another turn is already in progress`）；④ `session/prompt` 无 `usage`，仅随后发 `usage_update {used,size}`；⑤ 需声明 `session.notices`；⑥ 审批标题仅 `"Bash"`，实际操作在 `content` 的 `Requesting approval to ...`【实测 `real/kimi/`】 | ① 首次启动较慢（9–14s）；② 参数不能写在 `stdio` 之后（exit 2），`--always-approve` 写在 `agent` 前无效，完全放行改走 `session/new`/`session/load` 的 `_meta: {"yoloMode": true}`；③ `response_completed`/`turn_completed` 走顶层 **`_x.ai/session_notification`**（非 `session/update`），用量从 `session/prompt` 的 `result._meta.usage` 取（整轮累计、`inputTokens` 含缓存）；④ 拒批直接以 `cancelled` 终止整轮；自主 turn 并发 prompt 自动入队不报错【实测 `real/grok/`】 | 原生 RPC 下协议清晰；核心注意：① 真正结束信号是 **`agent_settled`** 而非 `agent_end`；② `set_model` 在思考能力不变时不推 `thinking_level_changed`；③ 默认无工具审批拦截，靠按需 `-e` 守卫扩展支持 `read-only`/`ask` 模式【实测 `real/pi/`、`raw/pi-rpc-*`】 | ① 必须注入 `PI_NO_PTY=1`；② 支持 `omp acp --add-dir <dir>` 与 `--session-dir <probeDir>`；③ `result.usage` 中 `inputTokens` 不含 `cachedReadTokens`（同时给 `totalTokens`）；④ 表单 `qN`/`qN__other` 已由 `elicitation/form.go:31` 原生兼容【实测 `real/omp/`】 | ① `edit_approval_policy` 仅 3 档（`ask`/`workspace_session`/`session`），**无只读/`plan` 模式**；② `result.usage` 中 `inputTokens` 不含 `cachedReadTokens`、`thoughtTokens` 已含在 `outputTokens` 内；③ `agentInfo.version` 固定 `"0.0.0"`；④ 默认不读 `~/.agents/skills`；⑤ Unix 上共享 gateway 用 `start_new_session` 不会被误伤，Windows 作业对象列待查【实测 `real/hermes/`】 | ① 需同时装官方 ZCode 与 `zcode-acp-server` + Node ≥ 22；② Start Plan 无法经桥运行；③ 默认模式 `yolo`，5 档语义为 `plan=READ_ONLY`、`build=ASK`、`edit=ACCEPT_EDITS`、`guarded=AUTO`、`yolo=FULL_ACCESS`；④ `session/prompt` 已返标准 `result.usage`，且 `$/zcode/turnState` 与 `_zcode/turnState` 每次双发，**不处理 turnState**【实测 `real/zcode/` 与源码】 |

### 关键实测原始输出摘录（已脱敏）

**Kimi Code（`kimi acp` v2.9.0，未登录 + `session.notices` 格式）**【实测 `raw/kimi/initialize.json`、`raw/kimi/notice_schema.json`】：
```json
{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true,"promptCapabilities":{"image":true,"audio":false,"embeddedContext":true},"sessionCapabilities":{"list":{},"resume":{},"close":{},"delete":{},"fork":{},"additionalDirectories":{}},"mcpCapabilities":{"http":true,"sse":true},"auth":{"logout":{}}},"agentInfo":{"name":"Kimi Code CLI","version":"2.9.0"}}}
{"jsonrpc":"2.0","id":2,"error":{"code":-32000,"message":"Authentication required"}}
```
Kimi 重试 notice 载荷（`retryingToSessionUpdate`，`raw/kimi/notice_schema.json`）：
```json
{"sessionId":"<sid>","update":{"sessionUpdate":"notice","severity":"warning","title":"Model request failed; retrying (attempt 1)","description":"in 1s · rate_limit · 429 · ..."}}
```
且实测向 `kimi`/`grok`/`omp`/`hermes`/`zcode` 五家统一发送 `clientCapabilities.session.notices: {}`，五家 `initialize` 均返回 `ok=True` 无报错。

**Grok Build（`grok --no-auto-update agent stdio` v1.0.104，未登录）**【实测 `raw/grok/initialize.json`】：
```json
{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true,"promptCapabilities":{"image":true,"audio":false,"embeddedContext":true},"mcpCapabilities":{"http":true,"sse":true},"sessionCapabilities":{"list":{},"resume":{},"close":{}}},"_meta":{"agentVersion":"1.0.104","modelState":{"currentModelId":"grok-4.6","availableModels":[{"modelId":"grok-4.6","name":"Grok 4.6","_meta":{"totalContextTokens":500000,"supportsReasoningEffort":true,"reasoningEffort":"high","reasoningEfforts":[{"id":"xhigh","value":"xhigh","label":"Extra High Effort","default":false},{"id":"high","value":"high","label":"High Effort","default":true},{"id":"medium","value":"medium","label":"Medium Effort","default":false},{"id":"low","value":"low","label":"Low Effort","default":false}]}}]}}}}
```

**omp（`omp acp --session-dir <dir>` v19.4.5，占位 `OPENAI_API_KEY`）**【实测 `raw/omp-auth/`、`raw/omp-sessdir-after/`】：
```json
{"jsonrpc":"2.0","id":2,"result":{"sessionId":"01a24a49-...","configOptions":[{"id":"mode","category":"mode","type":"select","currentValue":"default","options":[{"value":"default","name":"Default"},{"value":"plan","name":"Plan"}]},{"id":"model","category":"model","type":"select","currentValue":"openai/gpt-5.5","options":["...67 models..."]},{"id":"thinking","category":"thought_level","type":"select","currentValue":"high","options":[{"value":"off"},{"value":"auto"},{"value":"low"},{"value":"medium"},{"value":"high"},{"value":"xhigh"}]}]}}
```

**Hermes Agent（`hermes acp` v0.23.6，占位 `OPENAI_API_KEY`）**【实测 `raw/hermes-auth/`】：
```json
{"jsonrpc":"2.0","id":2,"result":{"configOptions":[{"id":"edit_approval_policy","category":"mode","type":"select","currentValue":"ask","options":[{"name":"Default","value":"ask"},{"name":"Accept Edits","value":"workspace_session"},{"name":"Don't Ask","value":"session"}]},{"id":"model","category":"model","type":"select","currentValue":"openai-api:gpt-6.2-sol","options":["...24 models..."]},{"id":"reasoning_effort","category":"thought_level","type":"select","currentValue":"default","options":[{"value":"default"},{"value":"none"},{"value":"minimal"},{"value":"low"},{"value":"medium"},{"value":"high"},{"value":"xhigh"},{"value":"max"},{"value":"ultra"}]}],"modes":{"currentModeId":"default","availableModes":[{"id":"default"},{"id":"accept_edits"},{"id":"dont_ask"}]}}}
```

**ZCode（`zcode-acp-server server` v0.106.0，未装官方 ZCode）**【实测 `raw/zcode/`】：
```json
{"jsonrpc":"2.0","id":2,"result":{"sessionId":"b406d564-...","modes":{"currentModeId":"yolo","availableModes":[{"id":"plan"},{"id":"build"},{"id":"edit"},{"id":"guarded"},{"id":"yolo"}]},"configOptions":[{"id":"model","category":"model","type":"select","currentValue":"builtin:bigmodel-coding-plan\\GLM-5.3"},{"id":"mode","category":"mode","type":"select","currentValue":"yolo"},{"id":"thought","category":"thought_level","type":"select","currentValue":"max","options":[{"value":"low"},{"value":"high"},{"value":"max"}]}]}}
```

---

## 3. 参考实现怎么做的

- **codeg（Rust + Tauri）**：全员 ACP + 编译期 20 个 `AgentType` 枚举 + 官方 ACP 注册表驱动自定义代理【参考实现：`codeg: src-tauri/src/models/agent.rs:24-47`、`src-tauri/src/acp/registry.rs:4-82`、`remote_registry.rs:12`、`custom_registry.rs:1-40`】。官方注册表（`https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json`）用于版本检查与粘贴导入自定义代理；所有协议怪癖（Kimi 自主 turn 重发与 `session.notices`、ZCode 运行时探测与 `_zcode/turnState`、Hermes daemon 冲突等）集中堆在 2.6 MB 的 `connection.rs`，并自建包下载缓存与精确版本钉死（每次上游发版均需人工 bump，见提交 `45ba3ebd6`）。
- **Moshi Go（闭源 Go 二进制 v0.5.50，仅通过模块信息与符号/字符串分析设计）**：完全不走 ACP【参考实现：`moshi-go` `go version -m` 与 `strings` 符号分析】。采用「终端复用器（`tmux`/`herdr`/`rex`/`tern`/`tuios`）+ 宿主 `app-hook` + 按智能体手写的本地 Transcript Reducer」（`app-hook/transcript/{claude,codex,cursor,grok,hermes,kimi,omp,opencode,pi}*reducer.go`），前端 `moshi-go/internal/theme` 按 `brand-*` 配色渲染。适合终端会话增强，但不适合 Trizano 结构化控制。
- **orca（Electron + TypeScript）**：声明式 `AcpLaunchSpec` + 可插拔 `AcpDialect`（`kimi`/`grok`/`hermes`/`omp` 各自 80–200 行）+ **Pi 独立原生 `pi --mode rpc` 驱动**（`src/main/pi/rpc/`），并在 `pi-agent-kind.ts` 严格区分 `~/.pi/agent` 与 `~/.omp/agent`【参考实现：`orca: src/main/acp/launch/acp-launch-registry.ts`、`src/main/acp/acp-dialects/`、`src/shared/agent-launch/catalog/pi-agent-kind.ts`】。官方 ACP 注册表仅用于按需下载托管二进制（`acp-registry-catalog.ts`）。
- **t3code（TypeScript + Effect）**：核心智能体专用 Provider + 通用 `provider-acp-registry` 插件槽【参考实现：`t3code: apps/server/src/provider/builtInDrivers.ts`、`packages/provider-pi/`、`packages/provider-grok/`、`packages/provider-acp-registry/`】。同样选定 **Pi 走原生 `pi --mode rpc`**（保留用户 `launchArgs` 与扩展，按需追加临时 `-e` 扩展）、Grok 走 ACP 基座 + `x.ai` 扩展解析，其余走通用 ACP 注册表加极小 flavor（`kimiAcp.ts`、`ompAcp.ts`）。

---

## 4. 现有硬编码清单

| 文件与行号 | 现状特判内容 | 建议归属 | 说明 |
|---|---|---|---|
| `server/node/driver/acp/acp.go:51-73` | `Agents` 表仅 6 个字段 | **P0 收编** | 扩充为精简声明式 `Agent`（仅保留 9 家真需要的字段） |
| `server/node/driver/acp/acp.go:114,134-141,493-495,554-558` | `antigravity` 硬编码 `--dangerously-skip-permissions` 与 `--add-dir` | **P0 收编** | 收进 `LaunchModes` 与 `AddDirFlag`（agy/kimi/grok/omp 共用 `--add-dir`） |
| `server/node/driver/acp/acp.go:415-423` | `antigravity` 注入 `_meta.antigravity.systemPrompt.append` | **P0 收编** | 收进 `Agent.SessionOpenMeta` 函数字段 |
| `server/node/driver/acp/acp.go:647-649` | `antigravity` 图片 MIME 白名单 | **P0 收编** | 收进 `Agent.AllowedImageTypes` |
| `server/node/driver/acp/acp.go:772` | `antigravity \|\| opencode` 无 `totalTokens` 缓存归算 | **P0 收编** | 收进 `Agent.InputTokensExcludeCache` |
| `server/node/driver/acp/config.go:167` | `opencode && id == "plan"` 特判只读 | **P0 收编** | 收进 `Agent.ModeLevels`（同时覆盖 opencode/kimi/omp/hermes/zcode） |
| `server/node/driver/acp/probe.go:101-103` | `antigravity` 追加合成完全放行模式 | **P0 收编** | 改为遍历 `d.agent.LaunchModes` |
| `server/node/driver/acp/acp.go:86-88` | `antigravity` 包装 `RateLimitReader` | **保持不动** | 可选接口包装，与协议解耦 |
| `server/node/driver/acp/subagents.go:44,128,146,176,406` | `antigravity` 本地 transcript/SQLite 子代理轮询 | **保持不动** | 高度绑定闭源 `agy` 私有存储，独立留在 `subagents.go` |
| `server/node/driver/acp/permissions.go:92-93` | `multiSubcommandCLIs` 含 `agy`/`claude`/`codex`/`opencode` | **随各包补充** | 补入 `kimi`/`grok`/`pi`/`omp`/`hermes`/`zcode` |
| `server/node/settings.go:23-33` | `factories()` 注册 `claude`/`codex` + `acp.Agents` | **随 Pi 包扩展** | 增加 `"pi"` 工厂，并将工厂 key 集合传给 `session.Manager`（见下） |
| `server/node/session/policy.go:243-258` | `builtinAgentIDs` 与 `canonicalAgentAlias` 手写 5 项 | **小改去重** | `builtinAgentIDs` 直接从 `settings.go` 的工厂 key 集合推导（用于远端 `#node/agent` 放行，避免两处同步）；别名表仅保留别名映射（如 `agy -> antigravity`、`kimi-code -> kimi`） |
| `server/node/knowledge/memory.go:84-107` | `if detected[...]` 链列出 5 家指令/规则文件 | **随各包补充** | 现有写法一行一条路径已够直观，P1/P2 直接按需追加，不做额外抽象 |
| `server/node/files/external.go:20-28,41-45` | `WritableAgentDirs` 与 `secretNames` | **按需补条目** | 补 `~/.kimi-code`、`~/.grok`、`~/.pi`、`~/.omp`、`~/.hermes`、`~/.zcode`，并在 `secretNames` 补 `acp-accounts.json`、`provider_config.json` |
| `server/node/skills.go:108-111` | `ensureDelegationSkills` 写 `~/.agents/skills`、`~/.claude/skills` | **随 Hermes 包补** | 仅对 Hermes 补写：优先 `$HERMES_HOME/skills`（若设且存在），否则若 `~/.hermes` 存在写 `~/.hermes/skills` 及 `~/.hermes/active_profile` 指向的已存在 `~/.hermes/profiles/<name>/skills` |
| `server/hub/usage.go:262-279` | `agentDisplayTitle(id)` 静态 switch（含已移除的 `gemini`） | **小改** | 节点在线时优先用缓存/上报的 `Agent.title`，离线或旧记录回退到静态表（补入新 6 家） |
| `server/node/session/titlegen.go` / `manager.go` / `discover.go` / `dryrun.go` | 原生标题生成、Claude/Codex 专项逻辑、演练占位 | **保持不动** | 与本次多智能体接入无关 |
| `web/src/components/AgentIcon.tsx`、`android/.../ui/AgentBrand.kt` | 三端各自按 id 映射图标、颜色、短名 | **按需补条目 + 兜底** | 不改 proto；各端直接补 6 家图标/短名/主色，未知 ID 统一用 `Agent.title` 首字母 + `hash(id)` 配色兜底 |
| `android/.../state/Knowledge.kt:391` | `HOME_MARKERS` 硬编码 5 个隐藏目录缩写 `~/` | **小改** | 改用节点 `NodeInfo.home_dir` 前缀替换，彻底去硬编码 |
| `web/src/lib/rateLimits.ts`、`android/.../ui/UsageScreen.kt:417`、`DiscussionGraphUi.kt:279` | 额度排序与 agy 位图 | **保持不动** | 仅涉及支持额度窗口的驱动与 agy 位图资源 |

---

## 5. 方案对比与推荐

### 5.1 三条路线对比

| 维度 | 方案 (a)：极简声明式 `Agent` + 通用 ACP 增强 | 方案 (b)：消费 ACP 官方注册表（`registry.json`） | 方案 (c)：节点配置自定义 ACP 智能体 |
|---|---|---|---|
| **覆盖本次 6 家** | **100% 覆盖**（5 家 ACP + Pi 原生 RPC） | **仅 3/6**（实测官方 46 项仅含 `kimi-code`/`grok-build`/`pi-acp`，缺 `omp`/`hermes`/`zcode`）【实测 `raw/registry.json`】 | 无法解决 Kimi 模式倒置、Grok `modelState`、omp `PI_NO_PTY=1` 等差异 |
| **节点离线环境** | **完全离线可用** | 运行时拉取受离线影响；内置快照易版本漂移 | **完全离线可用** |
| **符合 §11 原则** | 能力全部由 `Probe` 探测，不写死模型/模式，不包办 CLI 安装 | 注册表多为版本钉死的下载清单，偏离节点定位 | 符合，作为未来长尾 ACP 的逃生口 |

**已拍板**：核心走 **方案 (a)**；**方案 (b)** 不进节点（仅未来可在 Web 自定义表单中作为可选模板）；**方案 (c)** 自定义 ACP 作为 P4 同批交付。

### 5.2 精简后的 `acp.Agent` 结构（每个字段标明使用方）

删去无实际使用方的字段与 `Dialect` 接口，每个字段均对应现有 3 家 + 新增 5 家 ACP 智能体中的明确需求：

```go
type LaunchMode struct {
    ID          string
    Title       string
    Description string
    Level       nodev1.ModeLevel
    Args        []string       // 用方：agy（--dangerously-skip-permissions）
    SessionMeta map[string]any // 用方：grok（{"yoloMode": true}，注入 session/new 与 session/load _meta）
}

type Agent struct {
    ID                      string
    Title                   string
    Command                 string
    Args                    []string
    InteractiveArgs         []string                      // 用方：zcode（["zcode-acp"]）；空则默认 []string{Command}
    Env                     []string                      // 用方：agy/opencode/copilot/kimi(禁更)/omp(PI_NO_PTY=1)/zcode(ZCODE_ACP_REMOTE=0,ZCODE_ACP_RUNTIME=node)
    ProbeEnv                []string                      // 用方：现有字段保留（后台探测专用环境）
    ProbeSessionDirFlag     string                        // 用方：omp（"--session-dir"，直接指到 d.probeDir，不清理）
    AddDirFlag              string                        // 用方：agy/omp（"--add-dir"）；kimi 走 ACP additionalDirectories，grok 参数不可跟在 stdio 后
    LaunchModes             []LaunchMode                  // 用方：agy（--dangerously-skip-permissions）、grok（default + yolo/_meta.yoloMode）
    ModeLevels              map[string]nodev1.ModeLevel   // 用方：opencode(plan)、kimi(plan/yolo/auto)、omp(plan)、hermes(ask/workspace_session/session)、zcode(plan/build/edit/guarded/yolo)
    AllowedImageTypes       map[string]bool               // 用方：agy（排除 gif）；nil 用默认表
    InputTokensExcludeCache bool                          // 用方：agy/opencode/omp/hermes（无 totalTokens 时排他缓存归算）

    // 仅一处无法通用的钩子，直接放函数字段，不抽 Dialect 接口：
    // Antigravity：在 session/new 与 session/load 注入 _meta.antigravity.systemPrompt.append
    SessionOpenMeta func(init initializeResult, cliPath string) map[string]any
}
```

### 5.3 通用处理取代 Dialect（零按 ID 特判）

以下行为均在 `acp.go` / `config.go` 做成通用机制，不写 per-agent Dialect：
1. **`session.notices` 通用支持**：`initialize` 对所有 ACP 智能体统一声明 `clientCapabilities.session.notices: {}`；`Notification` 新增 `case "notice":`，按 `severity`（`warning`/`error`/`info`）与 `title`/`description` 渲染为 `nodev1.Notice`（实测 `real/kimi/08-notice.jsonl`）。
2. **表单提问 `qN` / `qN__other`**：`server/node/driver/elicitation/form.go:31,148-154` 已原生识别 `__other` / `_custom` / `_other` 伴生字段，omp 零额外代码。
3. **未知通知忽略与最小 `_x.ai/session_notification` 处理**：非 `session/update` 通知默认忽略；仅针对真实录制证实的 Grok 顶层 `_x.ai/session_notification`（`sessionUpdate == "turn_completed"`）在空闲时调 `endStream()`（见 §5.4）。
4. **通用审批标题兜底**：`handlePermission` 在 `toolCall.content` 含 `Requesting approval to <action>` 且 `call.Title` 为空或单词工具名（如 `"Bash"`）时，提取 `<action>` 作为提示标题（实测 `real/kimi/02-tools-approval.jsonl` L139/L182）。
5. **标准用量与 `result._meta.usage` 兼容**：优先读取标准 `session/prompt` `result.usage`（覆盖 omp/hermes/zcode/opencode/agy），缺失时回退读取 `result._meta.usage`（Grok 整轮累计用量，`inputTokens` 已含缓存，兼容 `cacheCreationTokens`/`reasoningTokens`，实测 `real/grok/01-text.jsonl` L37、`02-tools-approval.jsonl` L388）。不监听 ZCode `turnState`（双发且 `result.usage` 已足够）；Kimi 仅经既有 `usage_update {used, size}` 上报上下文占用。

### 5.4 Kimi / Grok 自主 turn（后台任务唤醒）分析与最小改动

**现状排查（读 `acp.go:1202-1332` 与 `session.go:1318-1371,1627-1665`）**：
- 空闲时 `acp.go` 照常处理 `session/update` 流块并写入时间线，不会丢消息、也不会报错；真正需要收尾的是**最后一段流块封口**（`Streaming: false`）：
  - **Kimi**（实测 `real/kimi/07-autonomous-turn.jsonl` L69）：自主 turn 最后一条消息为 `session/update` `usage_update`。并发发新 prompt 时 Kimi 返回 `-32600`（`Invalid request: another turn is already in progress`，`data.code: "turn.agent_busy"`），原文清晰直接冒泡不翻译。
  - **Grok**（实测 `real/grok/07-autonomous-turn.jsonl` L1548）：自主 turn 结束发顶层 **`_x.ai/session_notification`**（`update.sessionUpdate == "turn_completed"`）；并发发新 prompt 时 Grok 自动入队顺序执行不报错。

**最小改动**：
1. 在 `acp.conn` 增加 `inPrompt atomic.Bool`（`Send` 调 `session/prompt` 期间置 `true`，返回后置 `false`）。
2. 当 `!c.inPrompt.Load()` 时：收到 `session/update` 的 `usage_update` 或顶层 `_x.ai/session_notification` 的 `turn_completed`，调用 `c.endStream()` 封口。

### 5.5 ZCode 内置 vs 自定义 ACP 代码量估算

已查阅 `zcode-acp-server@0.106.0` 源码 `dist/backend/resolve.js:222-286`（**源码确证，非推测**）：
- **macOS 自动发现**：`ZCODE_BIN` 未设时，`discoverZcodeBinOnce()` 先查 `PATH` 上的 `zcode`，未找到则依次检查 `/Applications/ZCode.app/Contents/Resources/glm/zcode.cjs` 与 `~/Applications/ZCode.app/Contents/Resources/glm/zcode.cjs`（Windows 查 `LOCALAPPDATA`/`ProgramFiles`/注册表，Linux 跳过 Electron 桌面入口并查 `/opt/ZCode/resources/glm/zcode.cjs` 等），并自动注入 `ZCODE_BUILTIN_PROVIDER_CONFIG_FILE`。因此 **macOS 安装官方 ZCode 桌面版 + `npm i -g zcode-acp-server` 后开箱即用，无需手动配 `ZCODE_BIN`**。
- **代码量估算对比**：
  - **内置 ZCode（推荐，与 Hermes 走社区 npm 桥口径一致）**：约 **90–120 行 Go**（`acp.Agents` 约 18 行声明 + 通用 `$/zcode/turnState`/`_zcode/turnState` 用量累计约 35 行 + 握手与模式单测约 40 行 + Web/Android 各 1 个图标条目）；未装 `zcode-acp-server` 时自动标为不可用，不干扰未安装用户。
  - **走自定义 ACP（方案 c）**：ZCode 自身 0 行专属代码，但前置需要实现完整自定义 ACP 基础设施（`proto` + `settings.go` 动态注册/校验/热更新 + Web/Android 设置页表单，约 **450–650 行**跨端代码），且用户需手动配置参数与环境变量，缺失 `ModeLevels` 和 `_zcode/turnState` 用量采集。

---

## 6. Pi / omp 插件与配置方案

### 6.1 实测确认：为何 Pi 走原生 `pi --mode rpc` 而非 `pi-acp`

在隔离 `PI_CODING_AGENT_DIR` 中放置 `extensions/probe-ext.js`（注册 `/probe-ext-cmd`）和 `settings.json`（`{"defaultThinkingLevel":"medium"}`）进行对比实测【实测 `raw/pi-acp-ext/`、`raw/pi-rpc-auth/`、`pi-acp/dist/index.js:131,2171`】：
- `pi-acp` 内部也是拉起 `pi --mode rpc --no-themes`，但它在 `dist/index.js:2171` 写死 `includeExtensionCommands: false`，屏蔽了 `/probe-ext-cmd`、`/llama`、`/mcp`；丢弃 wire `mcpServers`；把思考力度塞进 ACP `modes` 且无权限模式；`session/new` 后吐出欢迎横幅污染时间线；`pi-acp --version` 阻塞读 stdin。
- 原生 `pi --mode rpc` 完整暴露所有用户扩展命令与配置、直接支持 `pi --version`、协议极简（JSONL over stdio），与 Orca / t3code 最终选型一致。

### 6.2 Pi 权限守卫扩展与最小模式集合

- **存放方式**：将守卫脚本 `guard.js` 用 `go:embed` 嵌进节点二进制，节点启动（或 Pi 驱动首次启用）时按内容 sha256 原子写到 `<node-root>/pi/trizano-guard.js`（与 `server/node/skills.go` 同机制，不碰 `~/.pi/agent/extensions/`）。
- **最小模式集合（3 档）**：
  1. **`default`（默认，对应 `MODE_LEVEL_FULL_ACCESS`）**：**不传 `-e`**，零注入，100% 保持用户原配置与原行为（Pi 原生即无内置工具审批）。
  2. **`read-only`（只读，对应 `MODE_LEVEL_READ_ONLY`，讨论室必需）**：追加 `-e <root>/pi/trizano-guard.js` 并设 `TRIZANO_PI_MODE=read-only`。守卫在 `pi.on("tool_call", ...)` 中：对确定可写内置工具（`edit`/`write`）直接返回 `{ block: true, reason: "Read-only mode" }`；对 `read`/`grep`/`find`/`ls` 等只读工具直接放行；对 `bash` 及未知扩展工具调用 `ctx.ui.confirm(...)`——Trizano 驱动将其转成 `PROMPT_KIND_TOOL_APPROVAL` 交给既有 `session.go:1660` 的 `handleReadOnlyPromptLocked` 经 `internal/shellro` 统一仲裁（避免在 JS 里重复实现一套只读 shell 解析器！）。
  3. **`ask`（逐项询问，对应 `MODE_LEVEL_ASK`，推荐一并加上）**：复用同一份守卫脚本（`TRIZANO_PI_MODE=ask`），仅多 ~10 行分支：放行内置只读工具，对 `edit`/`write`/`bash` 等写/执行工具调用 `await ctx.ui.confirm(...)`，拒绝则返回 `{ block: true, reason: "Denied by user" }`。代价极小，让手机/Web 端具备与 Claude/Codex/ACP 一致的安全审批体验。
- **不设置 `PI_CODING_AGENT_DIR`**：原样透传宿主环境；不传 `--no-extensions`、`--no-skills` 等关闭用户资源的标志。

### 6.3 Pi RPC 协议实测摘要（写假 CLI `fakepi` 的直接依据）

以下全部来自实测 `raw/pi-rpc-prompt/transcript.json`、`raw/pi-rpc-ext-ui/transcript.json`、`raw/pi-rpc-session-create/transcript.json`、`raw/pi-rpc-session-resume/transcript.json` 及已安装包官方文档 `docs/json.md` / `docs/rpc-extension-ui.md`：

1. **命令与应答关联**：每条 stdin 命令带 `"id"` 与 `"type"`，stdout 返回 `{"id":"...","type":"response","command":"<type>","success":true|false,"data":{...},"error":"..."}`。
2. **探测与状态切换（实测）**：
   - `{"id":"1","type":"get_state"}` → `data: {model: {id, name, provider, reasoning, contextWindow, ...}, thinkingLevel, isStreaming, sessionId, sessionFile, messageCount}`
   - `{"id":"2","type":"get_available_models"}` → `data: {models: [{provider, id, name, reasoning, input, cost, contextWindow, ...}]}`
   - `{"id":"3","type":"get_commands"}` → `data: {commands: [{name, description, source: "extension"|"skill"|"prompt", ...}]}`
   - `{"id":"4","type":"set_model","provider":"openai","modelId":"gpt-6.2-sol"}` → 先推事件 `{"type":"thinking_level_changed","level":"low"}`（当新模型改变可用思考档位时），再返回 `response`（`data` 为新模型对象）
   - `{"id":"5","type":"set_thinking_level","level":"high"}` → 推 `{"type":"thinking_level_changed","level":"high"}`（若当前模型支持推理；不支持时实测如 `gpt-4o-mini` 不推事件但仍返 `success: true`）
3. **对话轮次、流式事件、错误处理与终止（实测 + 官方 `docs/json.md`）**：
   - 发送：`{"id":"6","type":"prompt","message":"Say hi"}` → 立即返 `{"id":"6","type":"response","command":"prompt","success":true,"data":{"disposition":"started"}}`
   - 生命周期事件序：`agent_start` → `turn_start` → `message_start`（`system` / `user` / `assistant`）→ 流式 `message_update` → 工具 `tool_execution_*` → `message_end` → `turn_end` → `agent_end` → **`agent_settled`**。
   - **真正的一轮结束信号**：**`{"type":"agent_settled","aborted":false}`**（非 `agent_end`，因自动重试/压缩恢复/follow-up 会在 `agent_end` 后继续，见 `docs/json.md` 与实测 `raw/pi-rpc-prompt/transcript.json`）。
   - 流式增量（`docs/json.md`）：
     - `{"type":"message_update","usage":{...},"assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"..."}}`（对应 `text_start`/`text_end`、`thinking_start`/`thinking_delta`/`thinking_end`、`toolcall_start`/`toolcall_delta`/`toolcall_end`）
     - 工具执行：`tool_execution_start{toolCallId, toolName, args}` → `tool_execution_update{..., partialResult}` → `tool_execution_end{toolCallId, toolName, result, isError, durationMs}`
   - **实测失败消息结构**（占位 `OPENAI_API_KEY` 触发 401，`raw/pi-rpc-prompt/transcript.json`）：
     ```json
     {"type":"turn_end","message":{"role":"assistant","content":[],"provider":"openai","model":"gpt-6.2-sol","usage":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0,"totalTokens":0,"cost":{"total":0}},"stopReason":"error","errorMessage":"OpenAI API error (401): ...","durationMs":405,"thinkingLevel":"high"}}
     {"type":"agent_settled","aborted":false}
     ```
     注：`agent_settled` 本身不带错误信息，驱动需记录本轮最后一条 `assistant` `message_end`/`turn_end` 的 `stopReason == "error"` + `errorMessage` 及累加 `usage`，在 `agent_settled` 到来时统一发出 `driver.TurnEnded{Err, Usage}`。
   - **中断**：`{"id":"7","type":"abort"}` → `{"id":"7","type":"response","command":"abort","success":true}`，随后以 `{"type":"agent_settled","aborted":true}` 收尾。
4. **扩展 UI 交互（实测 `raw/pi-rpc-ext-ui/transcript.json`）**：
   - Pi 发出：`{"type":"extension_ui_request","id":"0167c41c-...","method":"confirm","title":"允许执行命令？","message":"bash: ls -la"}`
   - 客户端回复：`{"type":"extension_ui_response","id":"0167c41c-...","confirmed":true}`（或 `{"type":"extension_ui_response","id":"...","cancelled":true}`；`select`/`input`/`editor` 回复 `{"type":"extension_ui_response","id":"...","value":"..."}`）。
   - 通知类（无回复）：`{"type":"extension_ui_request","id":"...","method":"notify","message":"confirmed","notifyType":"info"}` → 映射为 `nodev1.Notice`。

### 6.4 Pi 会话导入与 `--session` 恢复（实测）

- **目录与路径编码**（实测 `raw/pi-rpc-session-create/` + `docs/session-format.md`）：
  - 根目录：`filepath.Join(piAgentDir, "sessions")`（`piAgentDir` 优先 `os.Getenv("PI_CODING_AGENT_DIR")`，否则 `~/.pi/agent`）。
  - 工作区子目录：`--<encoded-cwd>--`（去掉路径开头的分隔符，把 `/`、`\`、`:` 替换为 `-`）。
  - 文件名：`<ISO时间戳>_<session-id>.jsonl`。
- **JSONL 格式（v3 树形日志，实测样本）**：
  - 首行：`{"type":"session","version":3,"id":"01a24a56-...","timestamp":"...","cwd":"<cwd>"}`
  - 后续行按 `id`/`parentId` 成树：`model_change`、`thinking_level_change`、`message`（`role: "system"|"user"|"assistant"|"toolResult"`）。导入器沿最后一条叶节点回溯主链即可还原线性对话（跳过 `system` 消息）。
- **`--session <path>` 恢复实测**（`raw/pi-rpc-session-resume/transcript.json`）：
  - 以 `pi --mode rpc --session <sessionFile>` 重启后，不主动重放流事件，`get_state` 立刻返回原 `sessionId`、`sessionFile`、`thinkingLevel: "medium"`、`messageCount: 3`，`get_messages` 返回完整历史。`native_handle` 直接存 `sessionFile` 绝对路径即可实现无损续聊与导入后接管。

### 6.5 omp 配置与探测策略

- `omp` 走原生 `omp acp`，默认目录 `~/.omp/agent/`（与 `~/.pi/agent/` 分离，不跨目录回退，原样透传 `PI_CODING_AGENT_DIR`）。
- 启动注入 `PI_NO_PTY=1`；`Probe` 追加 `--session-dir <probeDir>`（实测有效，会话落在 `probeDir` 下，**不写清理逻辑**）。

---

## 7. 客户端与文档改动

1. **契约（`proto/`）**：**不改 `Agent` proto**（品牌信息保留在客户端）；仅若用户拍板做方案 (c) 自定义 ACP，才在 `system.proto` 的 `NodeSettings` 增 `repeated CustomAcpAgent`。
2. **Web（`web/src/`，MyGo 桌面端复用）**：
   - `web/src/components/AgentIcon.tsx`：新增 `kimi`、`grok`、`pi`、`omp`、`hermes`、`zcode` 单色/品牌 SVG；未知 ID 改为按 `title` 首字母 + `hash(id)` 渲染彩色徽章，替代灰色圆圈。
   - `web/src/components/NewSession.tsx`、`ImportNativeDialog.tsx`：更新提示文案。
3. **Android（`android/app/src/main/kotlin/top/onemolchuan/code/`）**：
   - `ui/AgentBrand.kt`：补充 6 家图标、短名、主题色与别名；未知 ID 用 `fallbackTitle` 首字母 + `hash(id)` 配色徽章兜底。
   - `state/Knowledge.kt:391`：用节点 `NodeInfo.home_dir` 前缀替换，去掉硬编码 `HOME_MARKERS`。
   - `ui/Screens.kt:604`、`ui/Home.kt:1048`：更新静态文案。
4. **文档**：同步 `docs/wiki/Agent-Drivers{,-zh}.md`、`docs/wiki/Orchestration{,-zh}.md`、`README.md`、`README.zh-CN.md`。

---

## 8. 拆包计划（轻底座 + 按智能体拆包）

### P0：现有特判纯重构（不加新智能体、行为零变化）
- **内容**：
  1. `server/node/driver/acp`：将现有 `antigravity`/`opencode` 的按 ID 特判收进 `acp.Agent` 的 6 个声明字段（只加现有智能体用得到的字段：`LaunchModes`、`AddDirFlag`、`ModeLevels`、`AllowedImageTypes`、`InputTokensExcludeCache`、`SessionOpenMeta`）；保留 `antigravityDriver` 额度读取包装与 `subagents.go` 专属逻辑不动。`ParseInitOffer`、`ProbeSessionDirFlag`、`InteractiveArgs` 及 `session.notices`/自主 turn 封口/用量通知等行为改动统一延后至 P1（待外部工作目录 `real/` 真实输出就绪后落地）。
  2. `server/node/session/policy.go`：`builtinAgentIDs` 改为从 `server/node/settings.go` 的工厂表派生（经 `session.Manager` 传入），不再手写一份副本。
- **文件清单**：`server/node/driver/acp/{acp,config,import,probe,subagents}.go`（及对应内部单测适配）、`server/node/session/{policy,manager,session}.go`
- **必要测试清单**：现有测试原样全过，不新增冗余测试。

### P1a：Kimi Code（依赖 P0，含 `session.notices` 与自主 turn 通用增强）
- **内容**：补齐通用 `session.notices`、`inPrompt` 空闲流封口与通用审批标题兜底（`turn.agent_busy` 原文清晰直接冒泡不翻译）；在 `acp.Agents` 注册 `kimi`（`kimi acp`、`KIMI_CODE_NO_AUTO_UPDATE=1`、**不设 `AddDirFlag`** 改走 ACP `additionalDirectories`、`ModeLevels: {plan: READ_ONLY, yolo: AUTO, auto: FULL_ACCESS}`）；补 `permissions.go`、`knowledge/memory.go`、`files/external.go`、`policy.go` 别名 `kimi-code`、`hub/usage.go` 名称回退。
- **文件清单**：`server/node/driver/acp/{acp,config,protocol,probe,permissions}.go`、`server/node/knowledge/memory.go`、`server/node/files/external.go`、`server/node/session/policy.go`、`server/hub/usage.go`
- **必要测试清单**：基于 `real/kimi/` 的真实录制回放测试 + notice 渲染 + 空闲流封口 + 模式等级映射测试。

### P1b：omp（依赖 P0，可并行）
- **内容**：在 `acp.Agent` 新增 `ProbeSessionDirFlag`；注册 `omp`（`omp acp`、`Env: ["PI_NO_PTY=1"]`、`AddDirFlag: "--add-dir"`、`ProbeSessionDirFlag: "--session-dir"`、`ModeLevels: {plan: READ_ONLY}`、`InputTokensExcludeCache: true`）；补 `permissions.go`、`memory.go`、`external.go`、`usage.go`。
- **文件清单**：`server/node/driver/acp/{acp,probe,permissions}.go`、`server/node/knowledge/memory.go`、`server/node/files/external.go`、`server/hub/usage.go`
- **必要测试清单**：基于 `real/omp/` 的真实录制回放测试 + `--session-dir` 探测 + 模式等级映射测试。

### P1c：Hermes Agent（依赖 P0，可并行）
- **内容**：在 `acp.Agents` 注册 `hermes`（`hermes acp`、`ModeLevels: {ask: ASK, workspace_session: ACCEPT_EDITS, session: FULL_ACCESS}`、`InputTokensExcludeCache: true`）；在 `server/node/skills.go` 增加 Hermes 托管技能写入（尊重 `HERMES_HOME` 与 `~/.hermes/active_profile`，仅目标目录存在时写）；补 `permissions.go`、`memory.go`、`external.go`、`usage.go`。
- **文件清单**：`server/node/driver/acp/{acp,permissions}.go`、`server/node/skills.go`、`server/node/knowledge/memory.go`、`server/node/files/external.go`、`server/hub/usage.go`
- **必要测试清单**：基于 `real/hermes/` 的真实录制回放测试 + 模式等级映射测试 + `skills_test.go`（`HERMES_HOME`、`active_profile`、目录不存在不创建三种场景）。

### P1d：Grok Build（依赖 P0，可并行）
- **内容**：`LaunchMode` 新增 `SessionMeta` 并支持无原生 `modes` 时的合成默认模式；`Send` 支持回退读 `result._meta.usage`；`Notification` 支持顶层 `_x.ai/session_notification(turn_completed)` 空闲封口；注册 `grok`（`grok --no-auto-update agent stdio`、不设 `AddDirFlag`、不设 `ParseInitOffer`、`LaunchModes: [{ID: "default", ...}, {ID: "yolo", SessionMeta: {"yoloMode": true}}]`）；补 `permissions.go`、`memory.go`、`external.go`、`usage.go`。
- **文件清单**：`server/node/driver/acp/{acp,config,protocol,probe,permissions}.go`、`server/node/knowledge/memory.go`、`server/node/files/external.go`、`server/hub/usage.go`
- **必要测试清单**：基于 `real/grok/` 的真实录制回放测试（含 `result._meta.usage`、`_meta.yoloMode` 与 `_x.ai/session_notification` 空闲封口）。

### P1e：ZCode（依赖 P0，已拍板内置，可并行）
- **内容**：在 `acp.Agent` 新增 `InteractiveArgs`；注册 `zcode`（`zcode-acp-server server`、`InteractiveArgs: ["zcode-acp"]`、`Env: ["ZCODE_ACP_REMOTE=0", "ZCODE_ACP_RUNTIME=node"]`、`ModeLevels: {plan: READ_ONLY, build: ASK, edit: ACCEPT_EDITS, guarded: AUTO, yolo: FULL_ACCESS}`，装了才显示）；用量走标准 `result.usage`，**不处理 `turnState`**；补 `permissions.go`、`memory.go`、`external.go`（含 `acp-accounts.json`、`provider_config.json` 进 `secretNames`）、`usage.go`。
- **文件清单**：`server/node/driver/acp/{acp,permissions}.go`、`server/node/knowledge/memory.go`、`server/node/files/external.go`、`server/hub/usage.go`
- **必要测试清单**：基于 `real/zcode/` 的真实录制握手测试 + 5 档模式等级映射测试。

### P2：Pi 原生 RPC 驱动（独立，可与 P0/P1 并行）
- **内容**：新增 `server/node/driver/pi`（`pi --mode rpc --no-themes`、Probe `--no-session --offline`、流式与 `agent_settled` 结束、模型与思考力度切换、`extension_ui_request` 映射、`go:embed` 守卫扩展写 `<root>/pi/trizano-guard.js` 实现已拍板的 `default`（零注入）+ `read-only` + `ask` 三档、`--session` 恢复、只读 `Importer`）；在 `settings.go` 注册。
- **文件清单**：`server/node/driver/pi/{pi,probe,rpc,import,guard}.go`、`server/node/driver/pi/guard.js`、`server/node/settings.go`、`server/node/knowledge/memory.go`、`server/node/files/external.go`、`server/hub/usage.go`
- **必要测试清单**：
  - `server/node/driver/pi/pi_test.go`：假 `fakepi` CLI **按外部工作目录 `real/pi/` 与 `raw/pi-rpc-*` 的真实录制编写**，覆盖握手探测（`get_state`/`get_available_models`/`get_commands`）、真实流式对话与报错 + `agent_settled`、`abort`、`extension_ui_request` confirm 往返、`--session` 恢复与 JSONL v3 导入、3 档模式等级映射测试。

### P3：客户端品牌图标与文档（独立，可并行）
- **内容**：Web/Android 新增 6 家图标/颜色/短名 + 首字母哈希色兜底；`Knowledge.kt` 去硬编码；Wiki 与双语 README 同步。
- **文件清单**：`web/src/components/AgentIcon.tsx`、`web/src/components/NewSession.tsx`、`web/src/components/session/ImportNativeDialog.tsx`、`android/.../ui/AgentBrand.kt`、`android/.../state/Knowledge.kt`、`android/.../ui/Screens.kt`、`android/.../ui/Home.kt`、`docs/wiki/{Agent-Drivers,Orchestration}{,-zh}.md`、`README.md`、`README.zh-CN.md`
- **必要测试清单**：`AgentBrandTest` 覆盖 6 家品牌与未知 ID 兜底。

### P4（已拍板同批交付）：节点自定义 ACP 智能体
- **内容**：`system.proto` 新增 `repeated CustomAcpAgent`，`settings.go` 动态注册与热探测，Web 设置页配置表单。

---

## 9. 已拍板决策

1. **ZCode 内置（已拍板）**：内置注册（命令 `zcode-acp-server server`，本机安装后才显示），走通用 `driver/acp`。
2. **自定义 ACP 智能体 P4（已拍板）**：纳入本次 Issue #10 同批交付。
3. **Pi 模式集合（已拍板）**：提供 **`default`（零注入，不传 `-e`）+ `read-only` + `ask`** 三档模式。
4. **真实验证与假 CLI 规范（已拍板）**：真实验证使用开发机现有 key（ZCode、Grok Build、Kimi Code 同样支持 BYOK）；真实交互输出统一录制在外部工作目录 `real/<agent>/`。**P1 和 P2 的假 CLI 必须严格按外部工作目录 `real/` 的真实输出编写，不得按握手阶段的推测编造。**
5. **Windows 上 Hermes gateway 生命周期（延后待查）**：Unix 已确认无误伤，Windows 作业对象行为列为后续 Windows 实机待查项，本轮不做特殊设计。

---

## 10. 第二轮讨论记录

| 编号 | 评审意见 | 结论与依据 |
|---|---|---|
| 1 | Hermes 共享 gateway 在 Unix 上不会被误伤，删掉 `CloseOnlyRootProcess` | **同意**。复核 `ps -eo pid,pgid,sid,ppid` 实测两残留 gateway 均为 `pgid=sid=pid`、`ppid=1`，`sysproc_unix.go:39-42` 只杀 `-pgid`；已删除该设计，Windows 作业对象列为待查项。 |
| 2 | Hermes MCP 冲突因 Trizano 传 `mcpServers: []` 不会触发 | **同意**。核实 `acp.go:426`、`import.go:117`、`probe.go:67` 均传空切片，已降级为一句备注。 |
| 3 | 精简 `Agent` 字段、实测 `hermes --version`、检查 `omp` 探测参数 | **同意**。删去 `Aliases`/`ShortTitle`/`AccentColor`/`VersionArgs`/`MemorySpecs`/`WritableHomeDirs`/`SkillDirs`；实测 `hermes --version` 耗时 1.23–1.26s（有 6h 缓存与超时保护），无需 `VersionArgs`；`omp` 实测 `--session-dir <probeDir>` 生效，仅保留单个 `ProbeSessionDirFlag` 字段；现存字段全部标明对应智能体。 |
| 4 | 能通用就不写 Dialect，只剩 1–2 个方法就直接放函数字段 | **同意**。实测向 5 家新代理统一发 `session.notices: {}` 全通过并存档 `raw/kimi/notice_schema.json`；核实 `elicitation/form.go:31` 已原生兼容 omp `__other`；`_x.ai/*` 已忽略；审批标题与用量走通用逻辑。取消 `Dialect` 接口，仅在 `Agent` 保留 `ParseInitOffer`（Grok）和 `SessionOpenMeta`（agy）两函数字段。 |
| 5 | 品牌信息不改 proto，三端各维护表 + 首字母哈希色兜底 | **基本同意（补一处事实说明）**。已撤销 `AgentBrand` proto 改动；核查 `hub/usage.go:72-119` 发现其当前仅调 `QueryUsage` 未取 `ListAgents`，因此改为「优先用在线节点上报/缓存的 title，缺失时回退静态表（补入新 6 家）」。 |
| 6 | 驱动外按 ID 的表改数据表即可，不做跨包统一结构，`builtinAgentIDs` 从 `settings.go` 推 | **同意**。核查 `policy.go:262` 确认 `builtinAgentIDs` 仅用于跨节点 `#node/agent` 放行，完全可从 `settings.go` 工厂 key 派生；`memory.go`/`external.go`/`skills.go` 各自维护本包数据表。 |
| 7 | 读 `acp.go` 查清自主 turn 现状与最小改动 | **已核查并落地设计**。空闲时 `acp.go` 照常发事件、`session.go` 挂在上一轮 `TurnEnd` 后不丢不报错，但最后流块不封口且并发发消息报 `turn.agent_busy`。最小改动：`inPrompt` 状态 + 空闲 `usage_update`/`turn_completed` 调 `endStream()` + `turn.agent_busy` 翻译中文报错。 |
| 8 | Pi 守卫扩展放 `<root>/pi/`，给最小模式集合 | **同意**。`go:embed` 写 `<root>/pi/trizano-guard.js`；建议 `default`（零注入）+ `read-only`（只读工具直放、写工具直拒、bash 走 `confirm` 复用节点 `shellro`）+ 顺手带 `ask`（多 ~10 行），交用户拍板。 |
| 9 | 实测 Pi RPC 关键消息并存 `raw/pi-rpc*` | **已完成**。实测并存档 `raw/pi-rpc-prompt/`、`raw/pi-rpc-ext-ui/`、`raw/pi-rpc-session-create/`、`raw/pi-rpc-session-resume/`，确认真正结束信号为 `agent_settled`（非 `agent_end`）、占位 key 401 结构、`set_model`/`set_thinking_level`/`abort` 与 `extension_ui_request`/`extension_ui_response` 格式，已写入 §6.3。 |
| 10 | 查清 Pi 会话目录、JSONL 格式与 `--session` 恢复，不改 `PI_CODING_AGENT_DIR` | **已完成**。实测确证路径 `~/.pi/agent/sessions/--<encoded-cwd>--/<ts>_<id>.jsonl`、v3 树形 JSONL 格式及 `--session <path>` 静默恢复原 `sessionId` 与历史消息，已写入 §6.4。 |
| 11 | Hermes 托管技能尊重 `HERMES_HOME` 与 profile，仅目录存在时写 | **同意并已核实源码**。`hermes_constants.py` 与 `profiles.py` 确证各 profile 有独立 `~/.hermes/profiles/<name>/skills/`，按 `HERMES_HOME` → `~/.hermes` + `active_profile` 规则仅对已存在目录写入。 |
| 12 | omp 探测直接 `--session-dir <probeDir>`，不写清理逻辑 | **同意**。已实测 `omp acp --session-dir <dir>` 正常落盘，移除清理逻辑。 |
| 13 | ZCode 倾向内置，查 macOS 桌面版自动发现并估算两种方案代码量 | **已核实源码并给出估算**。`zcode-acp-server/dist/backend/resolve.js:222-286` 确证 macOS 自动发现 `/Applications/ZCode.app/Contents/Resources/glm/zcode.cjs` 并注入内置 provider 配置；代码量估算：内置 ~90–120 行 vs 自定义 ACP 基建 ~450–650 行，已写入 §5.5 与 §9。 |
| 14 | P0 瘦身仅做 `driver/acp`，其余分包并附文件与必要测试清单 | **同意**。已按 P0 + P1a–P1e + P2 + P3 + P4(可选) 重写 §8，每包列出精确文件清单与必要单测清单。 |

---

## 11. 真实录制修正

完成真实 key 录制（外部工作目录 `real/<agent>/*.jsonl`）后，以下结论推翻了前两轮基于未登录握手/参考实现的假设，已同步修正正文：

| 编号 | 涉及智能体 / 模块 | 原方案写法 | 真实录制结果与修正 |
|---|---|---|---|
| 1 | Kimi `--add-dir` | 给 `kimi` 配 `AddDirFlag: "--add-dir"` | `kimi acp --add-dir` 直接退出（exit 1：`unknown option`）；Kimi 已声明 `sessionCapabilities.additionalDirectories`，删除 `AddDirFlag`，走现有 ACP `additionalDirectories`。 |
| 2 | Kimi 用量与 `thinking` id | 未区分 Kimi 无 `result.usage`；`turn.agent_busy` 翻译中文 | 思考力度 config id 为 `thinking`（`category:"thought_level"`，通用解析直接识别）；`session/prompt` 无 `usage`，仅随后发 `usage_update {used, size}` 接入既有 `driver.Context`；`turn.agent_busy` 原文 `"Invalid request: another turn is already in progress"` 已够清晰，原样冒泡不翻译。 |
| 3 | Grok 通知与用量路径 | 在 `session/update` 中处理 `response_completed` 用量和 `turn_completed` 封口 | `response_completed` 与 `turn_completed` 均走顶层 **`_x.ai/session_notification`**（重放态走 `_x.ai/session/update`）；用量改读 `session/prompt` 的 `result._meta.usage`（整轮累计、`inputTokens` 已含缓存）；仅对顶层 `_x.ai/session_notification(turn_completed)` 做空闲 `endStream()` 封口。 |
| 4 | Grok 启动参数与完全放行 | `Args: ["--no-auto-update","agent","stdio"]` 后追加 `--always-approve` 与 `--add-dir` | 任何参数跟在 `stdio` 后直接 exit 2，`--always-approve` 放 `agent` 前则无效；改用 `LaunchMode.SessionMeta: {"yoloMode": true}` 注入 `session/new`/`session/load` `_meta`（并合成默认模式），且不设 `AddDirFlag`。 |
| 5 | Grok 登录后 `configOptions` | 需 `ParseInitOffer` 从 `initialize._meta.modelState` 解析模型 | 登录后 `session/new` 已返标准 `configOptions`（`model` 与动态 `reasoning_effort`）；未登录时 `Probe` 本应提示需要登录，故**取消 `ParseInitOffer`**。 |
| 6 | Grok 拒批与并发自主 turn | 归类为与 Kimi 相同的 `turn.agent_busy`；未提拒批中止 | Grok 自主 turn 期间并发 prompt 会自动入队不报错；但 `session/request_permission` 选 `reject-once` 会直接以 `stopReason: "cancelled"` 终止整轮（`real/grok/02-tools-approval.jsonl` L388）。 |
| 7 | ZCode `turnState` 与 `ModeLevels` | 监听 `$/zcode/turnState` 与 `_zcode/turnState`；`build=ACCEPT_EDITS`、`guarded=ASK` | 源码确证两通知每次同时双发且 `session/prompt` 已返标准 `result.usage`，**取消 `turnState` 处理**；`ModeLevels` 修正为 `plan=READ_ONLY`、`build=ASK`、`edit=ACCEPT_EDITS`、`guarded=AUTO`、`yolo=FULL_ACCESS`。 |
| 8 | Hermes `ModeLevels` 与用量 | 同时映射 legacy `accept_edits`/`dont_ask` | 仅映射 `configOptions` 实际使用的 `ask=ASK`、`workspace_session=ACCEPT_EDITS`、`session=FULL_ACCESS`（无只读/`plan` 模式）；`result.usage` 中 `thoughtTokens` 已含在 `outputTokens` 内，`inputTokens` 不含缓存。 |
| 9 | omp `--add-dir` 与用量 | 未实测 `omp acp --add-dir` | 实测 `omp acp --add-dir <dir>` 正常响应 `initialize`；`result.usage` 中 `inputTokens` 不含缓存（带 `totalTokens`），标 `InputTokensExcludeCache: true`。 |
| 10 | Pi `set_model` 通知 | 称每次先推 `thinking_level_changed` | 实测新旧模型思考能力相同时不推送，驱动不可阻塞等待该事件。 |

---

## 12. 实现结果与已知问题

### 实现结果

P0–P4 全部合入 `feat/issue10-agents` 并完成真实智能体走查：

- **P0**：收编 `driver/acp` 内按智能体 ID 分散的特判为 `acp.Agent` 声明式字段，并在 `session/policy.go` 从已注册驱动派生内置智能体 ID。
- **P1**：接入 Kimi Code、Grok Build、oh-my-pi、Hermes Agent、ZCode 五家 ACP 智能体及通用协议增强（`session.notices`、空闲自主轮次封口、`Subcommand` 尾部参数、Grok `--permission-mode plan` + `_x.ai/exit_plan_mode` 拒退、Hermes 托管技能写入、讨论室非只读/非逐项询问模式的 `WARNING` 风险提示）。
- **P2**：新增原生 `driver/pi`（`pi --mode rpc --no-themes` JSONL），提供 `default` / `ask` / `read-only` 三档模式，内置守卫扩展 `driver/pi/guard.js` 落盘到 `<root>/pi/trizano-guard.js` 且仅在 `ask`/`read-only` 模式下经 `-e` 挂载；保留用户原有配置与扩展，支持本地会话导入与分叉。
- **P3**：Web 与安卓端补齐新智能体品牌图标及未知 ID 的首字母哈希色徽章。
- **P4**：支持在节点设置（`NodeSettings.custom_agents`）中增删改任意自定义 ACP 智能体并即时探测。
- **真实智能体走查**：Kimi Code、Grok Build、Pi、oh-my-pi、Hermes Agent 五家均可正常对话；Pi、Kimi、oh-my-pi 审批批准与拒绝正常；Grok 只读计划模式未向工作区写出文件；自定义 ACP 智能体增改与探测正常。

### 已知问题

1. **Grok 计划模式 `_x.ai/ask_user_question`**：Grok 在计划模式下发出的 `_x.ai/ask_user_question` 反向请求尚未接入，节点当前直接返回 `MethodNotFound`。
2. **ZCode 真实对话未验证**：开发机未安装官方 ZCode 后端，尚未在真实后端上跑过完整对话，需在 macOS 实机上验证。
3. **Windows 上 Hermes 共享 gateway 生命周期**：Unix 下已确认不受进程组终止误伤，Windows 作业对象下的行为尚未在 Windows 实机验证。
4. **Kimi 审批标题前缀**：Kimi 的审批卡片标题会带上 `Running:` 前缀。
5. **安卓端自定义智能体编辑**：安卓客户端可以正常使用节点已配置的自定义 ACP 智能体，但暂不支持新增或编辑（需在 Web 或桌面端设置页操作）。
