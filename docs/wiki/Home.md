# Trizano Wiki

> 🌐 **English** · [简体中文](Home-zh.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="../assets/logo-light.svg" />
    <img alt="Trizano Logo" src="../assets/logo-light.svg" width="80" />
  </picture>
</p>

Trizano is a self-hosted workbench for running coding agents across multiple machines. One always-on host runs the Hub (`trizano-carbon`), while each workstation, cloud VM, WSL distro, and Windows host runs a Node (`trizano-h3`). Agents such as Claude Code, Codex, Antigravity, OpenCode, and GitHub Copilot execute directly on their respective Nodes, and you control them from a browser, desktop app, or Android phone with real-time sync across every client.

The name comes from the tetrahedral `CT₄` molecule: a carbon atom at the center (the Hub) bonded to tritium atoms around it (the Nodes).

![Trizano System Architecture](../assets/arch-en.svg)

## Where to Start

| Goal | Recommended Reading |
|---|---|
| **First run (5 minutes)** | Follow [Getting Started](Getting-Started.md) to pick a setup path and send your first task, then read [Concepts](Concepts.md) to see how Hubs, Nodes, Workspaces, and Sessions fit together. |
| **Day-to-day workflow** | [Daily Use](Daily-Use.md) covers the timeline, queuing and steering, approvals, persistent terminals, review diffs, IDE mode, web annotations, client differences, and keyboard shortcuts. Check [FAQ](FAQ.md) first when troubleshooting. |
| **Self-hosting & operations** | [Deployment](Deployment.md) covers release binaries, common flags, service templates, HTTPS, adding Nodes, and upgrades. For deeper operational detail, see [Network Topology](Network-Topology-zh.md) (Chinese), [Multi-Entry & Failover](Multi-Entry-zh.md) (Chinese), and [Security Model](Security-zh.md) (Chinese). |
| **Architecture & source code** | See the internals index below. |

### Architecture & Internals (Chinese)

The deep-dive technical reference pages are currently available in Chinese:

- **System Overview**: [Architecture](Architecture-zh.md) (Chinese), [Event Sync](Event-Sync-zh.md) (Chinese)
- **Node Daemon**: [Node Internals](Node-Internals-zh.md) (Chinese), [Node Services](Node-Services-zh.md) (Chinese)
- **Agents**: [Agent Drivers](Agent-Drivers-zh.md) (Chinese), [Multi-Agent Orchestration](Orchestration-zh.md) (Chinese), [Discussion Rooms](Discussion-Rooms-zh.md) (Chinese)
- **Clients & Development**: [Client Internals](Client-Internals-zh.md) (Chinese), [Development Guide](Development-zh.md) (Chinese)

## Other Documentation

Design documents for specific subsystems (technical roadmap, multi-entry design, discussion modes, IDE mode, etc.) live in the repository's `docs/` directory. The Wiki documents how Trizano works today and how to use it; design docs capture historical rationale. When the two diverge, the code and the Wiki take precedence.

Wiki source files live under `docs/wiki/` in the repository and are reviewed alongside code changes. Submit documentation edits there directly.
