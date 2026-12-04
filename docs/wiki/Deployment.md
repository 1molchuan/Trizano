# Deployment

> 🌐 **English** · [简体中文](Deployment-zh.md)

This condensed guide covers deploying a self-hosted Trizano Hub (`trizano-carbon`), exposing it over HTTPS, running it as a background service, adding Nodes (`trizano-h3`), and upgrading—including migrating from the legacy `molchuan` binary names.

For the full operational reference (data directory layout, encrypted `backup`/`restore`, and all `trizano-carbon` admin commands), see [Deployment & Operations](Deployment-zh.md) (Chinese).

---

## Getting the Binaries

Starting with **v0.9.1**, every GitHub Release includes prebuilt Hub archives:

- `trizano_<version>_linux_amd64.tar.gz`
- `trizano_<version>_linux_arm64.tar.gz`
- `trizano_<version>_darwin_arm64.tar.gz`
- `trizano_<version>_darwin_amd64.tar.gz`

Each archive contains:
- `trizano-carbon` — the Hub binary
- `trizano-h3` — the local Node binary for the same platform
- `dist/` — cross-platform Node binaries (`trizano-h3_<os>_<arch>`, with `.exe` for Windows) that the Hub uploads automatically to SSH, WSL, Windows, and Reverse Nodes

Keep `trizano-carbon`, `trizano-h3`, and `dist/` in the **same directory**, since `trizano-carbon` looks beside itself for the latter two by default. You can also produce the same `bin/` layout from source with `make build`.

---

## Common Startup Flags

`trizano-carbon` binds only to loopback (`127.0.0.1:47900`) by default and expects an HTTPS reverse proxy or tunnel in front of it.

| Flag | Default | Description |
|---|---|---|
| `--listen` | `127.0.0.1:47900` | Listen address for the web UI and API (HTTP/1.1 + h2c) |
| `--origin` | *(none, repeatable)* | External HTTPS origin browsers use to reach the Hub (e.g. `https://code.example.com`). Local `http://localhost:<port>` is always allowed automatically. |
| `--data` | `~/.trizano/hub` | Hub state directory (also accepted by management subcommands) |
| `--no-local-node` | `false` | Do not register or start a local Node—use on entry-only hosts |
| `--node-bin` | `<dir of trizano-carbon>/trizano-h3` | Path to the local Node binary |
| `--node-dist` | `<dir of trizano-carbon>/dist` | Directory of cross-platform `trizano-h3_<os>_<arch>` binaries for remote Nodes |
| `--ssh-config` | `~/.ssh/config` | SSH config file used for host discovery and SSH connections |

When multiple `--origin` flags are provided, browsers may authenticate with passkeys on any listed origin, and the **first** `--origin` is published in the Roster as this Entry's external URL. For the complete flag list (`--node-root`, `--remote-dir`) and `~/.trizano/hub` / `~/.trizano/node` directory layouts, see [Deployment & Operations](Deployment-zh.md) (Chinese).

---

## Running as a Persistent Service

Ready-to-use templates live under `deploy/` in the repository.

### macOS (`launchd`)

Place `trizano-carbon`, `trizano-h3`, and `dist/` in `/usr/local/bin/`, then copy `deploy/launchd/top.onemolchuan.trizano-carbon.plist`:

```bash
mkdir -p ~/Library/LaunchAgents ~/Library/Logs
cp deploy/launchd/top.onemolchuan.trizano-carbon.plist ~/Library/LaunchAgents/
```

Edit `~/Library/LaunchAgents/top.onemolchuan.trizano-carbon.plist`:
- Replace `https://YOUR_DOMAIN_HERE` with your external HTTPS origin (add additional `--origin` pairs if needed).
- Replace `/Users/YOUR_USER/Library/Logs/trizano-carbon.log` in both `StandardOutPath` and `StandardErrorPath` with your real home path (`launchd` does not expand `~`).
- Append `<string>--no-local-node</string>` inside `ProgramArguments` for an entry-only host.

Load, inspect logs, and reload after edits:

```bash
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/top.onemolchuan.trizano-carbon.plist
tail -f ~/Library/Logs/trizano-carbon.log

# Reload after editing the plist
launchctl bootout gui/$(id -u)/top.onemolchuan.trizano-carbon
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/top.onemolchuan.trizano-carbon.plist
```

### Linux (`systemd` User Service)

Install `trizano-carbon`, `trizano-h3`, and `dist/` into `~/.local/bin/`, then copy `deploy/systemd/trizano-carbon.service`:

```bash
mkdir -p ~/.config/systemd/user
cp deploy/systemd/trizano-carbon.service ~/.config/systemd/user/
```

Edit `~/.config/systemd/user/trizano-carbon.service` to replace `https://YOUR_DOMAIN_HERE` (and append `--no-local-node` to `ExecStart` on an entry-only VPS). Then enable the service and user lingering so it stays up across logouts and reboots:

```bash
systemctl --user daemon-reload
systemctl --user enable --now trizano-carbon.service
sudo loginctl enable-linger "$USER"
journalctl --user -u trizano-carbon.service -f
```

---

## HTTPS and Entry-Only Deployment

Browser passkeys require a secure context (HTTPS or `localhost`), so remote access always goes through an HTTPS front end matching `--origin`:

- **Tailscale Serve** *(recommended, private to your tailnet)*:
  ```bash
  tailscale serve --bg http://127.0.0.1:47900
  ```
  Pass the printed `https://<host>.<tailnet>.ts.net` URL to `--origin`.
- **Cloudflare Tunnel** *(public HTTPS without opening ports or owning a public IP)*:
  Point your hostname to `http://127.0.0.1:47900` in `~/.cloudflared/config.yml` or the Zero Trust dashboard, run `cloudflared tunnel run`, and pass `https://<your-domain>` to `--origin`.
- **Caddy** *(public VPS with your own domain)*:
  Disable response buffering so streaming events arrive immediately (WebSockets work out of the box):
  ```caddyfile
  code.example.com {
      reverse_proxy 127.0.0.1:47900 {
          flush_interval -1
      }
  }
  ```

**Entry-only VPS (`--no-local-node`)**: If a lightweight cloud VPS serves only as a Hub Entry without running coding agents locally, start it with `--no-local-node`. You do not need a local `trizano-h3` binary, though keeping `dist/` next to `trizano-carbon` still allows the Entry to push automatic updates to Reverse Nodes. For redundant multi-entry failover, see [Multi-Entry & Failover](Multi-Entry-zh.md) (Chinese).

---

## Adding Nodes

![Outbound Hub-connected nodes vs. Reverse Nodes behind NAT](../assets/node-modes-en.svg)

Trizano supports five Node types. The first four are dialed outbound by the Hub and configured in **Settings → Machines** (「设置 → 机器」); the fifth dials back to the Hub from behind NAT.

### 1. Local Node
Registered automatically when `trizano-carbon` starts without `--no-local-node` (Node ID derived from the host's short hostname, e.g. `Mac-mini.local` → `mac-mini`). Cannot be removed while enabled.

### 2. SSH Node (Linux / macOS)
Uses your system OpenSSH client—reusing `~/.ssh/config`, `ProxyJump`, `ssh-agent`, keys, and `ControlMaster` multiplexing. Add a host from the discovered SSH list or enter `[user@]host`.

On first connect, the Hub automatically detects `uname -sm`, uploads the matching binary from `dist/` over SSH (no SFTP or remote runtime needed), verifies its SHA-256, and starts `trizano-h3 attach`. Make sure passwordless SSH works cleanly with no interactive prompts.

### 3. WSL Distro Node
Uses the same automatic upload and attach pipeline via `wsl.exe -d <distro> --exec`:
- **Hub on Windows**: Leave the SSH target empty and enter only the WSL distro name.
- **WSL on a remote Windows host**: Fill in both the SSH target and the WSL distro name.

### 4. Windows Native Node
Add a Windows host as an SSH node without a WSL distro. When `uname -sm` fails, the Hub automatically probes PowerShell, uploads `trizano-h3.exe` over SFTP, and launches the daemon detached from the OpenSSH job object.

Requirements and caveats:
- Remote OpenSSH `DefaultShell` must be `cmd.exe`, Windows PowerShell, or PowerShell 7 (not Git Bash), and the `sshd` SFTP subsystem must be enabled.
- Windows Credential Manager / DPAPI is unavailable under Win32-OpenSSH public-key logins (affects GCM-backed `git push` / `gh`, not file-based agent credentials). Windows has no `tmux`, so terminals do not survive daemon restarts, and the socket path under `--root` must stay under 108 bytes.

### 5. Reverse Node (`trizano-h3 join` + `serve`)
For hosts behind NAT, without a public IP, or where you do not want to expose `sshd`:

1. **Register the Node once**:
   ```bash
   trizano-h3 join https://code.example.com --title gpu-box
   ```
   (`https://` is required except for loopback; pass `--allow-insecure-http` only for plain-HTTP LANs.) The command generates `~/.trizano/node/node_key.pem`, pins the Hub's identity key, and prints a 6-digit code.
2. **Approve**: Enter the 6-digit code in any signed-in client, or run `trizano-carbon approve <6-digit-code>` on the Hub host. Once approved, the Node saves the Roster root and bootstrap Entry to `~/.trizano/node/entries.json`. (To re-join a different Hub later, delete `entries.json` first.)
3. **Run persistently**: Execute `trizano-h3 serve`, or install the Linux user service template `deploy/systemd/trizano-h3.service`:
   ```bash
   cp deploy/systemd/trizano-h3.service ~/.config/systemd/user/
   systemctl --user daemon-reload
   systemctl --user enable --now trizano-h3.service
   sudo loginctl enable-linger "$USER"
   ```

---

## Upgrading

For routine upgrades, replace `trizano-carbon`, the local `trizano-h3`, and `dist/` on the Hub host, then restart the Hub. You do not need to SSH into remote Nodes manually:

- On reconnect, the Hub compares each Node's version and build hash. Between release versions (`MAJOR.MINOR.PATCH`), Nodes only upgrade forward; dev builds replace by hash.
- Idle Nodes upgrade immediately. Nodes with active Turns show an **Update pending** (「待更新」) badge and upgrade automatically as soon as their last active Turn finishes.

### Upgrading from the Legacy `molchuan` Name (v0.8.0 and Earlier)

Versions up to v0.8.0 used the binaries `molchuan` (Hub) and `molchuan-node` (Node) with data under `~/.1molchuan/`. Current versions use `trizano-carbon`, `trizano-h3`, and `~/.trizano/`. Paired devices, the Roster, and session history are preserved—clients do not need to re-pair.

- **Hub**: Stop the old `molchuan` process first, switch your `launchd` / `systemd` unit to the new template, and start `trizano-carbon`. With the default data directory, `trizano-carbon` automatically moves `~/.1molchuan/hub` to `~/.trizano/hub` on first start (and refuses to start if the old Hub is still running). Custom `--data` paths are used as-is without migration.
- **Local, SSH, WSL, and Windows Nodes**: Handled automatically. The new Hub installs `trizano-h3` under `~/.trizano/bin/<build>/`, waits for any active Turns on the old daemon to finish, stops the old daemon, moves `~/.1molchuan/node` to `~/.trizano/node`, and cleans up `~/.1molchuan/bin`. (If running `trizano-h3 serve` manually while an old daemon is still up, stop the old one first with `molchuan-node stop`.)
- **Reverse Nodes**: Pushing a new build keeps the daemon running in its existing `~/.1molchuan/node` directory. To move to `~/.trizano/node`, stop the old service, install `trizano-h3.service`, and start it without `--root`—it migrates automatically on first launch.
- **Managed skills**: Nodes write the new `trizano-delegation` skill and remove unmodified copies of `molchuan-delegation`.
- **Per-repository `.molchuan/` directories**: Custom discussion modes and project scripts under `.molchuan/` are **not** renamed automatically—rename the directory to `.trizano/` manually. Existing `load("@molchuan//discussion.star", …)` statements remain compatible, but new scripts should use `@trizano//discussion.star`.
- **Environment variables**: Agent subprocess environment variables changed from `MOLCHUAN_*` to `TRIZANO_*` and take effect automatically for new agent processes after Node upgrade.

---

## Further Reading (Chinese)

- [Deployment & Operations (Full Reference)](Deployment-zh.md) (Chinese) — complete flag reference, Hub/Node data directory layouts, `trizano-carbon backup` / `restore`, and `trizano-carbon` admin CLI (`pairings`, `approve`, `deny`, `devices`, `revoke`)
- [Network Topology & Data Paths](Network-Topology-zh.md) (Chinese) — exact connection paths for every client and Node type
- [Multi-Entry & Failover](Multi-Entry-zh.md) (Chinese) — running active/standby Entries and Roster recovery
- [Security Model](Security-zh.md) (Chinese) — authentication, Roster signatures, and threat model
- [Node Internals](Node-Internals-zh.md) (Chinese) — build hashes, in-place upgrades, and `trizano-h3 admin`
