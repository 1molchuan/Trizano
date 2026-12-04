# Trizano Wiki

Trizano 是一套自托管的多机编码智能体工作台。一台常开的机器跑 hub，你的电脑、服务器、WSL 和 Windows 主机各跑一个节点；Claude Code、Codex、Antigravity、OpenCode、Copilot 等智能体在节点上干活，你用浏览器、安卓手机或桌面端在任何地方统一指挥，各端实时同步。

名字取自正四面体 `CT₄` 分子：中心的碳原子是 hub，四周的氚原子是分布在各处的节点。

```mermaid
flowchart LR
    subgraph C["客户端"]
        W["浏览器"]
        A["安卓"]
        D["桌面端"]
    end
    H["hub（常开机器）"]
    subgraph N["节点"]
        N1["本机"]
        N2["SSH 服务器"]
        N3["WSL / Windows"]
        N4["NAT 后的机器（反向连接）"]
    end
    W --> H
    A --> H
    D --> H
    H --> N1
    H --> N2
    H --> N3
    N4 --> H
```

## 从哪里读起

**第一次用**：先看 [快速开始](Getting-Started.md)，选一条最适合你的上手路径；再看 [核心概念](Concepts.md) 弄清 hub、节点、工作区、会话之间的关系。

**日常使用**：[日常使用](Daily-Use.md) 讲时间线、批准、终端、审阅、IDE、预览批注和三端差异；遇到问题先翻 [常见问题与排错](FAQ.md)。

**自己部署**：[部署与运维](Deployment.md) 讲 hub 的安装、HTTPS、添加各类节点、备份与升级；[网络拓扑与数据路径](Network-Topology.md) 画出每一条连接；[多入口与容灾](Multi-Entry.md) 讲怎样让第二台机器在主入口关机时接班；[安全模型](Security.md) 讲清楚防什么、不防什么。

**读代码、改代码**：

- 整体结构：[架构总览](Architecture.md)、[事件同步](Event-Sync.md)
- 节点端：[节点内部机制](Node-Internals.md)、[节点工作台服务](Node-Services.md)
- 智能体：[智能体驱动](Agent-Drivers.md)、[多智能体编排](Orchestration.md)、[讨论室](Discussion-Rooms.md)
- 客户端：[客户端实现](Client-Internals.md)
- 动手：[开发指南](Development.md)

## 其他文档

仓库 `docs/` 目录里还有设计文档：`docs/tech-route.md`（技术路线和关键决策）、`docs/decentralization.md`（多入口设计）、`docs/discussion-modes.md`（讨论模式设计）、`docs/ide.md`（IDE 模式设计）等。wiki 讲“现在是什么样、怎么用”，设计文档讲“为什么这样设计”；两者冲突时以代码和 wiki 为准。

wiki 的源文件在仓库 `docs/wiki/`，随代码一起评审，改 wiki 请改那里。
