# 1molchuan-code

多设备、多会话、多智能体的统一管理面板。常开的 Mac mini 作为中枢，经 SSH 管理各台 VPS 上的 Claude Code、Codex、Antigravity 等智能体；用户通过浏览器或 Kotlin 原生安卓客户端远程操作，各端实时同步。

当前状态：M1 已完成。本机节点、Claude 和 Codex 驱动、Web 面板已可用。多机（M2）、授权（M3）、更多智能体（M4）、安卓（M5）尚未开始。

![会话界面](docs/screenshots/m1-session.png)

## 文档

- [docs/demand.txt](docs/demand.txt)：原始需求
- [docs/tech-route.md](docs/tech-route.md)：技术路线（架构、关键决策、协议、授权、里程碑）
- [docs/references.md](docs/references.md)：参考仓库调研（借鉴点、许可证窗口、fork 基点）

## 组成

| 目录 | 语言 | 说明 |
|---|---|---|
| `proto/` | Protobuf | 唯一的契约来源，`make gen` 生成 Go 和 TS 代码 |
| `server/cmd/molchuan` | Go | hub：Web 界面、hub API、把 `/nodes/{node}/` 代理到节点、合并各节点事件流 |
| `server/cmd/molchuan-node` | Go | node：每台机器一个守护进程，监听 unix socket；`attach` 子命令把 stdio 接到守护进程，没在运行就先拉起 |
| `server/node/driver/*` | Go | 智能体驱动：`claude`（stream-json 控制协议）、`codex`（app-server JSON-RPC） |
| `web/` | TypeScript / React | Web 客户端，fork 自 t3code `v0.0.22`，保留其设计系统 |
| `packages/proto-ts` | TypeScript | 生成的 TS 契约代码 |

## 开发

依赖：Go 1.27、Node 24、pnpm 12、buf。

```bash
pnpm install
```

```bash
make test
```

开发时开两个终端：一个跑 hub（`127.0.0.1:47900`，自动拉起本机节点），一个跑 Vite（`127.0.0.1:5733`，API 代理到 hub）。

```bash
make dev
```

```bash
make dev-web
```

构建内嵌 Web 界面的 hub 和节点二进制，输出到 `bin/`：

```bash
make build
```

```bash
bin/molchuan
```

然后打开 `http://127.0.0.1:47900`。智能体用的是机器上已安装、已登录的 `claude` 和 `codex` 命令。

## 参考仓库

运行下面这组命令，把参考仓库克隆到 `references/`（已 gitignore）。`ccd-android` 是私有库，需要先用 `gh auth login` 登录：

```bash
mkdir -p references && cd references
gh repo clone 1molchuan/ccd-android
git clone --filter=blob:none https://github.com/getpaseo/paseo.git
git clone --filter=blob:none https://github.com/stablyai/orca.git
git clone --filter=blob:none https://github.com/pingdotgg/t3code.git
```

## 许可

`web/` 包含 fork 自 [pingdotgg/t3code](https://github.com/pingdotgg/t3code) 的代码，其 MIT 许可声明见 [web/LICENSE-t3code](web/LICENSE-t3code)。
