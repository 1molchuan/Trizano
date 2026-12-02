# 部署 Trizano（molchuan）入口服务

本目录提供 macOS（`launchd`）和 Linux（`systemd` 用户级单元）的常驻服务模板。`molchuan` 默认只监听 `127.0.0.1:47900`，外网 HTTPS 访问交给 Tailscale Serve 或 Cloudflare Tunnel。

## macOS（launchd）

1. 将 `molchuan`（以及同目录的 `molchuan-node` 和 `dist/`，如果本机要跑节点或管 SSH 节点）放到 `/usr/local/bin/`（或自定义路径）。
2. 复制并修改模板：

```bash
mkdir -p ~/Library/LaunchAgents ~/Library/Logs
cp deploy/launchd/top.onemolchuan.molchuan.plist ~/Library/LaunchAgents/
```

编辑 `~/Library/LaunchAgents/top.onemolchuan.molchuan.plist`：
- 把 `https://YOUR_DOMAIN_HERE` 改成你的对外 HTTPS 地址（可重复多个 `--origin`）；
- 把 `/Users/YOUR_USER/Library/Logs/molchuan.log` 里的 `YOUR_USER` 改成你的 macOS 用户名（launchd 不会展开 `~`）；
- 如果这台机器只做入口不跑本机节点，在 `ProgramArguments` 里追加 `<string>--no-local-node</string>`。

3. 加载并启动：

```bash
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/top.onemolchuan.molchuan.plist
tail -f ~/Library/Logs/molchuan.log
```

停止或更新配置后重载：

```bash
launchctl bootout gui/$(id -u)/top.onemolchuan.molchuan
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/top.onemolchuan.molchuan.plist
```

## Linux（systemd 用户级单元）

1. 将 `molchuan`（以及需要的 `molchuan-node` 和 `dist/`）安装到 `~/.local/bin/`。
2. 复制并修改单元文件：

```bash
mkdir -p ~/.config/systemd/user
cp deploy/systemd/molchuan.service ~/.config/systemd/user/
```

编辑 `~/.config/systemd/user/molchuan.service`，把 `https://YOUR_DOMAIN_HERE` 改成你的对外 HTTPS 地址；若在 VPS 上只作入口不跑本机节点，在 `ExecStart` 末尾加上 `--no-local-node`。

3. 启用常驻并启动：

```bash
systemctl --user daemon-reload
systemctl --user enable --now molchuan.service
# 允许退出登录后服务继续运行
sudo loginctl enable-linger "$USER"
journalctl --user -u molchuan.service -f
```

## 对外提供 HTTPS

### 方式一：Tailscale Serve（推荐，仅限 tailnet 内访问）

```bash
tailscale serve --bg http://127.0.0.1:47900
```

查看分配到的 HTTPS 地址（如 `https://mac-mini.tailnet-xxxx.ts.net`），将其填进 `--origin`。

### 方式二：Cloudflare Tunnel（公网可达）

在 Cloudflare Zero Trust 控制台创建 Tunnel（或本地配置 `~/.cloudflared/config.yml`），将你的域名指向 `http://127.0.0.1:47900`：

```yaml
tunnel: <TUNNEL_ID>
credentials-file: /path/to/<TUNNEL_ID>.json
ingress:
  - hostname: code.example.com
    service: http://127.0.0.1:47900
  - service: http_status:404
```

运行 `cloudflared tunnel run`，并在 `molchuan` 的启动参数里配置 `--origin https://code.example.com`。

## 加密备份与恢复

入口的身份密钥（`identity.pem`）和数据库（`hub.db`）保存在 `~/.1molchuan/hub`。可随时在线备份（使用 SQLite `VACUUM INTO` 快照 + `age` 口令加密）：

```bash
# 交互输入两次口令；非交互环境可设置环境变量 MOLCHUAN_BACKUP_PASSPHRASE
molchuan backup --out ~/trizano-hub.age

# 恢复前先停止正在运行的 hub；目标目录非空时加 --force（旧目录会移到 <DIR>.bak-<时间戳>）
molchuan restore --in ~/trizano-hub.age [--force]
```

不备份 `~/.ssh` 私钥、各节点自己的会话状态，以及桌面端/安卓客户端本地数据。
