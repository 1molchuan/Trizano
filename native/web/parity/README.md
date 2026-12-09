# 对拍台

在同一个临时 hub 上，把真实网页（`/`）和原生版的浏览器构建（`/native/`）操作到同一个状态，各截一张，拼成“左网页、右原生”的对照图。用来验收原生界面和网页是否 1:1。

## 准备

- Go、`/opt/node24/bin/node`、Chromium（默认 `/usr/bin/chromium`，可用 `CHROMIUM` 改）。
- `PLAYWRIGHT_CORE`：playwright-core 包的目录（必填）。
- `LINK_NODE_MODULES`：worktree 里还没有 `web/node_modules` 时，up.sh 用 `$LINK_NODE_MODULES <worktree>` 把主工作区装好的依赖链过来。不要在 worktree 里跑 pnpm。

## 用法

```sh
native/web/parity/up.sh /tmp/parity                                                  # 构建、起 hub、造数据、登录
/opt/node24/bin/node native/web/parity/shoot.mjs /tmp/parity /tmp/parity/out        # 跑全部场景
/opt/node24/bin/node native/web/parity/shoot.mjs /tmp/parity /tmp/parity/out edit   # 只跑 edit 场景（可写多个名字）
native/web/parity/down.sh /tmp/parity                                                # 停 hub 和节点
```

- **up.sh** 从当前 worktree 构建网页（vite build）、原生版（`web/build.sh --parity`，见下）、hub（`-tags embedweb`）、节点和假智能体（`fakeclaude` 叫 `claude`，`fakecodex` 叫 `codex`），源码没变就跳过（网页和 wasm 照常写进 worktree 里被 git 忽略的 `server/hub/webui/dist`、`native/web/dist`，其余产物在工作目录里）。hub 每次都从空状态起：`HOME`、`--data`、`--node-root` 都在 `<工作目录>/state` 下，端口取 47940–47989 里第一个空闲的。然后 `seed.mjs` 经节点的属主 socket 建两个工作区和一组会话（每种假智能体行为一个，外加多轮长会话、长标题、已归档、置顶），`signin.mjs` 用虚拟 passkey 配对、`trizano-carbon approve` 批准，把 cookie 存成 `signin.json`，网页和原生版同源，共用它。
- **shoot.mjs** 对每个场景按 宽 1200×800 / 窄 390×844、浅色 / 深色（`prefers-color-scheme`）各截一张对照图，存为 `<输出目录>/<场景>-<wide|narrow>-<light|dark>.png`，并生成 `index.html` 一页看完。

## 两台机器

`PARITY_SECOND_NODE=1 native/web/parity/up.sh <工作目录>` 另起第二个节点“Mac mini 二号”（同一个 hub，`join` 加 `trizano-carbon approve` 接入，数据在 `state/node2`），并留下标记 `<工作目录>/second-node`。它改变别的场景看到的东西（机器数、选机器一步），所以只用来拍标了 `needsSecondNode: true` 的场景（添加工作区的“选机器”一步）：有标记时不点名就只跑这些，没有标记时不跑它们。别的场景照常用不带这个变量的 `up.sh`。

## 加场景

在 `scenes.mjs` 里加一段：名字、标题，以及两边各自怎么到达同一个状态：

```js
{
  name: "ask",
  title: "打开提问的会话",
  web: (w) => w.open("提问"),
  native: (n) => n.open("提问"),
},
```

两边的驱动接口一样：`home()`、`open(会话标题)`、`terminal(i)`（打开 seed 建的第 i 个终端的页面）、`see(文字)`、`click(文字)`、`type(多行文字)`、`top()`；还可以直接用 `page`（playwright 的页面），原生这边另有 `ask(方法, 参数)` 直接发 automation 请求。文字可以是字符串，也可以是正则。网页这边按 DOM 找；原生版整页是一块画布，按 MyGo 无障碍树里元素的 label 找（字符串要完全相等，正则匹配到行和行里的元素时取里面那个），再用鼠标键盘按坐标操作。场景不能改动 hub 上的数据，否则后面的场景会看到改动。需要的会话没有就在 `seed.mjs` 里加。

## 原生版是怎么被驱动的

`web/build.sh --parity` 带上 `parity` 标签、去掉 `mygo_noinspector`：`native/app/parity` 打开 MyGo 的 automation 插件，让它监听 Go 的 wasm 运行时自带的进程内网络，并给页面一个 `trizanoAutomation(请求)`，发一行 automation 协议（`tree`、`act`、`input`、`idle` 等，见 MyGo 的 `docs/plugins/automation.md`），返回应答。不带这个标签的构建与原来逐字节相同。

## 已知的正常差异

- **时间**：两边页面的时钟都固定在造完数据后两小时，所以相对时间都显示“2 小时前”。绝对时间（时间线里的时刻、按钟点变的问候语）随运行的时刻变化，两边一致即可。
- **动画**：网页截图时停掉 CSS 动画、隐藏光标；原生版的转圈和闪烁的光标停不下来，截到的相位不定。
- **悬停和滚动条**：截图前鼠标移到右上角，避免悬停效果和原生版鼠标悬停才出现的滚动条；滚动中出现的指示条两边时机不同。
- **机器相关**：节点的名字是本机主机名，改动的路径里带工作目录，两边一样。
- 网页里与工作区相关的提示（如“1 个文件待审阅”）来自造数据时“改文件”会话改过的文件，每次都一样。
