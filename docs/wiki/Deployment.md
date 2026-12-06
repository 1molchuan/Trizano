# Deployment & Operations

> 🌐 **English** · [简体中文](Deployment-zh.md)

This page covers deploying, configuring, connecting Nodes to, backing up, administering, and upgrading the Trizano Hub (`trizano-carbon`) and Node daemon (`trizano-h3`). It is intended for users self-hosting and operating Trizano day to day.

## Startup Flags

By default, `trizano-carbon` binds only to loopback (`127.0.0.1:47900`), leaving external access to an HTTPS reverse proxy or tunnel in front of it. All startup flags are defined in `server/cmd/trizano-carbon/main.go`:

| Flag | Default | Purpose |
|---|---|---|
| `--listen` | `127.0.0.1:47900` | Listen address for the web UI and API (supports both HTTP/1.1 and h2c) |
| `--origin` | *(none, repeatable)* | External HTTPS origin browsers use to reach the Hub (e.g. `https://code.example.com`). Local `http://localhost:<port>` is always allowed automatically. |
| `--data` | `~/.trizano/hub` | Hub state directory (also accepted by management subcommands) |
| `--node-bin` | `<dir of trizano-carbon>/trizano-h3` | Node binary path for the local Node |
| `--node-root` | *(empty; defaults to `~/.trizano/node`)* | State directory for the local Node |
| `--no-local-node` | `false` | Do not register or start a local Node—use for entry-only deployments |
| `--node-dist` | `<dir of trizano-carbon>/dist` | Cross-platform Node binary directory containing `trizano-h3_<os>_<arch>` (`.exe` on Windows) for SSH, WSL, Windows native, and Reverse Node updates |
| `--remote-dir` | `.trizano` | Directory on SSH and WSL Nodes for binaries and state (relative to the remote home directory, or an absolute path) |
| `--ssh-config` | *(empty; defaults to `~/.ssh/config`)* | SSH config file used for host discovery and SSH connections |

When multiple `--origin` flags are provided, browsers can sign in with passkeys and open WebSockets on every listed origin. The **first** `--origin` is published in the Roster as this Entry's external URL for Node and client discovery; see [Multi-Entry & Failover](Multi-Entry.md).

## Data Directory Layout

Hub and Node state live independently under `~/.trizano/hub` and `~/.trizano/node` by default, both created with mode `0700`.

### Hub Directory (`~/.trizano/hub`)

Only `identity.pem` and `hub.db` require persistent backups; all other files are runtime state (see `server/hub/hub.go`):

| Path | Mode | Purpose |
|---|---|---|
| `identity.pem` | `0600` | Hub P-256 identity private key (PKCS#8 PEM); also the Roster root key for a single-Entry deployment or the first Entry |
| `hub.db` | SQLite | Stores Roster statements, the Roster root, device last-seen timestamps, Node transport configs, logged-out tickets, and custom model pricing |
| `admin.sock` | Unix socket | Local management channel used by `trizano-carbon approve\|deny\|pairings\|devices\|revoke` |
| `hub.lock` / `hub.pid` | `0600` | Exclusive single-instance lock and current PID, preventing two Hubs from sharing one data directory |
| `ssh/` | `0700` | OpenSSH `ControlMaster` multiplexing socket directory (`ControlPath=<data>/ssh/<host hash>`, not enabled on Windows) |

### Node Directory (`~/.trizano/node`)

All Node daemon state, agent Sessions, and local sockets live under `--root` (see `server/node/daemon.go`):

| Path | Mode | Purpose |
|---|---|---|
| `state.db` | SQLite | Workspaces, Sessions, timelines, tasks, usage records, watches, terminal metadata, and local Roster copy |
| `node_key.pem` | `0600` | Node's own P-256 identity private key (generated for local, SSH, and Reverse Nodes alike) |
| `entries.json` | `0600` | Roster root public key and bootstrap Entry saved by Reverse Nodes; legacy `hub.json` is migrated and deleted on startup |
| `node.log` | `0600` | Background daemon stdout and stderr log |
| `run/node.sock` | `0600` | Owner-channel Unix socket used by `attach`, `stop`, and `trizano-h3 admin` |
| `run/node.lock` | `0600` | Exclusive daemon lock that also records the current PID |
| `run/tmux.sock` | Unix socket | Dedicated `tmux` socket for persistent terminals when `tmux` is installed on the host |
| `orch/s.sock` | `0600` | Dedicated agent orchestration socket exposing only `/internal/orch/*` |
| `orch/trizano-h3` | `0700` | Copy of the daemon binary written at startup for sandboxed agents to invoke (`.exe` on Windows) |
| `bin/<build>/` | `0755` | Immutable build directory used when Entries push updates to a Reverse Node |
| `attachments/` | — | Session message attachment storage |
| `review/blobs/` | — | Content-addressed file objects for review baselines |
| `browser/profile/` | — | Persistent profile directory for the managed headless browser |
| `probe/` | — | Working directory for probing agent CLI capabilities |
| `scripts.json` | — | Node-level shared project scripts manifest |
| `discussion-modes.json` | — | Optional user-level custom discussion mode manifest |

macOS caps a socket path at 103 bytes (Linux and Windows at 107). When `--root` is too deep for that, such as the desktop's standalone data directory `~/Library/Application Support/top.onemolchuan.code.desktop/standalone-node`, `run/node.sock` and `run/tmux.sock` move to `~/.trizano/run/<directory hash>/` and `orch/s.sock` to another such directory; the Hub's `ssh/` does the same. Every other file stays put.

On SSH and WSL Nodes, `<remote-dir>` (default `~/.trizano`) is split into two subtrees: `bin/<build>/trizano-h3` holds immutable versioned binaries, and `node/` is the Node state directory described above.

## One-Line Installation

The fastest way to install Trizano on Linux, macOS, or Windows is the unified setup script from GitHub Releases.

### Linux & macOS (`setup.sh`)

```bash
curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh | sh
```

When run interactively, `setup.sh` asks which role this host will play and downloads only the minimal artifact required:
- **Hub + local Node** (`--role hub`), **entry-only** (`--role entry`), or **backup Entry** (`--role join`): downloads `trizano_<version>_<os>_<arch>.tar.gz`, verifies it against `SHA256SUMS`, atomically replaces `~/.trizano/app/`, creates symlinks in `~/.local/bin/`, and execs `trizano-carbon setup`.
- **Reverse Node** (`--role node`): downloads only the standalone `trizano-h3_<os>_<arch>` binary into `~/.trizano/app/trizano-h3`, verifies `SHA256SUMS`, symlinks `~/.local/bin/trizano-h3`, and execs `trizano-h3 setup`.

Non-interactive / scripted flags:

```bash
# Reverse node with pre-filled Hub URL and no prompts
curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh \
  | sh -s -- --role node --hub https://code.example.com --yes

# Pin a version and forward extra arguments after -- to the setup wizard
curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh \
  | sh -s -- --role entry --version v0.11.0 --yes -- --origin https://code.example.com
```

### Windows Reverse Node (`setup.ps1`)

```powershell
$env:TRIZANO_HUB="https://code.example.com"; irm https://github.com/1molchuan/Trizano/releases/latest/download/setup.ps1 | iex
```

`setup.ps1` downloads `trizano-h3_windows_<arch>.exe`, verifies `SHA256SUMS`, installs into `%LOCALAPPDATA%\Trizano\bin\`, adds that directory to the user `PATH`, and launches `trizano-h3 setup` (no Administrator privileges required).

## Getting the Binaries

Each GitHub Release ships Hub archives (`trizano_<version>_linux_amd64.tar.gz`, `linux_arm64`, `darwin_arm64`, `darwin_amd64`), six standalone Node binaries (`trizano-h3_<os>_<arch>[.exe]`), `setup.sh`, `setup.ps1`, and a unified `SHA256SUMS` covering every release file. Each Hub archive contains `trizano-carbon`, the local Node `trizano-h3`, and `dist/` (`trizano-h3_<os>_<arch>`, which the Hub uses to install and upgrade SSH, WSL, Windows, and Reverse Nodes). Keep all three in the **same directory**, because `trizano-carbon` looks beside itself for `trizano-h3` and `dist/` by default (`--node-bin` and `--node-dist`). You can also build the same `bin/` layout from source with `make build`.

## Background Service & Logs

Both `trizano-carbon` and `trizano-h3` include built-in `service` and `logs` subcommands for managing a per-user background service without root/Administrator privileges:

```bash
# Hub: pass hub startup flags after --
trizano-carbon service install -- --origin https://code.example.com
trizano-carbon service status
trizano-carbon logs [-n 50] [-f]
trizano-carbon service uninstall

# Reverse Node: always registers `trizano-h3 serve` (optionally with --root DIR)
trizano-h3 service install [--root ~/.trizano/node]
trizano-h3 service status
trizano-h3 logs [-n 50] [-f]
trizano-h3 service uninstall
```

Re-running `service install` replaces the unit definition and restarts the service.

| Platform | Service Backend | Unit / Task Path | Logs Source (`logs`) |
|---|---|---|---|
| **Linux** | `systemd --user` | `~/.config/systemd/user/<name>.service` | `journalctl --user -u <name>.service` |
| **macOS** | `launchd` (`gui/<uid>`) | `~/Library/LaunchAgents/top.onemolchuan.<name>.plist` | `~/Library/Logs/Trizano/<name>.log` |
| **Windows** | Task Scheduler (`ONLOGON`, `LIMITED`) | `\Trizano\<name>` | `~/.trizano/node/node.log` (`hub.log` for Hub) |

On Linux, enable user lingering (`sudo loginctl enable-linger "$USER"`) so user units keep running after you disconnect from SSH; `service status` warns if linger is disabled. If `systemd --user` is unavailable on a minimal container/host, `service install` reports the error along with the equivalent foreground command.

## Manual Service Templates

Ready-to-use service templates for macOS (`launchd`) and Linux (`systemd` user units) remain available under `deploy/` in the repository if you prefer managing unit files manually. Copy the relevant template and replace the placeholder domain and username.

### macOS (`launchd`)

The template is `deploy/launchd/top.onemolchuan.trizano-carbon.plist`. Place `trizano-carbon` (along with `trizano-h3` and `dist/` as needed) in `/usr/local/bin/`, then copy the plist into your user LaunchAgents directory:

```bash
mkdir -p ~/Library/LaunchAgents ~/Library/Logs
cp deploy/launchd/top.onemolchuan.trizano-carbon.plist ~/Library/LaunchAgents/
```

Edit `~/Library/LaunchAgents/top.onemolchuan.trizano-carbon.plist`:
- Replace `https://YOUR_DOMAIN_HERE` after `--origin` with your external HTTPS origin (add more `--origin` pairs if needed).
- Replace `/Users/YOUR_USER/Library/Logs/trizano-carbon.log` in both `StandardOutPath` and `StandardErrorPath` with your actual home directory path (`launchd` does not expand `~`).
- For an entry-only host that does not run a local Node, append `<string>--no-local-node</string>` inside `ProgramArguments`.

The template sets `RunAtLoad` and `KeepAlive` by default. Load, inspect logs, and reload after edits:

```bash
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/top.onemolchuan.trizano-carbon.plist
tail -f ~/Library/Logs/trizano-carbon.log

# Reload after editing the plist
launchctl bootout gui/$(id -u)/top.onemolchuan.trizano-carbon
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/top.onemolchuan.trizano-carbon.plist
```

### Linux (`systemd` User Unit)

The template is `deploy/systemd/trizano-carbon.service`, which launches `%h/.local/bin/trizano-carbon` with `Restart=on-failure` and `RestartSec=5`. Install `trizano-carbon` (plus `trizano-h3` and `dist/` as needed) into `~/.local/bin/`, then copy the unit file:

```bash
mkdir -p ~/.config/systemd/user
cp deploy/systemd/trizano-carbon.service ~/.config/systemd/user/
```

Edit `~/.config/systemd/user/trizano-carbon.service` to replace `https://YOUR_DOMAIN_HERE`; on an entry-only host, append `--no-local-node` to `ExecStart`. Enable the unit and user lingering so it stays running across logouts and reboots:

```bash
systemctl --user daemon-reload
systemctl --user enable --now trizano-carbon.service
sudo loginctl enable-linger "$USER"
journalctl --user -u trizano-carbon.service -f
```

## HTTPS and Entry-Only Deployment

Browser passkeys require a secure context (HTTPS or `localhost`), so remote access to the Hub must sit behind an HTTPS reverse proxy or tunnel whose external URL matches `--origin`:

- **Tailscale Serve (recommended, restricted to your tailnet)**: Run `tailscale serve --bg http://127.0.0.1:47900` and pass the assigned `https://<host>.<tailnet>.ts.net` URL to `--origin`.
- **Cloudflare Tunnel (public HTTPS without a public IP or open ports)**: Map your hostname to `http://127.0.0.1:47900` in `~/.cloudflared/config.yml` or the Zero Trust dashboard, run `cloudflared tunnel run`, and pass `https://<your-domain>` to `--origin`.
- **Caddy (public IP with your own domain)**: Configure `/etc/caddy/Caddyfile` with response buffering disabled so streaming events arrive immediately (Caddy handles WebSockets automatically):

```caddyfile
code.example.com {
	reverse_proxy 127.0.0.1:47900 {
		flush_interval -1
	}
}
```

**Entry-only deployment (`--no-local-node`)**: If a lightweight VPS serves strictly as a Hub Entry without running coding agents locally, start `trizano-carbon` with `--no-local-node`. You do not need a local `trizano-h3` binary and no local Node is registered. Keep `dist/` beside `trizano-carbon` if you still want this Entry to push automatic updates to Reverse Nodes.

## Adding Nodes

![Outbound Hub-connected nodes vs. Reverse Nodes behind NAT](../assets/node-modes-en.svg)

Trizano supports five Node connection modes. The first four are dialed outbound by the Hub (configured in **Settings → Machines** (「设置 → 机器」) or via `NodeService.AddNode`), while the fifth dials outbound from the Node back to the Hub.

### Local Node

Unless `--no-local-node` is set, the Hub automatically registers its own host as the local Node on startup (the ID is the lowercase slug of the first hostname label, e.g. `Mac-mini.local` → `mac-mini`, persisted in `hub.db` as `local_node_id`). `LocalDialer` (`server/hub/nodes/dial.go`) runs `<node-bin> attach` to start and connect to the local daemon. The local Node cannot be removed while enabled.

### SSH Node (Linux / macOS)

The Hub connects to remote hosts using the system OpenSSH client—reusing `~/.ssh/config`, `ProxyJump`, `ssh-agent`, and keys—with `ControlMaster=auto` (`ControlPersist=10m`, except when the Hub runs on Windows; see `server/hub/sshx/sshx.go`). In the UI, pick a host discovered by `ListSshHosts` or enter `[user@]host` directly.

`RemoteDialer` (`server/hub/nodes/remote.go`) handles first-time setup automatically with no remote runtime prerequisites and no SFTP dependency:
1. Runs `uname -sm` to detect OS and architecture (30 s timeout), selects `trizano-h3_<os>_<arch>` from `--node-dist`, and computes the first 12 hex characters of its SHA-256 as the build ID.
2. Checks whether `<remote-dir>/bin/<build>/trizano-h3` already exists via `test -x`. If missing, streams it with `dd of=….partial bs=65536` (5 min timeout), runs `chmod 700`, verifies `sha256sum` (`shasum -a 256` on macOS), and atomically moves it into place with `mv`.
3. Executes `<remote-dir>/bin/<build>/trizano-h3 attach --root <remote-dir>/node` and establishes an h2c connection over its stdio.

### WSL Distro Node

A WSL distribution connects as an independent Node using the same `RemoteDialer` install-and-attach pipeline prefixed with `wsl.exe -d <distro> --exec`:
- **Hub running on Windows**: Leave the SSH target blank and enter only the WSL distro name; the Hub runs `wsl.exe -d <distro> --exec …` locally (with `WSL_UTF8=1`).
- **WSL on a remote Windows host**: Fill in both the SSH target and the WSL distro name; the Hub runs `ssh <host> wsl.exe -d <distro> --exec …`.

Because Windows OpenSSH passes command lines through its default shell first, each step executes a single binary with plain-character arguments (`A-Za-z0-9._/=-`)—never shell scripts—and queries `printenv HOME` to obtain the absolute home path inside the distro. Distro names must match `^[A-Za-z0-9._-]{1,64}$`.

### Windows Native Node

When you add an SSH Node with no WSL distro and remote `uname -sm` fails (for a reason other than an SSH exit code 255 disconnect), the Hub automatically runs a PowerShell probe (`server/hub/nodes/winprobe.go`) to check whether the target is Windows and collect its CPU architecture, OpenSSH `DefaultShell`, and installed WSL distros. Confirmed Windows hosts are handled by `server/hub/nodes/windows.go`:
- **Prerequisites**: Remote OpenSSH `DefaultShell` must be `cmd.exe`, Windows PowerShell, or PowerShell 7 (shells like Git Bash rewrite command lines; the Hub returns an explicit error pointing to `HKLM\SOFTWARE\OpenSSH\DefaultShell`), and `sshd` must have the SFTP subsystem enabled.
- **Install and launch**: Checks whether the build exists via PowerShell `Test-Path`; if missing, uploads `.partial` using `sftp -b -` with incremental `-mkdir` and `rename` to `trizano-h3.exe`. It then launches `.\.trizano\bin\<build>\trizano-h3.exe attach --root .\.trizano\node` (or an absolute `C:\…` path). When spawning the daemon, the Node detaches from the OpenSSH job object so it stays alive in the background.
- **Caveats**: Under Win32-OpenSSH public-key logins, Windows Credential Manager and DPAPI are unavailable (affecting `git push` or `gh` when backed by Git Credential Manager, but not file-based agent credentials). Windows lacks `tmux`, so terminals do not persist across daemon restarts. The Unix socket path under `--root` must stay shorter than 108 bytes.

### Reverse Node (`trizano-h3 join` + `serve`)

Use Reverse Nodes for machines behind NAT, without a public IP, or where you do not want to expose `sshd`. The Node initiates an outbound connection to the Hub (see `server/node/join.go`, `server/cmd/trizano-h3/main.go`).

1. **Initial enrollment**: Run on the target machine:

```bash
trizano-h3 join https://code.example.com [--title gpu-box] [--root ~/.trizano/node]
```

Only `https://` URLs are accepted by default (except loopback `localhost` / `127.0.0.1` / `::1`); pass `--allow-insecure-http` explicitly for plain-HTTP LAN setups. The command generates `<root>/node_key.pem`, verifies and pins the Hub's identity public key, and prints a 6-digit verification code.
2. **Approve**: Enter the 6-digit code manually in the approval card on any signed-in web or Android client, or run `trizano-carbon approve <6-digit-code>` on the Hub host. Once approved, the Node writes the Roster root and bootstrap Entry to `<root>/entries.json` (`0600`). If the machine is already pinned to a different Hub, delete `entries.json` manually before joining a new Hub.
3. **Run persistently**: Run `trizano-h3 service install` (passing `--root` if you used a custom directory), or start `trizano-h3 serve` with your own unit (on Linux, the `deploy/systemd/trizano-h3.service` template is still available):

```bash
trizano-h3 service install
# On Linux, keep user services running after SSH logout:
sudo loginctl enable-linger "$USER"
```

When `trizano-h3 serve` starts, it checks `<root>/bin/<build>/` for a newer installed build pushed by an Entry (higher release version when both are release builds, otherwise the most recently installed build) and switches to it immediately so service restarts do not fall back to the initially installed binary. The legacy `--connect` flag from older service units is deprecated (kept as a no-op for backward compatibility); `serve` automatically connects to every Entry with a configured origin in `entries.json` and the Roster.

## Backup and Restore

All persistent Hub state resides in `<data>/identity.pem` and `<data>/hub.db`. `trizano-carbon backup` and `trizano-carbon restore` package them using `age` scrypt passphrase encryption and support live online backups while the Hub is running (`server/hub/backup.go`, `server/cmd/trizano-carbon/backup.go`).

```bash
# Online backup (SQLite VACUUM INTO consistent snapshot + age passphrase encryption)
trizano-carbon backup [--data ~/.trizano/hub] --out ~/trizano-hub.age

# Non-interactive usage (e.g. cron jobs) via environment variable
TRIZANO_BACKUP_PASSPHRASE='your-strong-passphrase' trizano-carbon backup --out ~/trizano-hub.age
```

**Stop the Hub before restoring** (the command checks `admin.sock` and refuses to run if the Hub is still active):

```bash
# Restores directly into an empty target directory; pass --force for a non-empty directory
# (the previous directory is moved to <DIR>.bak-YYYYMMDD-HHMMSS)
trizano-carbon restore [--data ~/.trizano/hub] --in ~/trizano-hub.age [--force]
```

Restore validates the `trizano-backup-v1` header and decrypts the archive completely before touching the target directory, so a wrong passphrase or corrupted file leaves existing data untouched. Backups do **not** include `~/.ssh` private keys, per-Node session databases (`~/.trizano/node/state.db`), or local client configs. In multi-Entry deployments, always keep an off-site backup of the **root Entry**—see [Multi-Entry & Failover](Multi-Entry.md).

## Management Commands

While the Hub is running, the local owner can manage device pairings, Node/Entry enrollments, and authorized devices via `trizano-carbon` subcommands over `<data>/admin.sock` (`server/cmd/trizano-carbon/admin.go`). Every subcommand accepts `--data DIR` for non-default data directories:

| Command | Purpose |
|---|---|
| `trizano-carbon pairings` | List all pending device pairings and Node/Entry enrollments (with 6-digit code, source IP, proof status, and remaining TTL) |
| `trizano-carbon approve <CODE>` | Approve a device pairing, Reverse Node enrollment, or new Entry join by 6-digit code (or request ID) |
| `trizano-carbon deny <CODE>` | Reject the corresponding pairing or enrollment request |
| `trizano-carbon devices` | List all authorized devices in the Roster with type, pairing time, and last-seen time on this Entry |
| `trizano-carbon revoke <DEVICE>` | Revoke a device (`<ID>` or `devices/<ID>`), removing it from the Roster and immediately disconnecting all active sessions |

Two additional offline/initialization subcommands—`trizano-carbon entry join` and `trizano-carbon roster reset`—are documented in [Multi-Entry & Failover](Multi-Entry.md). If all Entries are unreachable, you can inspect Sessions and approve tool calls directly on a Node with `trizano-h3 admin`; see [Node Internals](Node-Internals.md).

## Upgrading

For routine upgrades, replace `trizano-carbon`, the local `trizano-h3`, and the cross-platform binaries in `dist/` on the Hub host, then restart the Hub—you do not need to log into remote machines manually. On reconnect, the Hub compares each Node's reported version and build hash: between release versions (`MAJOR.MINOR.PATCH`), Nodes **only upgrade forward**; if either side is a dev build, replacement follows the build hash (dev builds for Reverse Nodes are pushed only by the Roster root Entry). Idle Nodes upgrade immediately (local/SSH Nodes hand off to the new build; Reverse Nodes receive the push and switch in place). If any Turn is active, the Node is marked pending update and upgrades automatically as soon as the last active Turn finishes. Old build directories are cleaned up automatically on Node startup. See [Node Internals](Node-Internals.md) for build hash and process handoff details.

### Upgrading the Hub

Release builds of the Hub check GitHub Releases 1 minute after startup and every 6 hours thereafter, without upgrading silently in the background. When a newer release is found, any signed-in client prompts you and lets you trigger the upgrade from **Settings → About → Hub** with a single confirmation (running agent Turns on Nodes are not interrupted):

1. The Hub downloads `SHA256SUMS` and `trizano_<version>_<os>_<arch>.tar.gz`, verifying the SHA-256 digest before extracting.
2. It extracts the archive to a sibling `<AppDir>.next` directory and runs `trizano-carbon version` to confirm the binary reports the target version.
3. It atomically swaps `<AppDir>.next` and `<AppDir>` (`renameat2` on Linux, `renamex_np` on macOS), moves the previous installation to `<AppDir>.prev`, closes its sockets and database cleanly, and restarts in place via `syscall.Exec` (keeping the same PID so `systemd` and `launchd` are unaffected).
4. Clients reconnect within a few seconds, and the new Hub automatically upgrades Nodes as they become idle.

Self-upgrade is disabled—with the reason shown in the client—for development builds, desktop standalone mode (which updates with the desktop app), platforms other than Linux and macOS, install directories containing files outside `trizano-carbon`, `trizano-h3`, and `dist/`, or Hubs started with `--node-bin` / `--node-dist` pointing outside the install directory. In those cases (or when upgrading from v0.11.0 or earlier), run the installer on the Hub host:

```bash
curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh | sh
```

To roll back manually after an in-place upgrade, stop the Hub, swap `<AppDir>.prev` back to `<AppDir>`, and start the Hub again.

### Upgrading to v0.10.0 (Breaking)

v0.10.0 renames the remaining legacy `molchuan` identifiers in the protocol layer (RPC paths, HTTP headers, signing domains). Older clients and Nodes cannot talk to a v0.10.0 Hub, so upgrade everything in one go:

1. Stop the old Hub.
2. Stop the Node daemon on every machine with the **old** binary: `trizano-h3 stop`, or kill the process whose PID is in `~/.trizano/node/run/node.lock`. The new Hub cannot replace old Nodes automatically because they speak the old protocol.
3. Deploy and start the new Hub. The Roster is re-signed under the new signing domain automatically, so paired devices do not need to pair again (in multi-entry setups, upgrade the Roster root Entry first). The Hub installs the new Node binary on each machine; on first start each Node drops its old Roster statements and receives the new ones from the Hub.
4. Clients: browsers sign in again with their passkey; the desktop app signs in again by itself after upgrading to v0.10.0; Android must pair once more (its device key moved to a new keystore alias).
5. Backups made with `trizano-carbon backup` before v0.10.0 cannot be restored by v0.10.0; take a new backup after upgrading.

Deployments on v0.8.0 or earlier (binaries still named `molchuan`) must upgrade to v0.9.x first to migrate their data directories, then to v0.10.0.

## Related Pages

- [Network Topology & Data Paths](Network-Topology.md) — connection paths, WebSocket bridges, and default ports across clients and Nodes
- [Multi-Entry & Failover](Multi-Entry.md) — multi-Entry setup, Roster sync, automatic client failover, and root Entry recovery
- [Security Model](Security.md) — authentication, pairing rules, ticket renewal, proxy isolation, and threat model
- [Node Internals](Node-Internals.md) — build hashes, in-place upgrades, and `trizano-h3 admin` emergency access
