# 常见问题与排错

> 🌐 [English](FAQ.md) · **简体中文**

本页汇总从入门到运维最常遇到的问题，按场景分成四个部分，可以直接按症状查找。

---

## 一、入门与隐私

### Trizano 收费吗？需要填 API Key 吗？

**不收费，也不需要往 Trizano 里填 API Key。**

- Trizano 是自托管的开源软件（AGPL-3.0 协议），没有订阅费，也不提供任何中转代理或付费额度。
- 它直接调用你机器上已经装好的官方智能体 CLI（`claude`、`codex`、`agy`、`opencode`、`copilot`）。你在终端里用什么账号登录、配了什么订阅或 API Key，Trizano 就沿用那一套，模型费用只由各家 AI 厂商按你自己的账号计费。

### 我的代码和对话会上传到第三方吗？

**Trizano 本身没有任何官方云端服务器，也不做遥测上报。**

- **数据落盘位置**：你的代码留在各自节点机器的硬盘上；对话历史、附件、审阅基线和本地用量记录保存在节点本地数据库（`~/.trizano/node/state.db`）；已配对设备和名册保存在你自己的 Hub（`~/.trizano/hub/hub.db`）。
- **与外部模型厂商的通信**：真正把代码上下文和对话发往模型服务商的，是你选择的智能体 CLI 本身（例如 `claude` 连接 Anthropic、`codex` 连接 OpenAI 等），数据边界与你在终端里直接运行这些 CLI 完全一致。
- **远程访问链路**：如果通过 Tailscale Serve 访问 Hub，流量只在你自己的 Tailscale 私网内传输；如果通过 Cloudflare Tunnel，HTTPS 流量会经由 Cloudflare 边缘节点转发（如希望完全不经第三方边缘，优先使用 Tailscale Serve 或自备 VPS + Caddy）。

### 为什么新会话里找不到我已安装的 Claude / Codex 等智能体？

节点默认按命令名在 `PATH` 里查找 `claude`、`codex`、`agy`、`opencode`、`copilot`。启动时节点会自动读取一次你的交互式登录 shell 的整个登录环境（Windows 上读取系统与用户注册表 `Environment`；WSL 里优先使用 Linux 侧路径而非 `/mnt/c/...`）。如果依然找不到，按下面四步逐一排查：

1. **装完 CLI 才打开节点**：打开 **设置 → 智能体**，选中对应机器后点 **「重新探测」**。这一步会重新读取整个登录环境（Unix 读取交互式登录 shell，Windows 读取注册表）并重新扫描，不用重启节点。
2. **`PATH` 写在非标准配置里或 shell 启动太慢**：在 macOS / Linux 上，节点启动登录 shell 读取登录环境有 5 秒超时限制。如果 `nvm`、`fnm`、`~/.local/bin` 或 Homebrew 的路径不在 `$SHELL` 的常规启动脚本里，或者 shell 启动耗时超过 5 秒，节点就扫不到。
3. **手动指定绝对路径（最稳妥）**：在终端执行 `which claude`（Windows 用 `where.exe claude`）查出完整路径，打开 **设置 → 智能体**，填到对应智能体的 **「可执行文件」** 输入框里并保存，节点会立即校验并重新探测。
4. **检查是否被停用**：确认该智能体在 **设置 → 智能体** 中没有被手动关闭开关。

### 为什么智能体在终端里能用，在 Trizano 里却提示需要登录（如用 API Key 的 Grok Build）？

如果智能体通过环境变量鉴权（例如 Grok Build 使用 `GROK_CODE_XAI_API_KEY` / `XAI_API_KEY`），把 key 写进登录 shell 的配置文件（如 `~/.bashrc`、`~/.bash_profile` 或 `~/.zshrc`；Windows 用 `setx`），然后打开 **设置 → 智能体** 点 **「重新探测」**。节点会重新读取整个登录环境，不用重启节点，也不会打断正在运行的会话。

---

## 二、登录、配对与多端

### 为什么用 `http://127.0.0.1:47900` 打开网页无法登录？

浏览器登录依赖 WebAuthn（passkey），而浏览器安全规范不允许把 passkey 绑定到纯 IP 地址上（包括 `127.0.0.1`、`[::1]` 和局域网 IP），只认域名或本机例外 `localhost`。

**解决方法**：
- **本机访问**：把地址栏里的 `127.0.0.1` 改成 `localhost`，打开 `http://localhost:47900`（桌面端单机衍生 Web 默认是 `http://localhost:47910`）。
- **远程或局域网访问**：不要用 `http://<IP>:47900`，请通过 Tailscale Serve、Cloudflare Tunnel 或 Caddy 配好 HTTPS 域名，并把该地址写进 `trizano-carbon --origin`，详见 [部署与运维](Deployment-zh.md)。
- 如果浏览器提示版本过旧，请升级到 Chrome 132+、Safari 18.4+ 或其他支持现代 WebAuthn JSON 接口的浏览器。

### 出门在外，手机怎么连回家里的电脑？

有两种常见做法，都不需要家里有公网 IP：

- **最推荐（Tailscale 私网）**：在家里常开的电脑（或云服务器）和手机上都装好 Tailscale 并登录同一账号，按 [快速开始](Getting-Started-zh.md) 的 Tailscale 最小步骤用 `tailscale serve --bg http://127.0.0.1:47900` 开启私网 HTTPS，把地址填进安卓端即可。
- **公网域名（Cloudflare Tunnel）**：在家里机器跑 `cloudflared` 把 `127.0.0.1:47900` 映射到自己的 HTTPS 域名，手机不用开 VPN 也能连。详见 [部署与运维](Deployment-zh.md)。

安卓端不依赖 Google 推送服务（GMS），通过前台服务保活连接，出门锁屏也能实时收到审批和完成通知。

### 配对码过期了，或者已配对的旧手机丢了怎么办？

- **配对码过期**：6 位验证码有效期为 3 分钟。过期后在新设备上重新点一次配对，生成新的 6 位码再批准即可。
- **移除丢失或不再使用的设备**：
  - 在任意已登录客户端打开 **设置 → 设备**，找到对应设备直接移除；
  - 或者在 Hub 所在机器终端运行：

```bash
trizano-carbon devices            # 查看已配对设备列表和 ID
trizano-carbon revoke <设备ID>     # 立即吊销该设备并使其在所有入口下线
```

如果是多入口部署，设备吊销会写入名册并自动同步到全部入口。详见 [安全模型](Security-zh.md) 和 [多入口与容灾](Multi-Entry-zh.md)。

---

## 三、节点与运行异常

### 节点显示离线怎么排查？

先打开左侧栏的 **「机器节点」** 或 **设置 → 机器**，节点卡片下方会直接显示 Hub 记录的最近一次连接错误信息。再按接入类型逐项排查：

1. **本机节点**：
   - 查看节点日志 `~/.trizano/node/node.log`（桌面端单机模式在应用数据目录下的 `standalone-node/node.log`），看守护进程是否报错。
   - 确认启动 `trizano-carbon` 时没有加 `--no-local-node`，且同目录或 `--node-bin` 指定的 `trizano-h3` 文件存在并有执行权限。
2. **SSH / WSL 节点**：
   - 在运行 Hub 的机器上直接执行 `ssh <目标主机>`，验证能否免密登录且不会卡在交互提示（首次连接主机指纹确认、密码输入或双因素提示都会让自动连接失败）。
   - 检查 Hub 机器的 `dist/` 目录下是否有对应目标系统架构的 `trizano-h3_<os>_<arch>` 文件。
   - 登录到目标机器查看 `~/.trizano/node/node.log`。
3. **反向节点（`trizano-h3 join` / `serve`）**：
   - 登录到节点机器，检查 `trizano-h3 serve` 进程是否在运行（Linux systemd 用户服务可执行 `systemctl --user status trizano-h3.service` 和 `journalctl --user -u trizano-h3.service -n 50`）。
   - 在节点机器上用 `curl -I <入口 HTTPS 地址>` 确认网络能到达入口（若入口走 Tailscale，节点也必须在同一个 tailnet 里）。
   - 确认这个节点没有在其他入口的名册里被移除——被名册移除的反向节点会自动停止所有反向连接。

### 节点旁边显示「待更新」是什么意思？需要我手动重启吗？

**不需要手动重启。**

每台节点连上 Hub 时会上报当前运行的 `trizano-h3` 版本号和构建哈希：
- 当 Hub 发现自己手里的节点程序更新（正式版之间**只升不降**，开发版则按哈希对比），但该节点上**此刻正有会话在运行轮次**，Hub 不会强行打断正在干活的智能体，而是先挂一个 **「待更新」** 徽章继续沿用旧程序。
- 一旦该节点最后一个运行中的轮次结束（或会话被删除），Hub 会立即自动替它升级替换，期间状态会短暂显示「更新节点程序 …」。

如果你想让它马上更新，只需要等当前对话答完，或者手动停止正在运行的轮次即可。

### OpenCode 探测超时（45 秒）是怎么回事？

节点探测 OpenCode、Antigravity、GitHub Copilot 等 ACP 智能体时，单次探测超时上限为 45 秒（OpenCode 会启动 `opencode acp` 打开临时会话拉取模型列表）。

在 Linux 机器上，OpenCode 探测卡住直到超时，常见原因是系统的 **inotify 实例数上限（`fs.inotify.max_user_instances`）被占满**——同一台机器同时跑多个编码智能体、开发服务器或文件监听工具时，默认 `128` 的上限很容易耗尽。

**排查与修复**：

```bash
# 1. 查看当前上限
sysctl fs.inotify.max_user_instances

# 2. 临时调大（立即生效）
sudo sysctl -w fs.inotify.max_user_instances=1024

# 3. 写入配置使其重启后依然生效
echo 'fs.inotify.max_user_instances=1024' | sudo tee /etc/sysctl.d/99-trizano-inotify.conf
sudo sysctl --system
```

改完后，在 **设置 → 智能体** 点 **「重新探测」** 即可。另外，可续接的会话空闲（无运行中轮次、后台任务、待回答提示或活跃 watch）10 分钟后（不可续接连接 30 分钟，委派子会话 30 秒），节点会自动关闭闲置的智能体子进程以释放内存和 inotify 实例，下次发消息时再自动恢复。

### 「智能体进程合用」设置有什么用？会影响沙箱隔离吗？

这个设置让同一台机器上的多个 **Antigravity** 或 **Codex** 会话共用一个后台 CLI 进程，而不是每个会话各起一个，能省下可观的内存（Linux 实测跑过真实消息：`agy` 1.5.25 每会话独立进程约 340 MB，单进程 4 会话共 **308 MB**；`codex` 0.172.0 4 会话合用 **269 MB** PSS，分开 4 个进程合计 **473–720 MB** PSS）。Claude Code、Pi 以及其他/自定义 ACP 智能体仍保持每会话独立进程。

- **在哪里修改**：Web 或桌面端的 **设置 → 智能体**，每台机器区块下方可见（安卓端暂无此设置）。三档可选：**不合用**、**同一个仓库（默认）**（同一 Git 仓库与它的 worktree 归一组，非 Git 目录按目录分组）、**全部**，修改后对之后新启动的进程生效。最后一个会话离开 30 秒后合用进程会自动退出，单个进程累计接满 16 个会话后不再接新会话并在最后会话离开时立刻退出，避免内存越积越多。
- **对沙箱隔离的影响**：**Antigravity 的沙箱是进程级的**，合用同一个进程的会话之间不隔离，彼此可以读写对方的工作目录（只读会话和可写会话仍然分在不同进程池里）；**Codex 的沙箱按对话生效**，合用进程时写权限依然隔在各自目录内。如果希望 Antigravity 会话之间保持严格沙箱隔离，把该机器设为 **「不合用」** 即可。

### 为什么编辑 Diff 卡片只显示改动附近几行，展开很长的工具输出时还会加载？

- **精简 Diff 卡片**：编辑卡片只输出每处改动及其上下各 3 行上下文（带真实行号），不再把整个文件塞进去，既方便阅读、也省内存和流量（大文件靠后的改动在安卓端也不会再被截掉）。想看整份文件，直接点卡片上的文件路径即可。
- **长输出按需加载**：超长的工具输出和超大 Diff 完整存在节点本地，不再整份常驻内存和随事件流反复下发。短输出点开直接看；展开长输出时会先立刻显示开头和结尾，同时自动向节点拉取全文（断网或失败可点重试）。

---

## 四、桌面端与应急运维

### 桌面端从 WebView 版升级到原生界面后，设置还在吗？

**登录和已保存的 Hub 都在，界面偏好会回到默认值一次。**

桌面端以前的窗口是系统 WebView 里的一个网页，偏好（主题、字体、快捷键、侧栏宽度、已读状态、分屏布局）存在 WebView 的 `localStorage` 里。原生版自己绘制界面，读不了它们，所以升级后从默认值开始，需要重新设置一次。外壳存在应用数据目录里的东西都会保留：设备密钥和配对、已保存的 Hub 与当前入口、单机模式的会话、窗口位置和大小、通知方式。

原来固定的本地端口 `47801` 已经不存在：原生窗口直接连 hub，不需要本地代理，所以不会再有“端口被占用”的问题，也不需要为了启动桌面端去停别的程序。

### 为什么 Windows 上的桌面端默认用 CPU 画界面？怎么换成显卡？

**为了省内存。** 用显卡画时，Direct3D 和显卡驱动本身大约要多占 95 MB 内存；用 CPU 画就省掉了这部分。在常见的 1920×1200 屏幕上，滚动、拖分栏、终端刷屏都不会觉得卡。窗口很大（4K 这类高分屏）时，CPU 画会慢一些。这时可以在“设置 → 关于 → 桌面应用 → 绘制方式”里改成“显卡加速”，重启 Trizano 后生效。macOS 和 Linux 默认仍然用显卡。

如果启动前设置了环境变量 `MYGO_GPU`，就按它来（`0` 是 CPU），设置页上的选择会暂时不生效。

### Hub 和节点的日志、数据目录分别在哪？

| 组件 / 部署方式 | 默认数据目录 | 日志位置 / 查看方式 |
|---|---|---|
| 独立部署 Hub（macOS `launchd`） | `~/.trizano/hub` | `~/Library/Logs/trizano-carbon.log` |
| 独立部署 Hub（Linux `systemd`） | `~/.trizano/hub` | `journalctl --user -u trizano-carbon.service -f` |
| 节点守护进程（本机 / SSH / 反向） | `~/.trizano/node` | `~/.trizano/node/node.log` |
| 反向节点（Linux `systemd`） | `~/.trizano/node` | `journalctl --user -u trizano-h3.service -f`（同时参考 `~/.trizano/node/node.log`） |
| 桌面端（macOS） | `~/Library/Application Support/top.onemolchuan.code.desktop` | 单机模式节点日志：`.../standalone-node/node.log` |
| 桌面端（Windows） | `%APPDATA%\top.onemolchuan.code.desktop` | 单机模式节点日志：`...\standalone-node\node.log` |
| 桌面端（Linux） | `$XDG_DATA_HOME/top.onemolchuan.code.desktop`（默认 `~/.local/share/top.onemolchuan.code.desktop`） | 单机模式节点日志：`.../standalone-node/node.log` |

> [!TIP]
> 桌面端单机模式的 Hub 数据放在应用数据目录下的 `standalone-hub/`，与独立命令行部署的 `~/.trizano/hub` 彼此隔离。

### Hub 挂了连不上网页，怎么直接操作节点上正在跑的会话？

Hub 宕机或网络中断时，各台机器上的 `trizano-h3` 守护进程和里面的智能体依然在运行。你可以直接 SSH 登录到节点机器，用应急命令 `trizano-h3 admin` 直连本机通道 `~/.trizano/node/run/node.sock`，完全不经过 Hub 查看进度、批准卡住的操作、继续发消息或取消当前轮次：

```bash
# 1. 列出当前节点上的所有会话（ID、状态、智能体、标题）
trizano-h3 admin sessions

# 2. 查看某个会话最近的 30 条记录（会话名可省略 sessions/ 前缀）
trizano-h3 admin show --last 30 <session>

# 3. 列出所有正在等待批准或提问的条目（会打印会话名、条目 ID 和可用选项 ID）
trizano-h3 admin prompts

# 4. 回答某条待处理请求（--option 省略时默认允许/提交，提问类可附 --text）
trizano-h3 admin answer --option <选项ID> <session> <条目ID>
trizano-h3 admin answer --text "同意，按方案 A 执行" <session> <条目ID>

# 5. 向会话发一条新消息
trizano-h3 admin send --text "先跑一遍单元测试" <session>

# 6. 取消某个会话正在运行的当前轮次
trizano-h3 admin cancel <session>
```

补充说明：
- 如果节点不是装在默认 `~/.trizano/node`（例如桌面端单机模式的 `standalone-node`），在 `admin` 后面加 `--root <目录>`，如 `trizano-h3 admin --root /path/to/node sessions`。
- `trizano-h3 admin` 不会自动拉起未运行的守护进程；如果守护进程本身已经退出，请先查 `node.log`。
- 需要彻底停掉节点守护进程及其下所有智能体时，运行 `trizano-h3 stop`（同样支持 `--root`）。
