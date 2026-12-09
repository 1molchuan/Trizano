<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.svg" />
    <img alt="Trizano Logo" src="docs/assets/logo-light.svg" width="96" />
  </picture>
</p>

<h1 align="center">Trizano</h1>

<p align="center">
  <strong>Self-hosted multi-machine workbench for coding agents.</strong><br />
  Run Claude Code, Codex, Pi, Antigravity, OpenCode, GitHub Copilot, Kimi Code, Grok Build, oh-my-pi, Hermes Agent, ZCode, and custom ACP agents across all your machines — synced in real time across Web, Desktop, and Android.
</p>

<p align="center">
  <a href="https://github.com/1molchuan/Trizano/releases"><img src="https://img.shields.io/github/v/release/1molchuan/Trizano?style=flat-square&color=6c56eb" alt="Release" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/1molchuan/Trizano?style=flat-square&color=d97757" alt="License" /></a>
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" />
  <img src="https://img.shields.io/badge/Clients-Web%20%7C%20Desktop%20%7C%20Android-3fc076?style=flat-square" alt="Clients: Web, Desktop, Android" />
</p>

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
  &nbsp;&nbsp;|&nbsp;&nbsp;
  <a href="#quick-start">Quick Start</a> ·
  <a href="https://github.com/1molchuan/Trizano/wiki">Wiki</a> ·
  <a href="https://github.com/1molchuan/Trizano/releases">Releases</a>
</p>

<p align="center">
  <img src="docs/assets/shots/session.png" alt="Trizano main session timeline" width="100%" />
  <br />
  <sub><em>Named after the tetrahedral <code>CT₄</code> molecule: one central Hub (<code>trizano-carbon</code>) coordinating distributed agent Nodes (<code>trizano-h3</code>) everywhere.</em></sub>
</p>

## Highlights

<table>
  <tr>
    <td colspan="2" valign="top">
      <img src="docs/assets/shots/machines.png" alt="Multi-machine topology and live host telemetry" width="100%" />
      <p><strong>All Your Machines in One Sidebar</strong><br />
      <sub>Manage local machines, SSH servers, WSL distros, native Windows hosts, and NAT-behind Reverse Nodes in one topology view with live CPU, memory, network, and disk telemetry. The Hub installs and upgrades remote Node binaries automatically.</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/subagents.png" alt="Subagent session tree and isolated Git worktrees" width="100%" />
      <p><strong>Cross-Node Delegation</strong><br />
      <sub>Agents delegate subtasks to other agents on local or remote machines, each running as a first-class Subagent session in its own Git worktree and reporting back automatically.</sub></p>
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/discussion.png" alt="Multi-agent Discussion Room setup" width="100%" />
      <p><strong>Scripted Discussion Rooms</strong><br />
      <sub>Bring any mix of supported agents into one room for roundtables, debates, reviews, or tournaments — or author your own Starlark workflows.</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/ide.png" alt="Built-in IDE and review workbench" width="100%" />
      <p><strong>Built-in IDE &amp; Review Baseline</strong><br />
      <sub>Switch into a Monaco workbench with hunk-by-hunk review independent of <code>git stage</code>, persistent tmux terminals, dev-server preview with element annotation, and a managed headless browser.</sub></p>
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/shots/git-graph.png" alt="Worktree-aware Git commit graph with agent badges" width="100%" />
      <p><strong>Worktree-Aware Git Graph</strong><br />
      <sub>Track parallel branches, active worktrees, and which agent owns each branch right beside your session timeline.</sub></p>
    </td>
  </tr>
</table>

- **Live-probed agent controls**: Models, reasoning effort, fast mode, and permission modes are probed live from each CLI — never hardcoded. You can also launch any agent's native TUI directly inside a persistent terminal.
- **Pick up from any device**: Start a session at your desk, approve a tool call, queue follow-ups, or steer mid-turn from your phone. Android stays connected without Google Play Services (GMS) and lets you approve or deny directly from notifications. Notices can also go to WeChat, Feishu, Telegram or webhooks (Server酱, DingTalk, WeCom group bots and more); approve with a button or a numbered reply and follow up by quoting the notice. Each channel is a plugin the hub downloads on demand.
- **Multi-entry failover**: Run multiple Entry machines sharing one signed Roster; if your home machine goes offline, Desktop and Android fail over to a backup Entry automatically.
- **Passwordless auth**: Web uses WebAuthn passkeys; Desktop and Android use device keys. New devices show a 6-digit pairing code that you approve from any signed-in device or the Hub CLI.

## Supported Agents & Clients

### Agents

Trizano drives the agent CLIs already installed and signed in on each machine — it never stores or proxies your model accounts or API keys.

| Agent | CLI command | Driver protocol |
|---|---|---|
| **Claude Code** | `claude` | `stream-json` with the control protocol |
| **Codex** | `codex` | `codex app-server` JSON-RPC |
| **Pi** | `pi` | Native JSONL RPC (`pi --mode rpc`) |
| **Antigravity** | `agy` | ACP (`agy acp`) |
| **OpenCode** | `opencode` | ACP (`opencode acp`) |
| **GitHub Copilot** | `copilot` | ACP (`copilot --acp`) |
| **Kimi Code** | `kimi` | ACP (`kimi acp`) |
| **Grok Build** | `grok` | ACP (`grok --no-auto-update agent stdio`) |
| **oh-my-pi** | `omp` | ACP (`omp acp`) |
| **Hermes Agent** | `hermes` | ACP (`hermes acp`) |
| **ZCode** | `zcode-acp-server` | ACP (`zcode-acp-server server`) |

You can also add any ACP-compatible agent in Settings. Sessions can be forked; a sent message can be edited and resent or withdrawn, truncating the agent's own context and optionally reverting the files those turns changed, and stopping a turn that has only been thinking puts the message back in the composer. Sessions can also be imported from the agent's own history where the CLI keeps one. Claude Code and Codex additionally report account rate limits and accept messages mid-turn.

### Clients

| Client | Platforms & Releases | Auth & Failover | Highlights |
|---|---|---|---|
| **Web** | Any modern browser (Chrome 132+, Safari 18.4+) | WebAuthn passkey (single origin) | Zero install; full workbench (timeline, tmux terminal, review, IDE, up to 4 split panes, machines, usage) + remote Chromium preview |
| **Desktop (MyGo)** | macOS 13+ Apple Silicon (`trizano-<ver>-arm64.dmg`)<br />Windows 10+ x64 (`trizano-setup-<ver>-amd64.exe`)<br />Linux x64 with GTK 4.14+, i.e. Debian 13 / Ubuntu 24.04 or newer (`.deb`, `.rpm`, `.tar.gz` + `install.sh`) | Local P-256 device key + multi-entry failover | Full workbench, built-in **Local Standalone Endpoint** (in-process Hub + local Node), system tray, native notifications, local port-forward preview; a native UI drawn by MyGo (no WebView), the same code the Hub serves to browsers at `/native/` |
| **Android** | Android 12+ / API 31+ (`trizano_<ver>_android.apk`, no GMS) | Biometric hardware key + multi-entry failover | Background foreground-service notifications with approve/deny actions, chat/queue/steer, message edit & withdraw, Discussion Rooms, fork & import, read-only files/diffs, touch-annotated preview, machines & usage |

## Architecture

<p align="center">
  <img src="docs/assets/arch-en.svg" alt="Trizano Architecture Diagram" width="96%" />
</p>

- **Hub (`trizano-carbon`)** binds only to `127.0.0.1` (default port `47900`) behind HTTPS (Tailscale Serve, Cloudflare Tunnel, or Caddy). It handles auth, APIs, Web UI, and event aggregation — it never runs agents itself.
- **Nodes (`trizano-h3`)** run on local, SSH, WSL, Windows, or NAT-behind Reverse Node hosts, owning agent processes, terminals, files, and Git.
- **Single-entry routing**: Clients talk only to the Hub; requests route to each Node by path prefix (`/nodes/{node}/`). See [Architecture](https://github.com/1molchuan/Trizano/wiki/Architecture) and [Network Topology](https://github.com/1molchuan/Trizano/wiki/Network-Topology).

## Quick Start

Make sure at least one supported agent CLI (e.g., `claude`, `codex`, `pi`, `agy`, `opencode`, `copilot`, `kimi`, `grok`, `omp`, `hermes`, or `zcode-acp-server`) is installed and logged in on the machine where it will run. Step-by-step walkthrough: [Getting Started](https://github.com/1molchuan/Trizano/wiki/Getting-Started).

| Path | Best For | How to Start |
|---|---|---|
| **1. Single machine** | Try Trizano locally in 1 minute | Download the MyGo Desktop installer from [Releases](https://github.com/1molchuan/Trizano/releases) and pick **Local Standalone Endpoint**. It runs the Hub and local Node in-process and pairs automatically. |
| **2. Always-on Hub / Reverse Node** | Control multiple machines from Web & phone | Run on Linux or macOS:<br />`curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh \| sh`<br />Pick Hub + local Node, entry-only, backup Entry, or Reverse Node; the script downloads and verifies the minimal binary and starts the setup wizard (Windows Reverse Node: `irm https://github.com/1molchuan/Trizano/releases/latest/download/setup.ps1 \| iex`). See [Deployment](https://github.com/1molchuan/Trizano/wiki/Deployment). |
| **3. Existing Hub** | Add another browser, phone, or desktop | Open the Hub URL in a browser (use `localhost`, never `127.0.0.1`, locally), install `trizano_<ver>_android.apk`, or choose **Connect to Hub** in Desktop. |

Approve the first device's 6-digit pairing code on the Hub host with `trizano-carbon approve <code>`; every device after that can be approved in one click from any signed-in client.

## Documentation

Full documentation lives on the [Trizano Wiki](https://github.com/1molchuan/Trizano/wiki) (source files in [`docs/wiki/`](docs/wiki/)).

| Audience | Recommended Pages |
|---|---|
| **First-time users** | [Getting Started](https://github.com/1molchuan/Trizano/wiki/Getting-Started) · [Core Concepts](https://github.com/1molchuan/Trizano/wiki/Concepts) |
| **Daily workflow** | [Daily Use](https://github.com/1molchuan/Trizano/wiki/Daily-Use) · [FAQ](https://github.com/1molchuan/Trizano/wiki/FAQ) |
| **Self-hosting & ops** | [Deployment](https://github.com/1molchuan/Trizano/wiki/Deployment) · [Network Topology](https://github.com/1molchuan/Trizano/wiki/Network-Topology) · [Multi-Entry Failover](https://github.com/1molchuan/Trizano/wiki/Multi-Entry) · [Security Model](https://github.com/1molchuan/Trizano/wiki/Security) |
| **Internals & development** | [Architecture](https://github.com/1molchuan/Trizano/wiki/Architecture) · [Event Sync](https://github.com/1molchuan/Trizano/wiki/Event-Sync) · [Node Internals](https://github.com/1molchuan/Trizano/wiki/Node-Internals) · [Node Services](https://github.com/1molchuan/Trizano/wiki/Node-Services) · [Agent Drivers](https://github.com/1molchuan/Trizano/wiki/Agent-Drivers) · [Orchestration](https://github.com/1molchuan/Trizano/wiki/Orchestration) · [Discussion Rooms](https://github.com/1molchuan/Trizano/wiki/Discussion-Rooms) · [Client Internals](https://github.com/1molchuan/Trizano/wiki/Client-Internals) · [Development Guide](https://github.com/1molchuan/Trizano/wiki/Development) |
| **Project & community** | [Contributing](https://github.com/1molchuan/Trizano/wiki/Contributing) · [Project Status & Roadmap](https://github.com/1molchuan/Trizano/wiki/Roadmap) |

## Development

<details>
<summary><strong>Repository Layout &amp; Building from Source</strong> (Go 1.27, Node 24, pnpm 12, buf)</summary>

### Repository Layout

| Directory | Contents |
|---|---|
| `proto/` | Single source of truth for API contracts (Protobuf + Connect); `make gen` generates Go and TypeScript code |
| `server/` | Go backend: Hub (`cmd/trizano-carbon`, `hub/`), Node (`cmd/trizano-h3`, `node/`), and agent drivers (`node/driver/`) |
| `web/` | Web client (React 19 + Vite + Tailwind v4), forked from t3code `v0.0.22` |
| `android/` | Native Android client (Kotlin + Jetpack Compose) |
| `native/` | Native client UI and connection layer (MyGo 1.0); one codebase for the desktop window and the browser build at `/native/` |
| `desktop-go/` | Desktop app shell (MyGo): window, tray, notifications, updater, and an in-process Hub |
| `deploy/` | `launchd` and `systemd` service templates for Hub and Nodes |
| `docs/` | Wiki sources (`docs/wiki/`), visual assets (`docs/assets/`), and design docs |

### Build & Test Commands

Requires Go 1.27, Node 24, pnpm 12, and `buf` (Android builds also require JDK 17 and the Android SDK).

```bash
pnpm install
make test       # go vet (including GOOS=windows), go test -race, and web typecheck
make dev        # terminal 1: Hub on 127.0.0.1:47900 with a local Node
make dev-web    # terminal 2: Vite dev server on localhost:5733 proxying API to the Hub
make build      # Hub with embedded Web UI and native browser build, local Node, and 6-platform Node dist binaries in bin/
```

Tests run against fake CLIs in `server/hub/testdata/` and do not invoke real agents. The `native/` and `desktop-go/` modules have their own `go vet` and `go test` (see the Development Guide); `make desktop-go` packages the desktop app. Edit contracts only in `proto/`, then run `make gen` and commit the generated files. See [Development Guide](https://github.com/1molchuan/Trizano/wiki/Development).

</details>

## License & Acknowledgments

- **License**: Trizano is licensed under the [GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE).
- **Third-party code & fonts**:
  - `web/` includes MIT-licensed code forked from [pingdotgg/t3code](https://github.com/pingdotgg/t3code) — see [`web/LICENSE-t3code`](web/LICENSE-t3code).
  - Bundled fonts in [`web/public/fonts/`](web/public/fonts/): [Maple Mono](https://github.com/subframe7536/maple-font) (SIL OFL 1.1, [`LICENSE-MapleMono.txt`](web/public/fonts/LICENSE-MapleMono.txt)) and Nerd Fonts Symbols (MIT, [`LICENSE-NerdFontsSymbols.txt`](web/public/fonts/LICENSE-NerdFontsSymbols.txt)).
- **Design inspiration**: Inspired by [t3code](https://github.com/pingdotgg/t3code), [Paseo](https://github.com/getpaseo/paseo), [Orca](https://github.com/stablyai/orca), [CodexHost](https://github.com/BytePioneer-AI/codex-host), and Moshi.

## Friendly Links

- [LINUX DO](https://linux.do): a Chinese-language community for developers and tech enthusiasts.

---

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
</p>
