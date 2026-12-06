# Hub 在线升级与「Hub 需要升级」提示

v0.11.0 发布后暴露的问题：桌面端和安卓会自动更新，节点由 hub 自动升级，唯独 hub 只能到机器上手动升级。客户端先升级、hub 还停在旧版时，hub 推给节点的也是旧版，客户端调用新接口只得到一句「HTTP 404」。这一版补上 hub 的在线升级，并让各端在 hub 需要升级时明确提示。

## §0 拍板

- **由用户点一下升级，不在后台悄悄升级**：hub 是唯一的对外入口，升坏了就从外面连不上。hub 定期检查新版本，客户端提示，用户在任意设备上点「升级 Hub」并确认一次。
- **升级 hub 就是升级整套**：hub 换成新版后照常把各节点换成同版本（`hub/nodes/node.go` 现有逻辑，不改）。
- **三种情况都算「Hub 需要升级」**：
  1. hub 查到了比自己新的 Release（`HubUpdate.available_version` 非空）；
  2. hub 比客户端旧：桌面端版本或安卓 versionName 高于 `current_version`（hub 自带的网页与 hub 同版本，不会出现）；
  3. hub 老到没有 `HubService`（0.11.0 及以前）：`GetHubUpdate` 返回 `Unimplemented`。
- **接口未实现的报错统一说清楚**：客户端把 Connect `Unimplemented` 显示为「版本过旧，不支持这个功能」，按出错的是节点还是 hub 换主语，节点给出版本号（来自节点信息）。不再显示「HTTP 404」。
- **只确认一次**：hub 重启不打断节点上运行中的任务，所以不区分有没有任务。
- 界面稿：`hub-upgrade.html`（各状态、确认、侧栏提示、报错文案、安卓首页提示条与关于页）。

## §1 契约（已提交，不要改）

`proto/trizano/hub/v1/hub.proto`：`HubService`（`GetHubUpdate`、`CheckHubUpdate`、`UpgradeHub`）和 `HubUpdate`；`event.proto` 的 `Event.hub_update = 18`（`HubUpdateChanged`）。字段含义见 proto 注释。

`HubUpdate` 的唯一 owner 是 hub 的升级器；任何变化（检查完成、开始升级、下载进度、失败）都作为 hub 自己的事件 `HubUpdateChanged` 进回放窗口（和 `PairingsChanged` 一样）。客户端在入口状态重拉时调用 `GetHubUpdate`，之后只靠事件更新。

## §2 S 服务端：升级器与 HubService

范围：新包 `server/hub/selfupdate`；`server/hub` 里注册 `HubService` 和事件；`server/cmd/trizano-carbon`（`version` 子命令、启动参数、原地重启）；文档（`docs/tech-route.md`、wiki 部署页中英、`CLAUDE.md` 架构一句）。

1. `trizano-carbon version` 打印 `version.Version` 一行。
2. `selfupdate.Updater`：
   - 配置：`Repo`（默认 `1molchuan/Trizano`）、`API` 与 `Download` 两个基地址（默认 `https://api.github.com`、`https://github.com`，测试换成 httptest）、`AppDir`（hub 程序所在目录）、`Restart func()`、`OnChange func(*hubv1.HubUpdate)`。
   - 检查：启动 1 分钟后第一次，之后每 6 小时；`CheckHubUpdate` 立即检查。`GET {API}/repos/{Repo}/releases/latest`（带 `User-Agent`），取 `tag_name`（去掉 `v`）、`body`、`html_url`；只认 `version.IsRelease` 的版本，用 `version.Compare` 比较。失败写 `check_error`（原文），成功清空并更新 `checked_at`。
   - 不能自动升级的原因（启动时算一次，写进 `unsupported_reason`；开发构建和桌面端内嵌时连检查也不做）：
     - 开发构建（`!version.IsRelease(version.Version)`）：「开发构建不自动升级」；
     - 桌面端独立模式（`hub.Config.SelfUpdate` 为 nil，hub 侧直接回这个原因）：「Hub 运行在桌面端里，随桌面端一起更新」；
     - `GOOS` 不是 linux、darwin：「这个平台没有 Hub 安装包」；
     - `AppDir` 里有 `trizano-carbon`、`trizano-h3`、`dist` 以外的条目：「安装目录 {dir} 里还有其他文件，不能整体替换」；
     - `--node-bin` 或 `--node-dist` 不是安装目录里的默认位置：「--node-bin 或 --node-dist 指向安装目录以外，升级后节点程序不会跟着更新」。
   - 升级（`UpgradeHub{version}`）：不能自动升级、`version` 不等于 `available_version`、已在升级中时回 `FAILED_PRECONDITION`。否则立即返回，后台：
     1. 下载 `{Download}/{Repo}/releases/download/v{v}/SHA256SUMS` 和 `trizano_{v}_{GOOS}_{GOARCH}.tar.gz`，下载中按约 1 秒一次更新 `downloaded_bytes`/`total_bytes`；
     2. 校验 SHA-256，不一致报「{文件} 的 SHA-256 与 SHA256SUMS 不一致」；
     3. 解压到 `AppDir` 的同级目录 `<AppDir>.next`（先删掉残留），压缩包顶层目录是 `trizano_{GOOS}_{GOARCH}/`，拒绝跳出顶层目录的条目；
     4. 运行 `<next>/trizano-carbon version`，输出必须等于 `v`；
     5. 原子互换 `<next>` 和 `AppDir`：darwin 用 `unix.RenamexNp(..., unix.RENAME_SWAP)`，linux 用 `unix.Renameat2(..., unix.RENAME_EXCHANGE)`（按平台分文件）；
     6. 换下来的旧目录改名为 `<AppDir>.prev`（先删掉更早的 `.prev`），然后调 `Restart`。
     任何一步失败：写 `upgrade_error`（原文），`upgrading=false`，删掉 `<next>`，`AppDir` 不动。
3. hub：`hub.Config` 加 `SelfUpdate *selfupdate.Config`；`HubService` 需要设备登录（和其他 hub 服务一样）；`OnChange` 把 `HubUpdateChanged` 追加进 hub 的事件日志。桌面端独立模式不传，`GetHubUpdate` 返回 `current_version` 和上面的原因。
4. `trizano-carbon` 主程序：`AppDir` 是解析符号链接后的程序目录；`Restart` 取消 `run` 的 context，`run` 正常关闭服务和 `h.Close()` 后，用 `syscall.Exec` 以原来的参数和环境运行 `<AppDir>/trizano-carbon`（`restart_unix.go`，和 `cmd/trizano-h3/restart_unix.go` 同样做法；Windows 不支持，上面已判定）。进程号不变，launchd/systemd 不受影响。
5. 日志：检查结果（有新版本时）、升级开始、成功（重启前）、失败各一行 `slog`。

测试（只写这些）：
- 检查：httptest 返回更新的 Release，`available_version`、`notes`、`release_url` 正确；返回同版本时 `available_version` 为空。
- 升级：在临时目录里造一个 `AppDir`（旧的 `trizano-carbon` 是打印旧版本的脚本），httptest 提供压缩包（新的 `trizano-carbon` 是打印新版本的脚本）和 `SHA256SUMS`；升级后 `AppDir` 是新内容、`.prev` 是旧内容、`Restart` 被调用。
- 校验失败：`SHA256SUMS` 不匹配时 `upgrade_error` 有原文，`AppDir` 不变。
- `AppDir` 里有多余文件时 `unsupported_reason` 非空，`UpgradeHub` 回 `FAILED_PRECONDITION`。

验收：Go 三平台 vet、全量测试。维护者真机验证：Linux 和 macOS 上各从旧版升一次。

## §3 W Web

范围：`web/`。

1. 状态：入口级 `hubUpdate`（`HubUpdate | null`）和 `hubTooOld`（`GetHubUpdate` 返回 `Unimplemented`），入口状态重拉时加载，`HubUpdateChanged` 事件覆盖。「需要升级」= `available_version` 非空 || `hubTooOld` || 桌面端版本高于 `current_version`。用户点「升级」时记下目标版本，重连后 `current_version` 等于它就提示一次「Hub 已升级到 {v}」。
2. 设置 → 关于：在「桌面应用」之后、「版本」之前加「Hub」区块，状态和文案按界面稿：已是最新（上次检查时间、检查更新）、有新版本（版本、更新说明 Markdown 可折叠、在 GitHub 查看、检查更新、升级 Hub）、正在升级（进度条、已下载/总大小）、重启中（连接断开时）、升级失败（原文、重试）、不能自动升级（原因 + 可复制的 `curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh | sh`）、版本过旧（同一条命令）、比桌面端旧。原来「已连接 Hub {entryNode.info.version}」改用 `current_version`。桌面端独立模式不显示这一块（原因非空且是内嵌时）。
3. 确认弹窗：「把 Hub 升级到 {v}？」，正文按界面稿，按钮「取消」「升级」。
4. 侧栏底部（设置入口上方）提示：蓝色「Hub 可升级到 {v}」，橙色「Hub 版本过旧，需要升级」（情况 2、3），升级中「Hub 升级中 {n}%」；点了打开 设置 → 关于。设置导航「关于」带小点。
5. `Unimplemented` 报错：在统一的错误转文字处处理，节点接口：「{节点} 上的节点版本过旧（{版本}），还不支持这个功能」；hub 接口：「Hub 版本过旧，还不支持这个功能」。项目知识面板的报错下方加「查看 Hub 更新」按钮（打开 设置 → 关于）。
6. 测试：`HubUpdateChanged` 的状态更新与「需要升级」三种情况；`Unimplemented` 文案。

验收：tsc、vitest 全量；浏览器里用临时 hub 截图走查各状态（可以临时改 hub 返回值，别提交）。

## §4 A 安卓

范围：`android/`。

1. `state/Store`：同 Web 的 `hubUpdate`、`hubTooOld`、事件处理、「需要升级」判断（安卓用 `BuildConfig.VERSION_NAME` 比较），复用现有的版本比较函数。
2. 首页：⚙ 的小点在 App 有新版或 Hub 需要升级时亮；列表顶部提示条（蓝/橙同 Web，点击进 关于与更新），蓝色可点 ✕ 隐藏，只对该版本生效（存 SharedPreferences）；橙色不能隐藏。
3. 设置 → 关于与更新：在 App 区块后加「Hub」区块，状态、按钮、确认对话框、文案与 Web 一致，命令可复制。
4. `Unimplemented` 报错文案同 Web（在现有错误转文字处）。
5. 测试（JVM）：「需要升级」三种情况的判断。

验收：`compileDebugKotlin`、单元测试。

## §5 发版前

- 版本号、`CHANGELOG.md`；发版说明写明：**这一版的 hub 要手动升级一次**（重跑 `setup.sh` 或按原方式替换），之后可以在客户端里一键升级。
- v0.11.0 的 Release 说明里「hub、节点和客户端可以分别升级」改成「先升级 hub」。
