# molchuan 名字出现频率与替换评估

> 2026-12-04 第二阶段（v0.10.0）：仓库开源前，用户决定把协议层也改掉。proto 包 `trizano.*.v1`、Go 模块 `github.com/1molchuan/trizano`、npm `@trizano/*`、HTTP 头 `X-Trizano-*`、签名域 `trizano-*`、票据前缀 `tt1.` 等全部换新，做一次不兼容的集中升级；名册用根密钥签新纪元迁移，安卓重新配对一次。只保留 `top.onemolchuan.*` 和 GitHub 账号名 `1molchuan`。下文第三层“建议不改”的结论已被这次决定取代。

统计时间 2026-12-04，基于 v0.8.0（`e1f028f`）。统计范围是 git 跟踪的文件，不含 `references/`、`pnpm-lock.yaml`、`go.sum`，匹配不区分大小写。

## 总量

- 统计范围内共 1,074 个文件，其中 705 个含 `molchuan`，共 11,355 处。
- 7,185 处（63%）在生成代码里（`server/gen`、`packages/proto-ts/src/gen`），全部由 proto 包名 `molchuan.*.v1` 带出，改 proto 后 `make gen` 会自动重新生成。
- 手写部分约 4,170 处，按目录：`server/node` 1,217，`server/hub` 872，`android/app` 596，`web/src` 470，`docs` 339，`server/cmd` 142，`desktop-go` 168，`proto` 70，`server/internal` 64，`desktop`（Tauri）74，`deploy` 52，`CLAUDE.md` 42，`Makefile` 22，`.github` 18，`README.md` 9。
- 路径里含 `molchuan` 的文件有 151 个：`proto/molchuan/**` 及其生成目录、`server/cmd/molchuan`、`server/cmd/molchuan-node`、安卓源码目录 `top/onemolchuan/code/**`、`deploy/` 下的服务模板。

## 按“用户能不能看到”分三层

### 第一层：日常使用会看到（建议改，约 1,200 处）

| 类别 | 现在的写法 | 手写处数 | 改名要处理的事 |
|---|---|---|---|
| 命令名 | `molchuan`、`molchuan-node`、`bin/dist/molchuan-node_<os>_<arch>` | 约 330 | 远端节点按程序名安装和启动（`hub/nodes/remote.go`、`windows.go`），智能体通道里的 CLI 副本叫 `orch/molchuan-node`。新旧构建交替的那一次替换要能认出旧程序名 |
| 数据目录 | `~/.1molchuan/hub`、`~/.1molchuan/node`、远端 `--remote-dir .1molchuan`、Windows 节点 `C:\molchuan` | 79 | 要一次性迁移：启动时发现旧目录就改名。Mac 上的 launchd 配置和应用目录 `~/.1molchuan/app/` 也在里面 |
| 环境变量 | `MOLCHUAN_CLI`（90）、`MOLCHUAN_SOCKET`、`MOLCHUAN_SESSION`、`MOLCHUAN_SESSION_TOKEN`、`MOLCHUAN_NODE` | 约 130 | 每次委派智能体都会看到，托管技能和编排提示里也写着。已经在跑的会话要等智能体进程重启后才拿到新变量 |
| 智能体看到的名字 | 托管技能 `molchuan-delegation`、编排提示前缀 `[molchuan orchestration]`、ACP 和 Codex 握手时的 `clientInfo{Name: "molchuan", Title: "1molchuan-code"}`、MCP `serverInfo` | 约 30 | 改名后要删掉 `~/.claude/skills`、`~/.agents/skills` 下旧的技能目录（`node/skills.go`），否则会多出一个重复技能 |
| 会话链接 | `molchuan-session://`、`molchuan-delegate://` | 29 | 旧会话的历史消息里已经有这些链接，Web 和安卓要继续认旧写法 |
| 仓库级配置目录 | `.molchuan/`（`discussion-modes.json`、`scripts.json`） | 43 | 出现在用户自己的仓库里，UI 文案也提到它 |
| UI 文案 | 配对页 `molchuan approve {code}`（Web `SignIn.tsx`、安卓 `AuthScreens.kt`），安卓添加节点页 `molchuan-node join/serve`，讨论模式提示里的 `$MOLCHUAN_CLI` | 约 10 | 跟着命令名和环境变量一起改 |
| 部署模板 | `deploy/launchd/top.onemolchuan.molchuan.plist`、`deploy/systemd/molchuan.service`、`molchuan-node.service` | 52 | 已部署的机器要手动换服务定义 |
| 文档 | `docs/`、`CLAUDE.md`、`README.md`、wiki | 约 390 | 机械替换 |

### 第二层：只有开发者会看到（可以顺手改，也可以不改）

- Go 模块路径 `github.com/1molchuan/1molchuan-code/{server,desktop-go}`，算上 import 共 741 处。仓库已改名为 `Trizano`，可以改成 `github.com/1molchuan/Trizano/...`。仓库是私有的，`desktop-go` 用 `replace` 引用 `server`，所以这是纯机械替换，不影响运行。`1molchuan` 是 GitHub 用户名，保留。
- npm 作用域 `@molchuan/web`、`@molchuan/proto-ts`（370 处，大多是 import），根 `package.json` 的 `"name": "1molchuan-code"`。
- 代码标识符和注释：`MolchuanApp`、`Theme.Molchuan`、`isMolchuanOrchInvocation`、`window.__MOLCHUAN_DESKTOP_INFO__`、`window.__molchuanAnnotate` 等。
- 浏览器 localStorage 键 `molchuan:*`（40 处，存主题、IDE 布局、通知提示状态）。改了以后这些本地设置会重置一次，除非做一次性迁移。
- 测试开关 `MOLCHUAN_TEST_SSHD`、`MOLCHUAN_TEST_WINDOWS_SSH`，桌面端调试变量 `MOLCHUAN_BROWSER_BIN`。

### 第三层：协议和持久化（建议不改）

- **proto 包名** `molchuan.hub.v1`、`molchuan.node.v1`、`molchuan.roster.v1`（手写 404 处，另有生成代码 7,185 处）。包名决定 RPC 路径（`/molchuan.hub.v1.*`、`/nodes/{node}/molchuan.node.v1.*`）。改了以后，已装的安卓 APK、桌面端、反向节点、远端节点都连不上新 hub，也过不了 buf 的 FILE 级 breaking 检查。用户平时看不到，只会出现在浏览器开发者工具里。
- **签名域分隔串** `molchuan-hello-v1`、`molchuan-pair-v1`、`molchuan-login-v1`、`molchuan-roster-v1`（34 处）。改了以后，已配对的设备和已签名的名册全部失效。
- **HTTP 头** `X-Molchuan-Token`、`X-Molchuan-Revoked`、`x-molchuan-session`、`x-molchuan-desktop-secret`（55 处）。旧客户端依赖这些头，用户看不到。
- **安卓包名** `top.onemolchuan.code`（272 处，包括源码目录）。applicationId 一改就是另一个 App，不能覆盖升级，配对信息和本地数据都会丢。同理还有安卓 Keystore 别名 `molchuan-device-key`、SharedPreferences `molchuan`、桌面端数据目录 `top.onemolchuan.code.desktop`、LaunchAgent 标签 `top.onemolchuan.code.hub`。

## 建议

1. 新名字（2026-12-04 用户拍板）：中心（hub）程序叫 `trizano-carbon`，边缘（节点）程序叫 `trizano-h3`，取自 Logo 的 `CT₄` 构型：中心碳原子是 hub，四周的氚（³H）原子是节点。由此带出：`server/cmd/trizano-carbon`、`server/cmd/trizano-h3`，节点分发包 `bin/dist/trizano-h3_<os>_<arch>`，智能体通道里的 CLI 副本 `orch/trizano-h3`，配对提示 `trizano-carbon approve <码>`，反向节点 `trizano-h3 join <url>`。
   其余名字待定，建议：目录 `~/.trizano/`，环境变量 `TRIZANO_*`，技能 `trizano-delegation`，链接 `trizano-session://`，仓库配置目录 `.trizano/`。
2. 第一步只改第一层加文档，同时做迁移：启动时把旧数据目录改名过去；客户端继续识别旧的链接 scheme；清理旧技能目录；构建替换认得旧程序名。改完以后，日常使用里只剩两处还能看到 `molchuan`：浏览器开发者工具里的 RPC 路径，以及安卓系统设置里的包名。
3. 第二步（可选）机械替换第二层：Go 模块路径、npm 作用域、代码标识符。
4. 第三层不动。确实想改的话，留到下一次不要求兼容旧客户端的大版本再做。
