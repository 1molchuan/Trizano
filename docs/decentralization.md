# Trizano 去中心化与容灾：技术方案

> 状态：第二版草案（2026-12-02，基于 `cb8a839` / v0.5.14）。第一版经委员会 7 轮独立盲答与交叉质询后修订，剩下的 5 处分歧按主席裁决收口（§九）。**Go 原型通过 §八 的性质测试之前，本文的规范部分只算草案。** 实施 P0 时把要点并入 [tech-route.md](tech-route.md) 新增的“容灾与网状”一节，并更新其 §13 风险表。文中 `文件:行号` 均指 `cb8a839`，完整路径见附录。

## 一、目标与结论

**目标**：hub 崩溃、断网或整台机器丢失时，正在跑的智能体不受影响，主人仍能从手机或电脑进门、批准、吊销、接管；开源后，任何一台服务器被攻破，都不会让整个系统失守。

**结论**：
- **hub 变成可丢弃的入口**：hub 不再是“唯一的那台机器”，而是可以有多个、随时丢弃的入口角色。不选主、不做 promote，也不用 Raft。
- **权威归主人的密钥**：根是一把离线保存的恢复钥，由它签“纪元快照”；日常的加人、踢人、关门由主人设备里的管理钥签发声明，各处按同一套确定性规则自行求值。根钥从不落在跑智能体的磁盘上。
- **原生客户端端到端**：桌面端和安卓经盲中继直连节点，入口和中继被攻破也看不到、改不了内容。浏览器诚实保留“入口即可信计算基（TCB）”。
- **节点不开端口**：节点依旧不监听任何网络端口，组网全部建在出站连接上。

**现状依据**：
- 会话、时间线、智能体进程和终端都在节点上（`node/node.go:39-52`），hub 被杀后照常运行。
- hub 只持有 `identity.pem` 和四张小表（`hub/store/store.go:14-54`）。

所以 hub 崩溃丢掉的不是数据，而是“进门”和“管事”的能力。

### 相对第一版的主要变化

| 第一版 | 第二版 | 原因 |
|---|---|---|
| 证书树加带保留名单的作废单，只同步作废集合 | 恢复钥签扁平的纪元快照，纪元内只增，分人事层和关门层两层求值 | 第一版规则 2“不看作废单签发者后来是否被作废”配上明文磁盘钥，会形成永远清不掉的僵尸作废开关；只同步作废单、不同步成员集，灾后既列不出设备，也构造不了保留名单 |
| 创世钥默认就是 hub 的 `identity.pem` | 不持久化创世钥，开启多入口时举行一次初始化仪式 | `identity.pem` 在 `~/.1molchuan/hub` 下（`main.go:40`），同机智能体读得到 |
| 端到端放在“远期” | 盲中继进入主线，桌面端和安卓端到端 | 消除“入口完全可信”与“单机失守不扩散”之间的矛盾 |
| SNI 透传、内置 ACME、CAA `accounturi`、PROXY protocol | 全部砍掉，推荐 Tailscale Funnel、Cloudflare Tunnel、Caddy | 复杂度高，浏览器那一侧仍然只有 CAA 一道防线 |
| `relay` 证书角色 | 取消，中继只按当前有效公钥集准入 | 盲中继不持私钥、不存状态，不需要身份 |
| passkey 走 `webauthn_p256` 进核心信封，可当管理员 | 退出核心 PKI，改为 Config 里同步的静态 `WebPasskey` | 共享 `rpId` 的 passkey 会被窄入口钓鱼提权 |
| 要求 protobuf 规范编码、拒绝未知字段 | 签原始字节，权限语义的变化靠载荷类型串的版本号表达 | `protobuf-javalite` 的 `unknownFields` 是 `protected`，Kotlin 侧拿不到 |
| 范围写在证书里，只能收窄 | 身份与策略分离：成员只有 `{spki, role}`，策略放在节点本地设置和 Config 里 | 声明取并集，只能放宽、不能原地收窄 |
| `orch.sock` 与 `node.sock` 同在 `run/` 下 | 迁到独立目录 `orch/` | `orchExtraDirs` 会把 socket 所在的整个目录挂进沙箱 |
| hub 分配全局 `seq` | 按节点的向量游标透传 | 换入口、hub 重启后都能按节点续传 |

## 二、总体架构

### 1. 三种角色

- **节点（worker）**：跑智能体，只往外连，不开端口。路由 ID 改用节点公钥指纹，展示名另存。
- **入口（entry）**：面向客户端，提供 Web 页面、API 和事件聚合。全权 Web 入口只部署在可信机器上，公网 VPS 上绝不放全权入口。新增 `--no-local-node`，让入口可以不挂本机节点（现在 `hub.go:145` 无条件挂上）。
- **盲中继（relay）**：只转密文，没有私钥，也没有数据库。可以用 `molchuan-node --relay` 单独部署在廉价 VPS 上，也可以作为入口上的一个端点。准入只看连接方的公钥在不在当前有效成员集里，不设单独的 relay 角色。

### 2. 三种通道，权限跟着通道走

1. **属主 socket**（`run/node.sock`，0600）：什么都能做，包括 `Shutdown` 和构建替换，由操作系统权限保证。
2. **智能体 socket**（`orch/s.sock`，放在独立目录）：只开放 `/internal/orch/*`，沿用现有的 HMAC 会话令牌（`node/session/token.go`）。沙箱只挂这一个目录。
3. **网状通道**（反向连接、盲中继、SSH `attach`）：在 Connect 拦截器里按对端的成员角色和策略放行。高权写接口单独归为一类：`Shutdown`、`UpdateSettings`（能改 `AgentSettings.command`，也就是换掉智能体的可执行文件，`system.proto:149-151`）、终端、`POST /raw` 和构建替换。

SSH `attach` 现在直通属主 socket。P1c 起，常态的 `attach` 也要过拦截器，属主权限只留给本机 CLI。

### 3. 盲中继与端到端

- **回拨拼接**：把现有的 `/nodes-connect` 推广成按目标公钥的按需回拨：客户端要连某个节点时，中继通知该节点回拨一条 WebSocket，再把两条 WebSocket 首尾拼接。不引入 yamux 之类的多路复用，一条逻辑连接对应一对 WebSocket。
- **TLS 与 HTTP/2 的角色**：管道里跑现有的 `nodeauth` 双向 TLS 1.3 加 h2c。节点当 `tls.Server`（复用 `nodeauth.ServerTLSConfig`，`nodeauth.go:309`），再 `h2.ServeConn`；客户端一律当 `tls.Client`。不照搬反向连接里“节点当 TLS 客户端、却当 HTTP/2 服务端”的倒置（`connect.go:199,235`）。
- **桌面端**：安装包已附带 Go 写的 `molchuan` 和 `molchuan-node`（`standalone.rs:62`），由这个 sidecar 经盲中继直连节点，不在 Rust 的 `proxy.rs` 里再造一遍。
- **安卓**：自带完整的求值器，用 `OkHttp WebSocket + Conscrypt SSLEngine + H2_PRIOR_KNOWLEDGE` 直连节点。实机实验失败时，再退到 `gomobile` 加 JNI 或 `LocalSocket`。
- **浏览器**：诚实保留“入口即 TCB”。不做 `X-Molchuan-PoP` 票据：它不绑定请求体，等于一张 5 分钟的空白支票，也拦不住恶意入口的 JS 静默调用页面里的 `CryptoKey`。
- **浏览器高可用**：HTTPS 交给 Tailscale Funnel、Cloudflare Tunnel 或 Caddy。同域多副本时，passkey 以静态 `WebPasskey` 条目在 Config 里同步（§三.6），入口自身不持有 SQLite 权威状态。

## 三、信任模型

### 1. 签名信封

- **签什么**：签名覆盖 DSSE 预认证编码 `PAE(载荷类型, body)`。body 是原始字节，验证时不重新序列化，也不要求规范编码。声明 ID 取 `sha256(PAE)`，不含签名，所以签名可延展性影响不到作废和冻结。
- **版本靠载荷类型串**：权限语义有变化，就升载荷类型串的版本号（如 `…v1` 升到 `…v2`）。Kotlin 的 `protobuf-javalite` 拿不到未知字段，所以兼容性不能依赖未知字段；Go 侧用 `GetUnknown()` 拒收带未知字段的载荷。
- **`effect_class`**：外层信封带一个签名覆盖的字段，取值为 `grant`、`revoke`、`freeze`、`config`。旧版求值器遇到不认识的载荷类型时，也能知道它往哪个方向起作用。
- **未知载荷类型怎么处理**：
  1. 先验签。签名者既不是恢复钥，也不是当前有效的管理钥，就直接丢弃，免得被盗的磁盘钥发一个 `molchuan.fake.v99` 就把全网的求值器逼停。
  2. 签名者合格、`effect_class` 是 `grant`：安全跳过。少加一个人只会更严。
  3. 签名者合格、`effect_class` 是 `revoke` 或 `freeze`：中止求值，提示升级（fail-closed）。
  4. `config` 类见 §八末尾的待定项。
- **签名方案**：
  - `raw_p256`：恢复钥、管理钥、登录钥、会话钥、桌面磁盘钥、节点钥、入口钥都用它，签名直接用各端原生输出的 DER；
  - `ssh_sig`：可选，让 YubiKey 或 FIDO 的 SSH 密钥也能当管理钥；
  - `webauthn_p256` 移出核心信封。

### 2. 密钥一览

| 密钥 | 存放 | 能做什么 |
|---|---|---|
| 恢复钥 | 离线：可导出的种子或助记词 | 签纪元快照（换代）、加人、踢人；本身不能被作废 |
| 管理钥 | 安卓 Keystore，只认 `AUTH_BIOMETRIC_STRONG`，录入新指纹即失效；或 `ssh_sig` 硬件钥 | 加人、踢人、签 Config、冻结、`Unfreeze` |
| 登录钥 | 安卓 Keystore，指纹或 PIN | 登录，签 30 天会话委托，冻结 |
| 会话钥 | 安卓本地，免 UV（存放方式见 §八.2） | 后台 TLS 握手；凭随身携带的委托使用，不进同步 |
| 桌面磁盘钥 | 桌面端明文 PEM（`crypto.rs:18-35`） | 登录，冻结；不能加人、踢人 |
| 口令除名钥（可选） | `revoker.age`，口令加密 | 两种用法，见 §三.6 |
| 节点钥、入口钥 | 各自的磁盘 | 证明自己的身份；节点永远不能签冻结单 |
| Web passkey | 浏览器或密码管理器 | 只用于在全权入口上登录浏览器，不参与核心签名 |

### 3. 初始化仪式（不持久化创世钥）

- **单机老用户不受影响**：只用一台 hub 时一切照旧，hub 继续用 `identity.pem` 做 Hello 签名，没有任何门槛。
- **开启多入口时举行一次仪式**：由 CLI 或桌面端引导。
  1. 生成恢复钥，导出为种子或助记词。
  2. 用它签发 `EpochSnapshot(epoch=1)`，把现有的设备、节点、入口和主人的管理钥列为成员。仪式要求至少已经注册了一把管理钥。
  3. 用恢复钥签一次挑战并验证通过，作为强制的恢复演练。
  4. 恢复钥离机。
- 现有 `devices`、`nodes` 表里的内容由仪式一次性转成快照成员（P1b），此后这两张表不再是权威。

### 4. 人事层：谁是成员

只有恢复钥和管理钥能写人事层（口令除名钥以 `revoker` 角色加入时，只能写 `Revoke`）。声明有三种：

- `EpochSnapshot{epoch, members}`：恢复钥签的扁平成员列表。
- `Member{spki, role}`（`grant` 类）：加人。role 取 `admin`、`device`、`node`、`entry`、`revoker`。
- `Revoke{target_spki}`（`revoke` 类）：按公钥踢人。不按 `member_id` 踢：两阶段换钥期间，同一个公钥可能并存好几条加人声明，按实例作废会漏掉。

**求值**（在纪元 E 内进行，和声明到达的顺序无关）：

1. **定纪元**：取恢复钥签发的、epoch 最大的快照。旧纪元的全部增量（加人、踢人、冻结、Config）一并作废。
2. **算作废集**：本纪元内签名合格的 `Revoke` 都算数，**删除优先**，不看签发者自己后来有没有被踢。“签名合格”指签发者是恢复钥，或者是从快照出发、沿加人声明（忽略作废）在结构上能到达的 `admin` 或 `revoker` 成员。
3. **加人级联求不动点**：从“快照成员减去作废集”出发，反复纳入“签发者当前有效、目标不在作废集里”的 `Member` 声明，直到集合不再变化。已被踢的管理钥后来签的加人声明因此一律无效，“僵尸加人者”放不进新人。
4. **Config**：见 §三.6。

**性质**：
- 两步都只看集合、不看时间，所以乱序到达结果一致；作废集先于成员集算出，求值没有环。
- **误踢靠换代恢复**：不提供 `Reinstate`。同纪元内按公钥恢复，会永久抵消将来对同一公钥的 `Revoke`。误踢、互相踢、被盗管理钥在纪元内反复踢人，统一由恢复钥签一张新纪元快照解决，换代没有额外成本。
- **不保证至少留一把管理钥**：只增集合没法在无协调的情况下保证全局至少剩一把。客户端 UI 拦住“踢掉最后一把管理钥”，兜底靠恢复钥。

### 5. 关门层：冻结

关门层只决定“谁现在不能进门”，永远不反过来影响人事层，所以整体无环、与顺序无关。

- **声明**：`Freeze{target}` 和 `Unfreeze{freeze_id}`。
- **谁能冻结**：人手设备上的管理钥、登录钥、桌面磁盘钥，以及在 Config 里被显式授了 `can_freeze` 的入口（§三.6）。节点永远不能。
- **能冻结什么**：登录钥、30 天会话委托、Web passkey、入口。**不能冻结管理钥**，也不能冻结恢复钥。管理钥冻结节点放到 P2，语义是拒绝新连接、拒绝路由和委派，但不杀正在跑的 turn；否则它就成了 `Revoke` 的别名。
- **不设短 TTL**：丢了的手机即使锁着屏，后台会话也还能发出“拒绝”（`ConnectionService.kt:126` 只给“允许”要求解锁）。冻结如果到时自动过期，捡到手机的人等一等就能恢复使用，所以冻结必须一直有效。
- **解除只有两条路**：
  1. 签发者在人事层被踢，他签的冻结单全部自动失效。桌面磁盘钥被盗后乱发冻结单，用手机管理钥踢掉这把磁盘钥即可。
  2. 有效的管理钥签 `Unfreeze(freeze_id)`，点名解冻。
- **免登录接收**：入口和节点接受自带签名的 `Revoke` 和 `Freeze`，不要求登录，但限速。收到后立即重新评估所有活跃连接并断开失效的，保持 tech-route §8“吊销立即断流”的现有保证。

### 6. 策略与凭据

**身份与策略分离**：成员声明只有 `{spki, role}`，不带范围。范围放在两处：
- **节点接受谁的委派**：放在目标节点本地的 `NodeSettings`（`system.proto:137`），默认为空，也就是默认不接受跨节点委派。节点自己说了算，收窄立即生效，不用换钥。
- **入口的范围和冻结权**：放在 Config 里。

**Config**：由当前有效的管理钥签发，带 `epoch` 和 `seq`。只采纳本纪元内、人事层不动点里当前有效的管理钥签的条目，取 `seq` 最大的一条（`seq` 相同时按声明 ID 排序）。被踢的管理钥写一条 `seq = MAX` 也锁不死配置。内容包括：
- 入口地址列表（客户端选路用）和每个入口的范围；
- 入口的 `can_freeze`：默认 `false`，只能显式授给家里的全权入口，并且入口代签冻结单之前要刚过一次 passkey 验证；公网 VPS 上的入口永远不授；
- 静态的 `WebPasskey{id, title, rp_id, credential_id, cose_public_key, scope}` 列表；
- `model_prices`，现在存在 hub 的 SQLite 里。

**Web passkey 退出核心 PKI**：同域多副本的入口共享 Config 里的 `WebPasskey` 列表。删掉登录后把凭据写回 SQLite 的 `SetCredential`（`pairing.go:460`；全仓也没有检查 `CloneWarning`），入口从此不再持有权威状态。passkey 不再能当管理员，第一版 P0 里“注册时限定 ES256”一项随之取消。

**安卓三把钥**（现在只有一把，`DeviceKey.kt:74`，指纹和 PIN 都能用，`DeviceKey.kt:33-34`）：
- **管理钥**：只认 `AUTH_BIOMETRIC_STRONG`，不允许退回 PIN，录入新指纹即失效。看到或抢到 PIN 的人用不了它。
- **登录钥**：指纹或 PIN 都行。
- **会话钥**：免 UV，供前台服务在后台做 TLS 握手。登录时由登录钥给它签一张 30 天的委托；到期前 7 天，`ConnectionService` 发通知提醒重新验证，因为后台服务弹不出指纹框。30 天会话委托是安卓端到端的前提。
- `Account.kt:135-145` 现在把 Hello 钉死在单台 hub 的公钥上，P1b 改成“对端公钥是当前有效的入口成员”。

**口令除名钥（`revoker.age`，可选，默认不启用）**：
- **完全没有硬件管理钥的用户**：可以把它当完整的管理钥（role `admin`），并明示离线猜口令的风险。
- **想要一个跨平台踢人兜底的用户**：以 role `revoker` 加入，只能踢人、不能加人。口令被爆破也只是拒绝服务，不会提权。需要它的原因是：macOS 安装包目前是 ad-hoc 签名（`bundle-macos.sh:90`），可能拿不到 Secure Enclave；HarmonyOS 4.3 上指纹变更会不会让密钥失效也还没实测。

**桌面磁盘钥**：明文 PEM，只能登录和冻结。能否在 macOS 上换成 Secure Enclave 里的管理钥，看 §八.3 的探针结果。

### 7. 同步

- **同步什么**：当前纪元的快照，加上本纪元的人事层声明、关门层声明和 Config。纪元内只增不减，换代后整体替换。
- **谁来传播**：入口、节点、客户端都负责。握手时交换摘要、补齐差量。手机先连过 A 入口、再连 B 入口，就把新声明带到了 B。
- **核对对端**：连上后一律核对对端公钥是当前有效成员。`nodeauth.verifyPinnedPeer`（`nodeauth.go:331`）从“比对一个固定公钥”改成回调，查询成员集。

## 四、网络与拓扑

**多入口**
- 节点向所有入口（个人规模不超过 4 个）各保持一条出站连接，复用 `/nodes-connect` 和内层双向 TLS。
- 由 `attach` 拉起的守护进程也要启动反向连接，现在它只传 `serve --root`（`daemon.go:308`）。
- 跨节点编排下沉到节点，经盲中继对等直连。`OpenControlBridge` 保留为局域网和 SSH 场景下可插拔的退路；它现在只有一个 `active` 槽位（`bridge.go:21`）。

**SSH**
- 没有公网中继时，SSH 仍然是传输管道（hub 默认只监听 `127.0.0.1`，`main.go:57`）。
- `sshx` 开了 `ControlMaster=auto` 和 `ControlPersist=10m`（`sshx.go:51-57`），同用户的进程能复用这条连接。所以跑智能体的入口不应持有高价值节点的 SSH 权限。

**连接器的停连规则**
- 现在反向连接只要收到不带签名的 `NotFound`，或 HTTP 403 加 `X-Molchuan-Revoked: 1`，就永久停连（`connect.go:156-157,185-186`），伪造一个响应就能让节点永远掉线。改成只认本地验签通过的 `Revoke`，其余错误都按入口各自退避重试。
- hub 不认识目标节点时，返回可重试的 `Unavailable`（现在是 `registry.go:62` 的 `NotFound`），免得 `watch.go:528` 把订阅当场判死。

**事件续传**
- 删掉 hub 的全局 `seq` 和 4MiB 的混合回放缓冲（`hub.go:43-44`）。`WatchRequest` 带按节点的向量游标 `since_by_node(boot_id, seq)`，入口原样透传给各节点；`hello` 用 `resumed_nodes` 告诉客户端哪些节点续上了，续不上的只对那一个节点做局部 `catchUp`。Web 的 `sync.ts:331-333` 已经有按节点 `catchUp` 的骨架，安卓的 `state/Store` 同步修改。
- 节点回放窗口从 10 分钟调到 1 小时（hub 现在就是 1 小时），16MiB 的字节上限不变（`node/node.go:32-33`）。
- 入口一直订阅各节点，不等客户端连上才订阅。入口自己的状态类事件，在每次开流时作为快照重发。

**客户端选路**：安卓和桌面端从 Config 里拿入口列表并缓存，用 Happy Eyeballs 同时连几个入口，谁先连上用谁（P2）。

**构建**
- Makefile 给全部节点产物注入版本号，现在 `node-dist` 没带 `-ldflags`（`Makefile:16`）。只在版本严格更高时替换，版本相同不动；现在只比较构建哈希（`hub/nodes/node.go:241`）。
- 属主通道新增例外：开发构建和显式的 `--force` 仍按哈希替换。
- 远程节点改为按管理钥签名的构建清单，在空闲时自行更新（P2）；回滚同样需要签名清单。

## 五、P0：开源前的止血与基建（不引入新密码学）

1. **`orch.sock` 迁出 `run/`**：
   - 迁到 `~/.1molchuan/node/orch/s.sock`。原因是 `orchExtraDirs`（`acp.go:156`）会把 socket 所在的整个目录挂进沙箱，而 `node.sock`（`daemon.go:41`）和 `tmux.sock`（`node/node.go:82`）都在 `run/` 下。
   - `MOLCHUAN_SOCKET` 只指向新路径；`unsafeSubcommands` 封禁 `molchuan-node` 的管理子命令（`permissions.go:92,124`）。
   - Codex 驱动目前没有给沙箱单独放行 socket 目录。迁移后要实测 Codex 的 `workspace-write` 沙箱（`codex/settings.go:28-46`）能否连上新路径。
2. **通道拦截器**：给每个请求标上来源通道（现在本地 socket 和反向连接共用同一个 handler，`daemon.go:138-145`），把高权写接口（`Shutdown`、`UpdateSettings`、终端、`POST /raw`、构建替换）归为一类。P0 先让 `Shutdown` 只认属主 socket，其余高权接口等 P1b 有了成员集之后按角色放行。
3. **节点 ID 改用公钥指纹**：
   - 取消 `"local"` 硬编码（`hub.go:46`），展示名另存；
   - 已持久化的 `"local"`（如 `WatchCallback.node_id`，`item.proto:44`）做一次性迁移或别名映射；
   - 控制桥的 hello 不再覆盖节点 ID（`svc_system.go:64`），不一致时显式报错。
4. **连接器停连规则与 `Unavailable`**：见 §四。
5. **`--no-local-node`**：入口可以不挂本机节点（`hub.go:145`）。
6. **跨节点委派白名单**：目标节点在 `NodeSettings` 里声明接受谁的委派，hub 转发时同样检查，默认为空。这会改变现有行为：升级后，跨节点委派要先在目标节点上放行。
7. **构建版本**：见 §四“构建”。
8. **属主应急 CLI**：`molchuan-node admin` 经 `node.sock` 调用 `node.v1` 的服务。入口全部挂掉时，主人 ssh 登录到节点就能看进度、批准卡住的调用。
9. **加密备份**：`molchuan backup|restore` 用 age 加密，不含 SSH 私钥；同时提供 launchd 和 systemd 单元。
10. **威胁模型**：按 §六写进开源文档。
11. **测试**：
    - `kill -9` hub 之后对话继续，hub 断开期间审批一直等待；
    - 沙箱里的智能体连不上 `node.sock` 和 `tmux.sock`；
    - 反向连接收到伪造的 403 或 `NotFound` 后不会永久停连；
    - 未知节点返回 `Unavailable`，订阅不被判死；
    - 未放行时跨节点委派被拒绝。

## 六、威胁模型（写进开源文档）

1. **浏览器的入口就是 TCB**：恶意入口能让浏览器做已登录用户能做的任何事。所以全权 Web 入口只部署在可信机器上，公网 VPS 只跑盲中继。
2. **非沙箱智能体等同于本机属主**：P0 不做独立 UID 降权，守护进程和智能体都以普通用户运行（`daemon.go:295-317`、`sysproc_unix.go:31`），而智能体本来就要读写用户的仓库和 `~/.claude`。防线放在跨节点委派白名单、根钥离机和 `--no-local-node` 上。
3. **SSH 连接可被复用**：`ControlMaster` 连接能被同用户的进程复用，跑智能体的入口不应持有高价值节点的 SSH 权限。
4. **盲中继能看到元数据**：谁在和谁通信、流量多大，但看不到内容。
5. **作废和冻结是最终一致的**：被隔离的入口会晚一些看到。缓解办法是免登录接收、收到立即断流。
6. **被盗的管理钥在纪元内可以反复踢人、改 Config**：属于可恢复的拒绝服务，靠恢复钥换代清空。
7. **互相作废导致安全关闭**：大家都进不去，主人用恢复钥签一张新纪元快照。
8. **安卓管理钥可能悄悄失效**：录入新指纹或改锁屏方式都会让它失效（`DeviceKey.kt:47`），所以初始化时必须生成恢复钥并演练。
9. **桌面磁盘钥是明文**：被读走后，可以冒充这台桌面登录、乱发冻结单。用管理钥踢掉它，它签的冻结单随之全部失效。
10. **口令除名钥可能被离线猜出口令**：只授除名权时，最坏也就是拒绝服务。
11. **连通性边界**：两台机器都在 NAT 后、又没有任何公网中继时，只能走 SSH。

## 七、分期

每一期都能单独发布，出了问题能二分定位。

- **P0（开源前，止血与基建，不引入新密码学）**：第五节的全部内容。
- **P1a（事件层，可以独立先发）**：
  - 删掉 hub 全局 `seq` 和 4MiB 混合缓冲，落地 `since_by_node(boot_id, seq)` 和 `resumed_nodes` 局部 `catchUp`；
  - Web 和安卓同步修改，更新契约测试；
  - 节点回放窗口调到 1 小时。
- **P1b（双层信任核，暂不动登录换 token 的流程）**：
  - 按原型定稿规范，实现 Go 和 Kotlin 的求值器，两端共享测试向量（含畸形样本）；
  - 恢复钥初始化仪式；纪元快照、人事层、关门层和 Config 的同步；有新成员加入时通知主人所有人手设备；
  - 静态 `WebPasskey`（删掉 `SetCredential` 写回）和 `model_prices` 移进 Config；
  - 成员集取代 `nodes`、`devices` 表，以及安卓钉死单台 hub 公钥的逻辑。
- **P1c（盲中继、桌面端到端、30 天会话委托）**：
  - 上线不需要角色的盲中继，支持独立 `--relay` 和入口端点两种部署；
  - 桌面端的 Go sidecar 率先经盲中继直连节点；
  - 30 天会话委托取代入口 token；
  - SSH `attach` 接入拦截器。
- **P2（全端端到端与对等编排）**：
  - 安卓三把钥拆分，端到端全量落地；
  - 跨节点编排下沉到节点，经盲中继对等直连（`OpenControlBridge` 保留为退路）；
  - 节点按签名清单闲时自更新；
  - 多入口 Happy Eyeballs；
  - 可选的管理钥冻结节点。

## 八、前置实验（1 周内完成，之后再定稿规范）

1. **Go 信任核原型与性质测试**（规范定稿的门槛），覆盖 8 组：
   1. 声明乱序到达，结果一致；
   2. 管理钥被踢后继续签加人声明，被级联拦下；
   3. 两阶段换钥后按公钥作废，该公钥的全部声明同时失效；
   4. 桌面磁盘钥乱序注入冻结单后，手机管理钥踢掉这把磁盘钥，它的冻结单全部归零；`Unfreeze(freeze_id)` 能点名解冻；
   5. 口令除名钥签的加人声明被拒；
   6. 没授 `can_freeze` 的入口发的冻结单被拒；
   7. 普通磁盘钥伪造的未知类型串被丢弃；有效管理钥发出的未知 `revoke`、`freeze` 类型串触发停机；
   8. 换代快照清空旧纪元的全部增量和冻结单。
2. **安卓实机探针**（HarmonyOS 4.3 真机，1–2 天）：
   - 用 `OkHttp WebSocket + Conscrypt SSLEngine + 自定义 SocketFactory + H2_PRIOR_KNOWLEDGE` 直连节点的 `nodeauth.ServerTLSConfig`。
     - 会话钥先用 `SecureStore` 加密的软件钥跑通（`SecureStore.kt:18-29`，非 UV 的 Keystore AES-GCM），排除 ROM 上 Conscrypt 调硬件 Keystore 做 TLS 1.3 客户端认证的兼容风险；
     - 在同一个原型里接着试免 UV 的 Keystore 硬件钥，能通就优先用不可导出的硬件钥。
   - 实测只认 `AUTH_BIOMETRIC_STRONG` 的管理钥在录入新指纹后，是否真的抛 `KeyPermanentlyInvalidatedException`。
3. **macOS 探针**（半天）：ad-hoc 签名下，CryptoKit 的 `SecureEnclave.P256`（自己保存 `dataRepresentation`，绕开 `keychain-access-groups`）能不能用，决定桌面端有没有原生的硬件管理钥。

**还没验证或没定下的事**：
- 未知载荷类型里 `effect_class = config` 的处理没有明确裁决。Config 承载入口范围这类收窄语义，跳过可能 fail-open，建议和 `revoke` 一样停机，在原型阶段确认。
- 各项代码量估算都还没有原型支撑。
- 对 Keybase、KERI、DERP 细节的描述需要对照原文档核实。

## 九、裁决记录

委员会收尾时还剩 5 处分歧，按主席裁决收口：

| 分歧 | 采纳 | 没采纳的方案 |
|---|---|---|
| 范围怎样原地收窄 | 身份与策略分离（§三.6） | 拆出 `Withdraw{member_id}`：遇到并发认领旧声明，会和按实例作废一样漏撤。v1 不支持原地改范围：可行，但收窄只能靠踢人后重加 |
| 桌面口令除名钥 | 可选，默认不启用 | 一律去掉：macOS ad-hoc 签名可能拿不到 Secure Enclave，HarmonyOS 指纹失效也未实测，会少一条兜底。默认启用：多一种密钥，也多一份离线猜口令的风险 |
| 未知载荷类型 | 先验签，再按 `effect_class` 分类停机 | 一律停机：被盗磁盘钥发一个假类型串就能瘫痪全网的求值器 |
| 入口冻结权与冻结节点 | `can_freeze` 默认关闭，只授家里的全权入口，代签前要刚过 passkey；冻结节点放到 P2 | 入口一律不给冻结权：各方最后已收口为“默认关闭、可显式授予” |
| 安卓会话钥先试哪种 | 先试 `SecureStore` 软件钥，同一原型里接着试 Keystore 免 UV 硬件钥 | 先试硬件钥：私钥不可导出、更安全，但 ROM 兼容问题可能挡住整条链路的验证 |

**明确否决**：
- `X-Molchuan-PoP` 票据：不绑请求体，等于空白支票；
- `Reinstate{spki, epoch}`：同纪元内会永久抵消将来的 `Revoke`；
- “最后一把管理钥不可除名”的求值规则：只增集合做不到无协调保证；
- P0 做独立 UID 降权：智能体本来就要读写用户仓库和 `~/.claude`。

## 附录：引用的代码位置

行号对应 `cb8a839`，代码改动后以符号名为准。

| 文中写法 | 完整路径 | 指向 |
|---|---|---|
| `node/node.go:32-33` / `:39-52` / `:82` | `server/node/node.go` | 回放窗口常量 / 节点持有的会话、终端等 / `tmux.sock` 路径 |
| `hub/store/store.go:14-54` | `server/hub/store/store.go` | hub 的四张表（`nodes`、`devices`、`tokens`、`model_prices`）及迁移 |
| `hub.go:43-44` / `:46` / `:145` | `server/hub/hub.go` | hub 回放缓冲 / `localNodeID` / 无条件挂本机节点 |
| `hub/nodes/node.go:241` | `server/hub/nodes/node.go` | 只按构建哈希判断是否替换 |
| `registry.go:62` | `server/hub/nodes/registry.go` | 未知节点返回 `NotFound` |
| `main.go:40` / `:57` | `server/cmd/molchuan/main.go` | 默认数据目录 / 默认只监听 loopback |
| `sshx.go:51-57` | `server/hub/sshx/sshx.go` | `ControlMaster` 复用 |
| `pairing.go:460` | `server/hub/auth/pairing.go` | passkey 登录后 `SetCredential` 写回 |
| `nodeauth.go:309` / `:331` | `server/internal/nodeauth/nodeauth.go` | `ServerTLSConfig` / `verifyPinnedPeer` |
| `sysproc_unix.go:31` | `server/internal/sysproc/sysproc_unix.go` | 以同一用户起进程组 |
| `connect.go:156-157` / `:185-186` / `:199,235` | `server/node/connect.go` | `NotFound` 停连 / `X-Molchuan-Revoked` 停连 / `tls.Client` 加 `h2.ServeConn` |
| `daemon.go:41` / `:138-145` / `:295-317` / `:308` | `server/node/daemon.go` | `node.sock` 路径 / 本地与反向连接共用 handler / 启动守护进程 / 启动参数 |
| `bridge.go:21` | `server/node/bridge.go` | 控制桥唯一的 `active` 槽位 |
| `svc_system.go:64` | `server/node/svc_system.go` | 控制桥 hello 覆盖节点 ID |
| `node/session/token.go` | `server/node/session/token.go` | 会话 HMAC 令牌 |
| `watch.go:528` | `server/node/session/watch.go` | `NotFound` 被判为永久错误 |
| `acp.go:156` | `server/node/driver/acp/acp.go` | `orchExtraDirs` |
| `permissions.go:92` / `:124` | `server/node/driver/acp/permissions.go` | 受控命令名单 / `unsafeSubcommands` |
| `codex/settings.go:28-46` | `server/node/driver/codex/settings.go` | Codex 沙箱模式 |
| `system.proto:137` / `:149-151` | `proto/molchuan/node/v1/system.proto` | `NodeSettings` / `AgentSettings.command` |
| `item.proto:44` | `proto/molchuan/node/v1/item.proto` | `WatchCallback.node_id` |
| `sync.ts:331-333` | `web/src/state/sync.ts` | 按节点 `catchUp` |
| `DeviceKey.kt:33-34` / `:47` / `:74` | `android/app/src/main/kotlin/top/onemolchuan/code/auth/DeviceKey.kt` | 指纹和 PIN 都能用 / 密钥永久失效 / 单一 `ALIAS` |
| `SecureStore.kt:18-29` | `android/app/src/main/kotlin/top/onemolchuan/code/auth/SecureStore.kt` | 非 UV 的 AES-GCM 密钥 |
| `Account.kt:135-145` | `android/app/src/main/kotlin/top/onemolchuan/code/auth/Account.kt` | Hello 钉死单台 hub 公钥 |
| `ConnectionService.kt:126` | `android/app/src/main/kotlin/top/onemolchuan/code/notify/ConnectionService.kt` | 只有“允许”要求解锁 |
| `build.gradle.kts:73-84` | `android/app/build.gradle.kts` | protobuf lite 代码生成 |
| `standalone.rs:62` | `desktop/src-tauri/src/standalone.rs` | 查找附带的 sidecar |
| `crypto.rs:18-35` | `desktop/src-tauri/src/crypto.rs` | 桌面设备钥以明文 PEM 存放 |
| `bundle-macos.sh:90` | `desktop/scripts/bundle-macos.sh` | ad-hoc 签名 |
| `Makefile:16` | `Makefile` | `node-dist` 未注入版本号 |
