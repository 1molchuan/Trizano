# FAQ & Troubleshooting

> 🌐 **English** · [简体中文](FAQ-zh.md)

Common questions and fixes grouped by scenario.

---

## 1. Getting Started & Privacy

### Is Trizano free? Do I need to provide API keys?

**Trizano is free and does not ask for API keys.**

- Trizano is self-hosted open-source software licensed under AGPL-3.0, with no subscription fees, proxy service, or paid credits.
- It runs the official agent CLIs already installed on your hosts (`claude`, `codex`, `agy`, `opencode`, `copilot`). Whichever account, subscription, or API key each CLI uses in your terminal is what Trizano uses; model usage is billed solely by the respective AI providers under your own accounts.

### Does Trizano upload my code or conversations to third parties?

**Trizano has no cloud backend and collects no telemetry.**

- **Where data is stored**: Your source code stays on each Node's local disk. Session history, attachments, review baselines, and local usage records are stored in each Node's SQLite database (`~/.trizano/node/state.db`). Paired devices and the Roster live on your own Hub (`~/.trizano/hub/hub.db`).
- **Model provider traffic**: Only the agent CLI you choose sends code context and prompts to its model vendor (for example `claude` to Anthropic, `codex` to OpenAI)—identical to running those CLIs directly in a terminal.
- **Remote access path**: With Tailscale Serve, Hub traffic stays inside your private tailnet. With Cloudflare Tunnel, HTTPS traffic transits Cloudflare's edge (use Tailscale Serve or your own VPS + Caddy if you want zero third-party edge hops).

### Why don't my installed agents (Claude, Codex, etc.) appear in New Session?

Each Node searches `PATH` for `claude`, `codex`, `agy`, `opencode`, and `copilot`. At startup, the Node reads the full login environment once from your interactive login shell (on Windows, it reads system and user `Environment` values from the registry; on WSL, it prefers Linux paths over `/mnt/c/...`). If an agent is still missing, check these four steps:

1. **CLI installed after the Node started**: Open **Settings → Agents** (「设置 → 智能体」), pick the machine, and click **Re-probe** (「重新探测」). This re-reads your full login environment (interactive login shell on Unix, system and user registry on Windows) and rescans without restarting the Node.
2. **Non-standard `PATH` location or slow shell startup**: On macOS and Linux, reading the login environment from your login shell has a 5-second timeout. If `nvm`, `fnm`, `~/.local/bin`, or Homebrew is initialized outside `$SHELL`'s login scripts—or if shell startup exceeds 5 seconds—discovery misses those binaries.
3. **Set the absolute path explicitly (most reliable)**: Run `which claude` (or `where.exe claude` on Windows), open **Settings → Agents** (「设置 → 智能体」), paste the full path into the agent's **Executable** (「可执行文件」) field, and save. The Node validates and re-probes immediately.
4. **Disabled toggle**: Verify the agent was not manually toggled off in **Settings → Agents** (「设置 → 智能体」).

### Why does an agent work in my terminal, but Trizano says it needs login (e.g. Grok Build with an API key)?

If the agent authenticates via environment variables (such as `GROK_CODE_XAI_API_KEY` or `XAI_API_KEY` for Grok Build), add the key to your login shell configuration (e.g. `~/.bashrc`, `~/.bash_profile`, or `~/.zshrc`; on Windows, set it with `setx`), then open **Settings → Agents** (「设置 → 智能体」) and click **Re-probe** (「重新探测」). The Node reloads the full login environment without restarting or interrupting running sessions.

---

## 2. Login, Pairing & Multiple Clients

### Why can't I log in when opening `http://127.0.0.1:47900` in a browser?

Browser login uses WebAuthn (passkeys), and browser specifications forbid binding passkeys to raw IP addresses (including `127.0.0.1`, `[::1]`, and LAN IPs). Only hostnames and the explicit `localhost` exception are permitted.

**Fix**:
- **Local access**: Change `127.0.0.1` to `localhost`—open `http://localhost:47900` (or `http://localhost:47910` for the standalone desktop web UI).
- **Remote or LAN access**: Do not use `http://<IP>:47900`. Expose the Hub over HTTPS via Tailscale Serve, Cloudflare Tunnel, or Caddy and pass that URL to `trizano-carbon --origin`. See [Deployment](Deployment.md).
- If the browser reports an unsupported version, update to Chrome 132+, Safari 18.4+, or another browser supporting modern WebAuthn JSON APIs.

### How do I connect to my home computer from my phone while away?

Two options work without a public IP at home:

- **Recommended (Tailscale)**: Install Tailscale on both your always-on host and your phone under the same account, expose port `47900` with `tailscale serve --bg http://127.0.0.1:47900` (see [Getting Started](Getting-Started.md)), and enter the resulting `https://…ts.net` URL in the Android app.
- **Public domain (Cloudflare Tunnel)**: Run `cloudflared` on your home host to route your custom HTTPS domain to `http://127.0.0.1:47900` so your phone can connect without running a VPN. See [Deployment](Deployment.md).

The Android app does not require Google Play Services (GMS); its foreground service keeps the event stream open so approval and completion notifications arrive even while locked.

### What if a pairing code expires, or I lose a paired phone?

- **Expired code**: Pairing codes expire after 3 minutes. Start pairing again on the new device to generate a fresh 6-digit code.
- **Revoke a lost or unused device**:
  - Open **Settings → Devices** (「设置 → 设备」) on any signed-in client and remove the device; or
  - Run on the Hub host:

```bash
trizano-carbon devices            # List paired devices and their IDs
trizano-carbon revoke <device-id> # Revoke immediately and disconnect across all Entries
```

In a multi-entry setup, revocation is written to the Roster and propagates to every Entry automatically. See [Security Model](Security.md) and [Multi-Entry & Failover](Multi-Entry.md).

---

## 3. Nodes & Runtime Issues

### How do I troubleshoot an offline Node?

Open **Machines** (「机器节点」) in the sidebar or **Settings → Machines** (「设置 → 机器」) first—the Node card displays the Hub's last recorded connection error. Then check by connection type:

1. **Local Node**:
   - Inspect `~/.trizano/node/node.log` (or `<app-data>/standalone-node/node.log` in standalone desktop mode) for daemon errors.
   - Verify `trizano-carbon` was not started with `--no-local-node`, and that `trizano-h3` exists next to `trizano-carbon` (or at `--node-bin`) with execute permissions.
2. **SSH / WSL Node**:
   - From the Hub host, run `ssh <target-host>` directly to confirm passwordless login works with zero interactive prompts (host-key confirmation, password prompts, or 2FA break automated dialing).
   - Check that the Hub's `dist/` directory contains `trizano-h3_<os>_<arch>` for the target platform.
   - SSH into the target host and inspect `~/.trizano/node/node.log`.
3. **Reverse Node (`trizano-h3 join` / `serve`)**:
   - On the Node host, verify `trizano-h3 serve` is running (for Linux user systemd: `systemctl --user status trizano-h3.service` and `journalctl --user -u trizano-h3.service -n 50`).
   - Run `curl -I <entry-https-url>` from the Node host to verify reachability (if the Entry uses Tailscale, the Node must join the same tailnet).
   - Confirm the Node was not removed from the Roster on another Entry—a removed Reverse Node stops all outbound connections automatically.

### What does the "Update pending" (「待更新」) badge next to a Node mean? Do I need to restart it?

**No manual restart is needed.**

Every Node reports its `trizano-h3` version and build hash upon connecting:
- When the Hub holds a newer binary (releases only upgrade forward, never downgrade; dev builds compare by hash) while **a Turn is currently running on that Node**, the Hub avoids interrupting active work and shows the **Update pending** (「待更新」) badge instead.
- As soon as the last active Turn on that Node finishes (or the Session is deleted), the Hub automatically upgrades the Node in place—briefly displaying an updating status (「更新节点程序 …」).

To trigger the update immediately, either wait for the current Turn to complete or stop it manually.

### Why does OpenCode probing time out after 45 seconds?

Probing ACP agents (OpenCode, Antigravity, GitHub Copilot) has a 45-second timeout per probe (OpenCode launches `opencode acp` and opens a temporary session to fetch its model list).

On Linux, a hanging OpenCode probe is usually caused by exhausting **`fs.inotify.max_user_instances`**. The default limit of `128` fills up quickly when running multiple coding agents, dev servers, and file watchers on the same host.

**Check and increase the limit**:

```bash
# 1. Check current limit
sysctl fs.inotify.max_user_instances

# 2. Raise immediately
sudo sysctl -w fs.inotify.max_user_instances=1024

# 3. Persist across reboots
echo 'fs.inotify.max_user_instances=1024' | sudo tee /etc/sysctl.d/99-trizano-inotify.conf
sudo sysctl --system
```

After raising the limit, click **Re-probe** (「重新探测」) under **Settings → Agents** (「设置 → 智能体」). Note also that once a resumable Session sits idle for 10 minutes (30 minutes for non-resumable connections, 30 seconds for delegated child Sessions; no running Turns, background tasks, pending prompts, or watches), the Node automatically shuts down its idle agent subprocess to reclaim memory and inotify instances, resuming transparently on the next message.

### What does the "Agent process pooling" (「智能体进程合用」) setting do, and does it affect sandbox isolation?

It lets multiple **Antigravity** or **Codex** sessions on the same machine share one background CLI process instead of spawning a separate process per session, saving substantial RAM (measured on Linux with real messages: `agy` 1.5.25 uses ~340 MB per dedicated process vs. **308 MB** for 4 sessions in 1 process; `codex` 0.172.0 uses **269 MB** PSS for 4 shared sessions vs. **473–720 MB** PSS across 4 separate processes). Claude Code, Pi, and other/custom ACP agents still run one process per session.

- **Where to change it**: Web or Desktop **Settings → Agents** (「设置 → 智能体」), inside each machine's section (not configurable on Android). Three options: **None** (「不合用」), **Same repository (default)** (「同一个仓库（默认）」, grouping a Git repo with its worktrees), and **All** (「全部」). Changes apply to newly started processes. Shared processes exit 30 seconds after their last session closes and rotate after 16 sessions so retained memory stays bounded.
- **Sandbox isolation**: **Antigravity's sandbox is process-level**—two Antigravity sessions sharing one process can read and write each other's directories (read-only sessions are still kept in a separate pool from writable ones). **Codex's sandbox is per-conversation**, so write boundaries remain isolated even when sharing a process. If you want strict sandbox isolation between Antigravity sessions, set pooling to **None** (「不合用」).

### Why do edit diff cards only show a few lines around each change, and why do long tool outputs load on demand?

- **Focused diff cards**: Edit cards render standard unified diffs with 3 lines of context around each change and real line numbers instead of embedding the entire file, keeping timelines readable and fast (and ensuring edits deep inside large files stay visible on Android). Click the file path on the card whenever you want to inspect the whole file.
- **On-demand long outputs**: Very long tool outputs and oversized diffs are stored on the Node rather than kept in full in every live timeline event, which cuts Node memory and network traffic roughly in half. Short outputs show immediately; expanding a long output displays its start and end right away while fetching the full text automatically (with a retry button if the fetch fails).

---

## 4. Desktop App & Emergency Recovery

### Are my settings kept when the desktop app upgrades from the WebView version to the native one?

**Sign-in and saved Hubs are; UI preferences reset to defaults once.**

The desktop window used to be a web page in a system WebView, and its preferences (theme, fonts, shortcuts, sidebar width, read marks, split layout) lived in that WebView's `localStorage`. The native app draws its own UI and cannot read them, so they start at their defaults after the upgrade and you set them again. Everything the shell keeps in the app data directory carries over: the device key and pairing, the saved Hubs and the current Entry, standalone-mode sessions, the window position and size, and the notification mode.

The old fixed local port `47801` is gone: the native window talks to the Hub directly and needs no local proxy, so nothing on the machine needs to be stopped to start the desktop app.

### Why does the desktop app draw on the CPU by default on Windows, and how do I switch to the GPU?

**To save memory.** Drawing with the GPU, Direct3D and the graphics driver take about 95 MB more; drawing on the CPU saves that. On a common 1920×1200 screen, scrolling, dragging the split and a flooding terminal stay smooth. In a very large window (on a 4K screen, for example) CPU drawing is slower. In that case switch to "显卡加速" (GPU acceleration) under Settings → 关于 (About) → 桌面应用 (Desktop app) → 绘制方式 (Drawing); it takes effect when Trizano restarts. On macOS and Linux the app still draws with the GPU by default.

If the `MYGO_GPU` environment variable is set when the app starts, it decides instead (`0` means the CPU), and the choice in the settings has no effect until it is removed.

### Where are Hub and Node logs and data directories located?

| Component / Mode | Default Data Directory | Log Location / Command |
|---|---|---|
| Standalone Hub (macOS `launchd`) | `~/.trizano/hub` | `~/Library/Logs/trizano-carbon.log` |
| Standalone Hub (Linux `systemd`) | `~/.trizano/hub` | `journalctl --user -u trizano-carbon.service -f` |
| Node daemon (Local / SSH / Reverse) | `~/.trizano/node` | `~/.trizano/node/node.log` |
| Reverse Node (Linux `systemd`) | `~/.trizano/node` | `journalctl --user -u trizano-h3.service -f` (and `~/.trizano/node/node.log`) |
| Desktop App (macOS) | `~/Library/Application Support/top.onemolchuan.code.desktop` | Standalone Node log: `.../standalone-node/node.log` |
| Desktop App (Windows) | `%APPDATA%\top.onemolchuan.code.desktop` | Standalone Node log: `...\standalone-node\node.log` |
| Desktop App (Linux) | `$XDG_DATA_HOME/top.onemolchuan.code.desktop` (default `~/.local/share/top.onemolchuan.code.desktop`) | Standalone Node log: `.../standalone-node/node.log` |

> [!TIP]
> The desktop app's standalone Hub stores data in `standalone-hub/` inside its app data directory, completely separate from `~/.trizano/hub`.

### The Hub is unreachable—how do I control running Sessions directly on a Node?

When the Hub is down or the network drops, every `trizano-h3` daemon and its active agents keep running. SSH directly into the Node host and use `trizano-h3 admin` over the local socket (`~/.trizano/node/run/node.sock`) to inspect progress, approve blocked prompts, send messages, or cancel a Turn without the Hub:

```bash
# 1. List all Sessions on this Node (ID, state, agent, title)
trizano-h3 admin sessions

# 2. Show the last 30 events of a Session (the sessions/ prefix is optional)
trizano-h3 admin show --last 30 <session>

# 3. List all pending approvals and questions (prints session, item ID, and option IDs)
trizano-h3 admin prompts

# 4. Answer a pending prompt (omitting --option defaults to allow/submit; use --text for questions)
trizano-h3 admin answer --option <option-id> <session> <item-id>
trizano-h3 admin answer --text "Approved, proceed with option A" <session> <item-id>

# 5. Send a new message to a Session
trizano-h3 admin send --text "Run the unit tests first" <session>

# 6. Cancel the active Turn in a Session
trizano-h3 admin cancel <session>
```

Notes:
- For a non-default Node directory (such as desktop standalone mode's `standalone-node`), pass `--root <dir>` right after `admin`, e.g. `trizano-h3 admin --root /path/to/node sessions`.
- `trizano-h3 admin` does not auto-start a stopped daemon; if the daemon has exited, check `node.log`.
- To shut down the Node daemon and all of its agent processes cleanly, run `trizano-h3 stop` (also accepts `--root`).
