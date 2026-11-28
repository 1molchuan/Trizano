# 1molchuan-code

多设备、多会话、多智能体的统一管理面板。常开的 Mac mini 作为中枢，经 SSH 管理各台 VPS 上的 Claude Code、Codex、Antigravity 等智能体；用户通过浏览器或 Kotlin 原生安卓客户端远程操作，各端实时同步。

当前状态：M0 立项，只有文档，还没有代码。

## 文档

- [docs/demand.txt](docs/demand.txt)：原始需求
- [docs/tech-route.md](docs/tech-route.md)：技术路线（架构、关键决策、协议、授权、里程碑）
- [docs/references.md](docs/references.md)：参考仓库调研（借鉴点、许可证窗口、fork 基点）

## 组成（规划）

| 组件 | 语言 | 说明 |
|---|---|---|
| `server/cmd/molchuan` | Go | hub，跑在 Mac mini 上：Web UI、API v1、授权、节点管理、事件聚合 |
| `server/cmd/molchuan-node` | Go | node，每台机器一个，经 SSH 安装：智能体驱动、PTY、文件、git |
| `proto/` | Protobuf | 单一契约，生成 Go、TS、Kotlin 三端代码 |
| `web/` | TypeScript / React | fork 自 t3code `v0.0.22` 的 `apps/web` |
| `android/` | Kotlin / Compose | 原生安卓客户端 |

## 参考仓库

运行下面这组命令，把参考仓库克隆到 `references/`（已 gitignore）。`ccd-android` 是私有库，需要先用 `gh auth login` 登录：

```bash
mkdir -p references && cd references
gh repo clone 1molchuan/ccd-android
git clone --filter=blob:none https://github.com/getpaseo/paseo.git
git clone --filter=blob:none https://github.com/stablyai/orca.git
git clone --filter=blob:none https://github.com/pingdotgg/t3code.git
```
