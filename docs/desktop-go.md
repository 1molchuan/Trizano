# 桌面端（MyGo 原生界面）

状态：2026-12 起，桌面端的界面是 MyGo 1.0（`v1.0.0-beta.10`）自己绘制的原生界面，不再有 WebView 里的网页。界面本身的迁移计划和差异台账在 [plans/native-ui.md](plans/native-ui.md) 与 [plans/native-ui-deviations.md](plans/native-ui-deviations.md)，这一页讲桌面程序（外壳）本身：它由什么组成、数据放在哪、怎么出包、哪些只能在真机上验证。

## 1. 现在是什么样

一个进程、一个 MyGo 窗口，窗口里是 `native/` 模块的界面（与浏览器里 `/native/` 的 wasm 版同一份代码）。窗口直接用 `connect` 客户端连 hub，不经过本地代理，也不再有 `/_desktop/*` 控制接口和固定的 loopback 端口。系统相关的事（托盘、系统通知和角标、自动更新、单机 hub、端口转发）由外壳 `desktop-go/cmd/trizano` 做，界面通过 `native/desktop` 里的接口和它对话。

两种模式没变：

- **单机（standalone）**：`internal/standalone` 在进程内起 hub，并拉起随包附带的本机 `trizano-h3`；窗口连这个 hub，配对码由外壳直接批准。这个 hub 同时内嵌旧网页（`/`）和原生的浏览器版（`/native/`），做法与 `make hub-release` 一致，所以局域网里的手机和别的设备打开本机端点的地址就能用。
- **远程（remote）**：连已有的 hub，可以存多个并切换；多入口、Hello 验证与钉扎、票据换发都在 `native/client`。

## 2. 目录

```
desktop-go/                       独立 Go 模块，replace 引用 ../server 和 ../native
  mygo.json                       应用标识、版本、更新公钥、各平台打包选项
  cmd/trizano/                    外壳：窗口、托盘、通知、更新、单机/远程模式的接线
  internal/store/                 数据目录、设备密钥、hubs.json，以及给 native/client 用的保管库
  internal/standalone/            进程内 hub 与本机节点
  internal/forward/               预览端口转发（127.0.0.1:<端口> 经 hub 的 PreviewService.Dial 隧道）
  internal/desktop/               standalone 与 forward 的接口定义
  scripts/                        build.sh（出包）、stage-resources.sh（各平台节点程序）、nsis/（安装脚本补丁）
native/                           界面与连接层（见 CLAUDE.md 的“native/ 模块”）
  desktop/                        桌面程序共用的窗口入口、弹出的终端窗口、托盘数据、通知点击解析、PDF 渲染子进程；浏览器版不含
  app/markdown/                   桌面端用 gomathgo 在进程内同步排版公式，浏览器版用 MathJax
  app/shell/                      界面向外壳要东西的接口（已存的 hub、本机端点、更新、开终端窗口、未保存状态）；外壳实现它，浏览器里没有
```

依赖方向是 `desktop-go → native → server`：`native` 保持“能编成 wasm 的纯客户端”，桌面独有的包都在 `!js` 文件里，不进浏览器版的体积。

## 3. 运行要求

| 平台 | 要求 |
|---|---|
| macOS | 13 或更高（终端用 Ghostty，要 13），Apple Silicon |
| Windows | Windows 10 或更高，x64；不再需要 WebView2 才能出界面 |
| Linux | GTK 4.14 或更高（Debian 13、Ubuntu 24.04 起），x64；托盘走 D-Bus 的 StatusNotifierItem，不再依赖 `libayatana-appindicator3-1`；更老的发行版装不上 deb/rpm（包管理器按依赖拒绝，不会装坏） |

WebKitGTK 6.0 仍在 deb/rpm 的依赖里，因为网页预览这一处要用系统 WebView（公式已改为进程内排版，PDF 预览已改为原生 PDFium WASM 子进程渲染，Word 预览已改为纯 Go 原生流式渲染）；它只在用到时才起，缺了只影响这一处。GNOME 没装 AppIndicator 扩展时没有托盘图标，这时关窗口仍然只隐藏，再次启动程序（单实例的二次启动）把它唤回来。

## 4. 数据与升级

数据目录沿用早先 Tauri 版的 `top.onemolchuan.code.desktop`：

| 东西 | 位置 |
|---|---|
| 设备密钥（所有 hub 共用一把 P-256） | `device_key.pem` |
| 已存的 hub、令牌、钉扎的 hub 公钥、入口列表、模式、单机设置 | `hubs.json` |
| 单机模式的 hub 和节点数据 | `standalone-hub/`、`standalone-node/` |
| 窗口位置和大小 | `window-state.json`（`StateKey: "main"`） |
| 更新偏好 | `updater.json` |
| 界面设置 | `storage.json` |
| 绘制方式（`cpu` 或 `gpu`，没选过就没有这个文件） | `drawing` |
| PDFium WASM 编译缓存（按 wasm 哈希分目录，旧哈希启动时清理） | `pdfium-cache/` |

从 v0.13 的 WebView 版覆盖安装后：登录和配对、已存的 hub、单机模式的会话、窗口位置都原样保留，不会出现配对页；通知方式从 `hubs.json` 带过来一次。**网页里的界面设置（主题、字体、快捷键、侧栏宽度、已读状态等）存在 WebView 的 localStorage 里，原生读不了，升级后回到默认值。** 要迁移得在主进程里起一次 WebView（常驻多一百多 MB），为少点几下设置不值得，所以接受重置（Tauri 换 MyGo 那次也出现过同样的情况）。

## 5. 外壳行为

- **关窗口只隐藏**：关到托盘后窗口只隐藏、不再像 WebView 版那样 3 分钟后销毁，因为界面的数据模型和事件流跟着窗口走，销毁就断流；代价是隐藏时仍占着窗口的内存（隐藏一小时后的真实数字见 §7 的真机项）。系统通知和角标直接用界面里的通知模块，旧的 `internal/notify`（第二条事件流）不再需要。
- **托盘**：打开、状态行、最多 5 条“等你处理”、本地 Web 端、检查更新、退出；数据读自界面的模型。
- **单实例**、macOS 点 Dock 图标重开窗口、Windows 窗口按钮随主题明暗。
- **在新窗口打开终端**：外壳再开一个 960×640 的窗口，里面只有那个终端；它和主窗口共用同一份模型（MyGo 的信号由读它的每个窗口共享），不另开事件流，实测多占十几 MB（Linux 容器）。同一个终端再点一次只是把已有的窗口提到前面；关掉就是真的关掉；退出登录或换 hub 时全部关闭。
- **退出前确认**：编辑器里有未保存的改动时，托盘退出、⌘Q、更新触发的重启都先问一次（先问未保存，再问“有任务在跑”）；关窗口隐藏不问，系统关机或注销不问。“等任务结束后重启”到点时若有未保存改动就继续等。
- **自动更新**：MyGo 的 updater 插件，公钥、GitHub 仓库、应用标识不变，已装的 v0.13 能自动更新到原生版；第一次发布先小范围手动安装试用，不走公开的发版；之后正式发版时已装的程序自动更新过来。有任务在跑时重启更新要三选一（仍要重启 / 等任务结束后重启 / 取消）。deb/rpm 装的不自更新。
- **预览端口转发**：`internal/forward` 监听同号 `127.0.0.1:<端口>`，每个本地 TCP 连接经 hub 的 `PreviewService.Dial` 打开一条隧道；端口被占用直接报错，不换端口。
- **绘制方式**：Windows 上默认用 CPU 绘制（MyGo 的 `MYGO_GPU=0`）。真机上 Direct3D 那层设备和驱动要多占约 95 MiB，核显笔记本 1920×1200 下用 CPU 画，滚动、拖分栏、终端刷屏都不卡。macOS 和 Linux 默认仍用显卡，因为 Retina、4K 屏上 CPU 绘制明显变慢，而且还没有真机数据。各平台默认值写在 `desktop-go/cmd/trizano/drawing.go` 一处。
  - 设置页“关于 → 桌面应用 → 绘制方式”可以在“省内存”和“显卡加速”之间切换，重启后生效。
  - 选择存在数据目录的 `drawing` 文件，不放进 `storage.json`：外壳要在 MyGo 建第一个窗口之前读到它，而 `storage.json` 归界面的设置存储所有，界面改设置时会整个重写这个文件。
  - 启动时外壳按选择设好 `MYGO_GPU`；环境里已经有 `MYGO_GPU` 时以它为准，设置行会说明。`MYGO_GPU=0` 会被子进程继承，单机模式拉起的节点、节点上的终端都会带着它，只影响在那些终端里启动的 MyGo 程序。
- **Excel 预览**支持 `.xlsx`、`.xlsm` 的只读原生表格，工作表标签、固定行号列标、双向虚拟化、区域选择与制表符复制。文件上限 32 MiB，每张表显示前 100,000 行、256 列。公式显示缓存结果，无缓存时显示公式，复杂版式可用工具条的本机程序打开按钮。浏览器版提供下载。
- **打开本机文件、外部链接**由界面直接做（`filespane`、`c.OpenURL`），外壳不再提供。

## 6. 出包与 CI

```bash
make desktop-go                                   # 本机平台
make desktop-go DESKTOP_PLATFORM=linux/amd64,windows/amd64
```

`make desktop-go` 先跑 `make native-web`（旧网页加原生浏览器版，放进 `server/hub/webui/dist`，进程内的 hub 用 `-tags embedweb` 内嵌它们），再调 `desktop-go/scripts/build.sh`：放好 Word 页的第三方文件（`native/web/prepare-embeds.sh`，来自 `web/node_modules`，缺了会出空白页，所以构建前必须就位）、组装六个平台的 `trizano-h3`（`stage-resources.sh`）、调 `mygo build`（版本 `v1.0.0-beta.10`，`go run` 取；beta.10 写出的 `install.sh` 在 GTK 低于 4.14 的系统上拒绝安装并说明原因）。Windows 安装包经 `scripts/nsis/makensis` 补丁后编译，补丁的匹配次数和 MyGo 写出的不一致时构建直接失败。

`mygo.json` 的字段在 1.0 里没有改名；相对旧版改了两处：`macos.minimumSystemVersion` 为 `13.0`，Linux 的 `depends` 去掉了 `libayatana-appindicator3-1`（GTK 和 WebKitGTK 的依赖由 MyGo 自己写进包里）。`NSAllowsLocalNetworking` 保留：预览转发的 WebView 要访问 `http://127.0.0.1:<端口>`。

CI 是 `.github/workflows/desktop-go.yml`（main 上改到 `desktop-go/**` 或 `native/**` 时自动跑，也可手动触发，`desktop.yml` 发版时调用它）：Ubuntu 上装好依赖、`make native-web`、`native` 和 `desktop-go` 的 vet 与测试，再交叉出 Linux（deb、rpm、tar.gz + `install.sh`）和 Windows 安装包；macOS 上同样 `make native-web` 后出 `.dmg`。版本号只在 `desktop-go/mygo.json` 一处（发版时与安卓的 `versionName` 一起改）。

实测的体积（2026-12-09，在 Linux 开发机上用 `build.sh` 交叉出包，brotli 质量 9；CI 用 11，brotli 那份会略小一点）：Windows 安装包 86.6 MB（解开后 `Trizano.exe` 125.5 MB），Linux deb 116.8 MB（程序 123.8 MB），macOS arm64 的 `.app` 266.6 MB（含六个平台的节点程序）。程序比不带内嵌网页时大约 50 MB，主要是 hub 内嵌的两个网页端：原生浏览器版的 wasm 以 gzip（14.9 MB）和 brotli（10.7 MB）两份存放，另有旧网页和 mermaid 等。Linux 容器（虚拟屏幕）里的常驻内存：连接页 Rss 约 110 MB；单机模式进入主界面后约 175 MB，含进程内 hub，不含 `trizano-h3`。这些不是真机数字，Windows 与 macOS 的内存要真机测。

### MyGo 的补丁

桌面程序和原生界面编译时用的不是上游原样的 MyGo，而是我们维护的一条带补丁的分支（`github.com/1molchuan/mygo` 的 `trizano-beta10`，基于上游 `v1.0.0-beta.10`，两个模块的 `go.mod` 里各有一条 `replace`）。补丁都和内存、空闲时不出帧有关：Windows 上用 CPU 绘制时只把变化的部分送上屏、空闲 2 秒后放掉整窗大小的画面；显卡绘制空闲时放掉纹理、藏起后放掉设备；macOS 在 60 Hz 及以下的屏上少留一张画面缓冲；输入框的光标 30 秒后停闪；回收界面元素时一并放掉它登记的处理函数。另有几项小功能：富文本编辑器能告诉外面输入法是否在组字、触屏笔记本不再被当成没有鼠标的平板、编辑器右键菜单显示实际生效的快捷键、编辑器的行内提示可以单独设颜色。从 beta.6 升到 beta.10 时没有补丁被上游覆盖；Windows 上 CPU 绘制“只送变化部分”的补丁按上游“隐藏窗口的首帧显示时补画”的新做法改了一处。清单与每一项的说明在那条分支的 `TRIZANO.md`。macOS 的三项只做过静态检查，Windows 的几项只在 Linux 的测试里跑过，见下一节。

## 7. 只能在真机上验证的

容器里（Debian 13、GTK 4.18、虚拟屏幕）验证过：全新数据目录出连接页、预置单机 `hubs.json` 自动拉起本机端点并进入主界面、远程配对后重启直接进入、本机端点的 `/` 与 `/native/` 都能打开。下面这些没有真机验证过，清单在 [plans/native-ui-deviations.md](plans/native-ui-deviations.md) 的“待补”里逐条登记：

- 窗口隐藏后的内存和 CPU（这个数字决定“不销毁窗口”是否站得住）。
- Windows 上窗口藏到托盘再打开：CPU 绘制（默认）时有没有白屏或旧画面闪一下、首次启动就藏在托盘的窗口第一次显示是否正常；显卡绘制藏起 10 秒后再打开能否正常重建设备（都牵涉 MyGo 补丁和上游 beta.10 的改动）。
- 三平台的托盘、系统通知（含点击跳转）、角标；macOS 的通知权限弹窗和退出后点通知拉起应用。
- 自绘标题栏的拖动、双击最大化、系统按钮让位（macOS 红绿灯、Windows 右上角三键、Linux 按钮）。
- 更新：从 v0.13 覆盖安装、自动更新到新版、有任务时的三选一。
- 多入口断一个再连；新窗口里的终端；退出前未保存改动的确认框。
- Windows 与 macOS 上的 mermaid 出图、PDF 原生渲染子进程（含慢链路按需加载）、Word 原生预览、Excel 真实表格首屏时间和滚动、端口转发预览。
- 中文输入法在启动页地址框和配对码框里的候选框位置。
- 带补丁的 MyGo 在真机上的表现：Windows 上 CPU 绘制只送变化的部分后画面是否完整、空闲放掉画面后第一次重画有没有卡顿、显卡绘制藏起再打开是否正常；macOS 上画面缓冲是否真的少了一两张（`footprint -p <pid>` 看 IOSurface）、有没有掉帧。

## 8. 历史

- **Tauri → MyGo 外壳（2026-12-04，v0.7.0 起）**：Tauri 那层约 4100 行 Rust 用 Go 重写，窗口里放 WebView 跑同一份网页；`internal/proxy` 在 `127.0.0.1:47801` 起本地服务提供网页、`/_desktop/*` 控制接口和反向代理，`internal/notify` 另跑一条事件流负责通知，隐藏 3 分钟后销毁窗口回收约 330 MB 的 WebView。好处是去掉 Rust 和 Linux 上的 GTK/WebKit 开发头，三个平台 `CGO_ENABLED=0` 交叉编译，Windows 安装包也能在 Linux 上出。数据目录与应用标识沿用 Tauri 版。Tauri 版 `desktop/` 随后删除。
- **WebView → 原生界面（2026-12）**：WebView 版实测 505 MB（Windows，开着 IDE；WebView 空载约 220 MB，Monaco 约 133 MB，优化不掉），原生界面原型在 Windows 上 88 MB，于是把界面迁到 MyGo 1.0 自绘。外壳的大部分代码（托盘、更新、单机模式、转发、macOS 通知权限）原样沿用，多入口与 Hello 验证搬进 `native/client`；`internal/proxy`、`internal/notify`、`/_desktop/*`、47801 端口、销毁重建窗口的逻辑都删掉了。路线上否决过的做法：把 `desktop-go` 的内部包并进 `native`（会让浏览器版的每个文件都要加构建标签）、把三个模块合并（MyGo 会进 `server/go.mod`）。macOS 最低版本从 12 提到 13，Linux 从 GTK 3 + WebKitGTK 4.1 提到 GTK 4.14，不出 Flatpak。
