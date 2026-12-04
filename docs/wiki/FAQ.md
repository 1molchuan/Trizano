# 常见问题与排错

本页汇总使用 Trizano 时最常遇到的问题和应急排错方法，按问答形式编排，遇到异常时可直接按症状检索。

---

## 为什么用 `http://127.0.0.1:47900` 打开网页无法登录？

浏览器登录依赖 WebAuthn（passkey），而浏览器安全规范不允许把 passkey 绑定到纯 IP 地址上（包括 `127.0.0.1`、`[::1]` 和局域网 IP），只认域名或本机例外 `localhost`（校验逻辑见 `web/src/lib/passkey.ts`）。

**解决方法**：

- **本机访问**：把地址栏里的 `127.0.0.1` 改成 `localhost`，打开 `http://localhost:47900`（桌面端单机衍生 Web 默认是 `http://localhost:47910`）。
- **远程或局域网访问**：不要用 `http://<IP>:47900`，请通过 Tailscale Serve（MagicDNS 域名）、Cloudflare Tunnel 或 Caddy 配好 HTTPS 域名，并把该地址写进 `molchuan --origin`，详见 [部署](Deployment.md)。
- 如果浏览器提示版本过旧，请升级到 Chrome 132+、Safari 18.4+ 或支持 `PublicKeyCredential.parseCreationOptionsFromJSON` 的现代浏览器。

---

## 节点旁边显示「待更新」是什么意思？需要我手动重启吗？

不需要手动重启。

每台节点连上 hub 时，都会上报当前运行的 `molchuan-node` 版本号和构建哈希（见 `server/hub/nodes/node.go`）：

- 当 hub 发现自己手里的节点程序更新（两边都是正式发布版时**只升不降**，更高版本才替换；任一边是开发构建时只要哈希不同就替换），但该节点上**此刻正有会话在运行轮次**，hub 不会强行打断正在干活的智能体，而是先继续沿用旧程序，并在界面上给节点挂一个 **「待更新」** 徽章（悬停提示「节点有新版本（`<构建哈希>`），当前对话结束后自动更新」，见 `web/src/components/NodeUpdate.tsx`）。
- hub 会持续监听该节点的事件流，一旦最后一个运行中的轮次结束（或会话被删除），hub 会立即自动完成升级替换：本机/SSH 节点由 hub 触发退出并用新构建重新拉起，反向节点由入口把新程序流式推过去原地切换（Unix 上保持 PID 不变）。替换期间节点状态会短暂显示「更新节点程序 …」。

如果你希望它立刻升级，只需要等当前跑着的对话答完，或者手动中止正在运行的轮次即可。

---

## 节点显示离线怎么排查？

先打开左侧栏的 **「机器节点」**（`/machines`）或 **设置 → 机器**，节点卡片下方会直接显示 hub 记录的最近一次连接错误信息（`node.error`）。再按节点接入类型逐项排查：

1. **本机节点**：
   - 查看节点日志 `~/.1molchuan/node/node.log`（桌面端单机模式在应用数据目录下的 `standalone-node/node.log`），看守护进程是否启动报错。
   - 确认启动 `molchuan` 时没有加 `--no-local-node`，且同目录或 `--node-bin` 指定的 `molchuan-node` 文件存在并有执行权限。
2. **SSH / WSL 节点**：
   - 在运行 hub 的机器上直接执行 `ssh <目标主机>`，验证能否免密登录且不会卡在交互提示（首次连接主机指纹确认、密码输入或双因素提示都会让自动连接失败）。
   - 检查 hub 机器的 `dist/` 目录下是否有对应目标系统架构的 `molchuan-node_<os>_<arch>` 文件。
   - 登录到目标机器查看 `~/.1molchuan/node/node.log`。
3. **反向节点（`molchuan-node join` / `serve`）**：
   - 登录到节点机器，检查 `molchuan-node serve` 进程是否在运行（若用 Linux systemd 管理，执行 `systemctl --user status molchuan-node.service` 和 `journalctl --user -u molchuan-node.service -n 50`）。
   - 在节点机器上用 `curl -I <入口 HTTPS 地址>` 确认网络能到达入口（若入口只走 Tailscale，节点也必须在同一个 tailnet 里）。
   - 确认这个节点没有在其他入口的名册里被移除——被名册移除的反向节点会自动停止全部反向连接器。

---

## 桌面端 47801 端口被占用会起不来吗？有什么副作用？

不会起不来，但会让本机界面偏好重置。

桌面端启动时，会在本机 `127.0.0.1:47801` 起一个本地代理服务给窗口里的 WebView 加载界面（见 `desktop-go/internal/desktop/desktop.go` 与 `desktop-go/internal/proxy/proxy.go`）。如果 `47801` 已经被别的程序占用了，桌面端会自动退回到系统分配的随机端口（`127.0.0.1:0`）继续正常启动。

**副作用**：WebView 加载的网页来源（origin）会从 `http://127.0.0.1:47801` 变成 `http://127.0.0.1:<随机端口>`。因为浏览器的 `localStorage` 按 origin 隔离，存在里面的主题配色、分屏布局、窗格记忆、快捷键自定义等前端偏好会暂时读不到，看起来像被重置了。**登录状态和已保存的 hub 列表不受影响**（它们存在应用数据目录的 `hubs.json` 和 `device_key.pem` 里）。

**解决方法**：查出并关闭占用 `47801` 端口的程序（例如另一个运行中的 Trizano 桌面版），再彻底退出并重新打开桌面端，界面偏好会自动回来。

---

## MyGo 版和 Tauri 版两个桌面端可以同时打开吗？

不可以。

从 v0.7.0 起 MyGo 版（`desktop-go/`）是默认桌面端，Tauri 版（`desktop/`）仅作备用。为了让你切换版本时无缝继承设备密钥、已配对的 hub 列表和单机模式数据，两版刻意共用同一个应用数据目录 `top.onemolchuan.code.desktop`（见 `desktop-go/internal/store/paths.go`）。

如果两个版本同时开着，会出现两处冲突：

1. 抢占本地代理端口 `47801`，后打开的那个会退回随机端口导致前端偏好重置。
2. 抢占单机模式的 `standalone-hub/hub.lock` 文件锁（`server/hub/hub.go`、`desktop-go/internal/standalone/standalone.go`），两个单机 hub 不能同时读写同一份 `hub.db`。

**解决方法**：切换版本前，先在系统托盘右键把正在运行的那个版本彻底退出。如果是上次异常崩溃残留了锁文件，MyGo 版启动单机模式时会读取 `hub.pid` 尝试结束残留进程并自动清理锁。

---

## OpenCode 探测超时（45 秒）是怎么回事？

节点探测 ACP 智能体（如 OpenCode、Antigravity、GitHub Copilot）时，超时上限为 45 秒（见 `server/node/session/manager.go` 的 `acpProbeTimeout`），探测过程中会启动 `opencode acp` 打开一个临时会话读取模型列表（见 `server/node/driver/acp/probe.go`）。

在 Linux 机器上，OpenCode 探测卡住直到超时，常见根因是系统的 **inotify 实例数上限（`fs.inotify.max_user_instances`）被占满**——当同一台机器上同时跑了多个编码智能体、开发服务器或文件监听工具时，默认 `128` 的上限很容易耗尽，新起的 `opencode acp` 创建文件监听器失败或卡死。

**排查与修复步骤**：

```bash
# 1. 查看当前上限
sysctl fs.inotify.max_user_instances

# 2. 临时调大（立即生效）
sudo sysctl -w fs.inotify.max_user_instances=1024

# 3. 写入配置使其重启后依然生效
echo 'fs.inotify.max_user_instances=1024' | sudo tee /etc/sysctl.d/99-trizano-inotify.conf
sudo sysctl --system
```

改完后，在 Trizano 的 **设置 → 智能体**（或节点列表刷新）重新触发一次智能体探测即可。另外，节点本身在会话空闲（无运行中轮次、无后台任务且无活动）30 分钟后会自动关闭闲置的智能体子进程，以主动释放内存和 inotify 实例（下次发消息时再按原生会话句柄自动恢复）。

---

## hub 和节点的日志、数据目录分别在哪？

| 组件 / 部署方式 | 默认数据目录 | 日志位置 / 查看方式 |
|---|---|---|
| 独立部署 hub（macOS launchd 模板） | `~/.1molchuan/hub` | `~/Library/Logs/molchuan.log`（见 `deploy/launchd/top.onemolchuan.molchuan.plist`） |
| 独立部署 hub（Linux systemd 模板） | `~/.1molchuan/hub` | `journalctl --user -u molchuan.service -f`（见 `deploy/systemd/molchuan.service`） |
| 节点守护进程（本机 / SSH / 反向） | `~/.1molchuan/node` | `~/.1molchuan/node/node.log`（见 `server/node/daemon.go`） |
| 反向节点（Linux systemd 模板） | `~/.1molchuan/node` | `journalctl --user -u molchuan-node.service -f`（同时参考 `~/.1molchuan/node/node.log`） |
| 桌面端（macOS） | `~/Library/Application Support/top.onemolchuan.code.desktop` | 单机模式节点日志：`.../standalone-node/node.log` |
| 桌面端（Windows） | `%APPDATA%\top.onemolchuan.code.desktop` | 单机模式节点日志：`...\standalone-node\node.log` |
| 桌面端（Linux） | `$XDG_DATA_HOME/top.onemolchuan.code.desktop`（默认 `~/.local/share/top.onemolchuan.code.desktop`） | 单机模式节点日志：`.../standalone-node/node.log` |

> [!TIP]
> 桌面端单机模式的 hub 数据放在应用数据目录下的 `standalone-hub/`，与独立命令行部署的 `~/.1molchuan/hub` 彼此隔离。

---

## hub 挂了连不上网页，怎么直接操作节点上正在跑的会话？

hub 宕机或网络中断时，各台机器上的 `molchuan-node` 守护进程和里面的智能体依然在运行。你可以直接 SSH 登录到节点机器，使用属主应急命令 `molchuan-node admin` 直连本机属主通道 `~/.1molchuan/node/run/node.sock`，完全不经过 hub 查看进度、批准卡住的工具调用、继续发消息或取消当前轮次（实现见 `server/node/admin_cli.go`）。

```bash
# 1. 列出当前节点上的所有会话（ID、状态、智能体、标题）
molchuan-node admin sessions

# 2. 查看某个会话最近的 20 条记录（可用 --last 改条数，会话名可省略 sessions/ 前缀）
molchuan-node admin show --last 30 <session>

# 3. 列出所有正在等待批准或提问的条目（会打印会话名、条目 ID 和可用选项 ID）
molchuan-node admin prompts

# 4. 回答某条待处理请求（--option 省略时默认允许/提交，提问类可附 --text）
molchuan-node admin answer --option <选项ID> <session> <条目ID>
molchuan-node admin answer --text "同意，按方案 A 执行" <session> <条目ID>

# 5. 向会话发一条新消息
molchuan-node admin send --text "先跑一遍单元测试" <session>

# 6. 取消某个会话正在运行的当前轮次
molchuan-node admin cancel <session>
```

补充说明：

- 如果节点不是装在默认 `~/.1molchuan/node`（例如桌面端单机模式的 `standalone-node`），在 `admin` 后面加上 `--root <目录>`，如 `molchuan-node admin --root /path/to/node sessions`。
- `molchuan-node admin` 永远不会自动拉起未运行的守护进程；如果节点守护进程本身已经退出，请先排查 `node.log`。
- 需要彻底停掉节点守护进程及其下所有智能体时，运行 `molchuan-node stop`（同样支持 `--root`）。
