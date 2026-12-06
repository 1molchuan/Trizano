# Issue #11「ide优化」定稿：Markdown 默认渲染 + PDF 预览

需求（trizano-private#11）：1. markdown 默认加入简单的渲染；2. 加入 pdf 预览。评论：设计需要轻。追加（对话中）：网址被识别成文件，要求网站直接打开。

初稿 `/root/1molchuan-work/issue11/plan-draft.md`，agy 评审与实测 `/root/1molchuan-work/issue11/review-agy.md`（实验与截图在 `lab/`）。

原则：零新增依赖，不改 proto，不加设置项，不加快捷键，不碰安卓。三件事：Markdown 默认渲染（§2）、PDF 预览（§3）、网址不再被当成文件（§4，用户追加）。

## 1. 现状

- 电脑上工作区文件一律进 Monaco（`panes/files/FileEditor.tsx` 的 `useEditsFile`），所以 IDE 和会话侧文件窗格里的 `.md` 只能看源码；`FilePreview` 已有的 Markdown 渲染只在手机和外部文件上生效。会话侧文件窗格的「显示渲染/显示源码」菜单在电脑上形同虚设。
- PDF 经 Monaco 回退到 `FilePreview`，显示“无法预览此文件”。节点 `/raw`、`/media` 已把 PDF 当 inline 返回。
- 节点 `serveFile` 和 hub 反代 `newProxy.ModifyResponse` 给所有文件响应加 `CSP: sandbox; default-src 'none'; …`。实测 Chromium 156（headless 与有头）在这组头下 `<iframe>` 能正常渲染 PDF，但给 `<iframe>` 加 HTML `sandbox` 属性会被拦；WebKit 在这台机器上起不来（缺系统库），Safari/WKWebView 的表现未实测。

## 2. Markdown：打开即渲染，一键切源码

**模式状态**（`web/src/state/panes.ts`）：新增一个不持久化的 zustand store（与 `useGitViews`、`usePaneView` 同级），`wsKey → path → "render" | "source"`，未记录时为 undefined（默认渲染）。暴露 `useMarkdownMode(wsKey, path)`、`panes.setMarkdownMode(wsKey, path, mode)`。IDE 和会话侧文件窗格共用。

写入点：
- `panes.showFile(wsKey, path, line)`：`line !== undefined` 时写 `"source"`（`selectFile` 会清掉 `line`，只看 `files.line` 的话切回标签会跳回渲染）。
- `panes.followFile`：Markdown 写 `"source"`（跟随就是去看改动）。
- `components/ide/views.tsx` 新建文件后：Markdown 写 `"source"`（空文件渲染是一片白）。
- `panes.closeFiles` 和 `panes.previewFile` 替换斜体预览标签时，删掉对应条目（关标签即忘）。
- 切换按钮。

**分流**（`FileEditor.tsx` 的 `OpenFile`）：
- `useEditsFile` 不改（预览未保存的 `.md` 时 `mod+s` 仍能保存）。
- Markdown：`showSource = mode === "source" || (mode === undefined && reviewing)`；`reviewing && mode === undefined` 时用一个 effect 落定为 `"source"`，这样全部接受/拒绝后不会从 Monaco 跳回渲染，审阅中手动点「预览」也照样能看。
- `!edits || (isMarkdown(path) && !showSource) || isPdf(path)` 时渲染 `FilePreview`，否则 `EditorTab`。

**未保存文本**：`EditorModels` 加 `dirtyText(wsKey, path): string | undefined`，只在 `entry.dirty` 时返回 `model.getValue()`，直接读 `entries`、不碰 `lastUsed`。`OpenFile` 脏时把它传给 `FilePreview` 的新属性 `text`；有 `text` 时 `FilePreview` 不读文件，直接渲染。只在切换那一刻取一次，不做边打字边刷新。

**入口**：
- 一个小组件 `MarkdownModeButton`，放在 IDE `EditorArea` 和会话侧 `FilesPane` 标签栏的 `RunButton` 旁，仅对 `isMarkdown(active)` 显示（外部 `.md` 也显示，源码态走 `FilePreview` 现有的 `CodePreview`）：渲染态显示「源码」（CodeIcon），源码态显示「预览」（EyeIcon）。
- 删掉 `FilesPane` 溢出菜单里的「显示渲染/显示源码」和 `sourceAsked` 状态。
- `lib/commands.ts` 加一条命令面板项「切换 Markdown 预览」，不绑快捷键（`mod+shift+v` 已是 `pane.services`）。

不做：分栏同步预览、滚动同步、所见即所得、Monaco 内装饰渲染。

## 3. PDF：浏览器自带查看器

**前端**：
- `lib/fileIcon.ts` 加 `isPdf(path)`。
- `OpenFile` 对 `isPdf` 直接走 `FilePreview`；`FilePreview` 对 `isPdf` 不读文件，直接渲染；`openSessionFile`（`panes/files/openFile.ts`）对外部 `.pdf` 跳过 `readExternalFile`（它有 1 MiB 上限，`/media` 没有）直接 `panes.openFile`。
- `navigator.pdfViewerEnabled` 为真：`<iframe src={url()} title={文件名} className="size-full border-0">`，**不加 `sandbox` 属性**。工作区文件走 `/raw`，外部文件走 `/media`（沿用 `url()`）。
- 为假（安卓 Chrome、Linux 桌面端 WebKitGTK）：沿用 `PaneEmpty`「无法预览此文件」，桌面端（`isDesktop()`）按钮是「用系统应用打开」（`desktopOpenExternal(new URL(url(), location.origin).href)`），网页端按钮是现有的「下载」。

**响应头**：WKWebView/Safari 未实测，为防它们被沙箱拦，`Content-Type` 恰为 `application/pdf` 的响应改用不带 `sandbox` 的 CSP：`default-src 'none'; object-src 'self'; style-src 'unsafe-inline'`。其余照旧：`nosniff`、CORP、hub 剥 `Set-Cookie` 和票据头。
- hub `server/hub/nodes/registry.go` `newProxy.ModifyResponse`：这是信任边界，也是实际生效点（它覆盖节点的头，旧节点无需升级）。
- 节点 `server/node/files/raw.go` `serveFile`：同一条件同一条 CSP，保持两处一致。
- 安全：`nosniff` 下 `application/pdf` 只会交给 PDF 查看器，不会当 HTML/SVG 执行脚本；PDF 内的脚本跑在查看器自己的沙箱里，碰不到 hub 页面、cookie 或 RPC。按个人自托管的强度可以接受。

## 4. 网址不再被当成文件（用户追加）

用户原话：“对于网站识别问题 会识别成文件 要求网站直接打开”。截图里回复中的行内代码 `127.0.0.1:47994` 被点开成文件标签「127.0.0.1」。根因：`Markdown.tsx` 的 `parseFileRef` 把 `127.0.0.1` 当文件名、`:47994` 当行号；`github.com/x/y` 这类带路径的域名也被当成相对路径。第二轮评审与数据：`/root/1molchuan-work/issue11/review-agy-r2.md`（241 个真实会话、26,897 个行内代码片段，新规则改判 70 条，误判真实文件 0 条；清单 `lab/r2/full-list.md`）。

**识别**（`web/src/components/Markdown.tsx`）：新增导出的 `parseWebRef(raw): string | null`（返回要打开的网址）。`InlineCode` 里先判它，再判 `parseFileRef`；不依赖 `onOpenFile`（笔记、计划里也能点）。命中时和文件引用一样渲染成可点的 `<code role="button">`（不用 `<a>`，避免 ``[`x`](url)`` 嵌套）。
- 含 `...`、`…` 的片段直接当普通代码，网址和文件都不认（`github.com/...`、`README.md/...` 现在会变成坏的文件标签）。
- `https?://…`：先拒绝含 `< > { } $ *` 或非 ASCII 字符的（`http://localhost:<port>`、`https://备机域名` 这类文档占位），再要求 `new URL()` 能解析。原样打开。
- 本机或 IP 带端口：`^(localhost|\d{1,3}(\.\d{1,3}){3}|\[[0-9a-fA-F:]+\]):\d{1,5}(/\S*)?$`，补 `http://`。必须带端口；裸 IP、裸 `:端口`（全是行号）、`IP/掩码` 不算。
- 域名带端口或带路径：`^([a-z0-9-]+\.)+(TLD)(:\d{1,5})?(/\S*)?$` 且端口和路径至少有一个，补 `https://`。TLD 白名单：`com|org|net|io|dev|cn|ai|co|edu|gov|me|xyz|cloud|info|uk|jp|de|hk|tw|sg`。不收 `.app`（撞 `Trizano.app/Contents/…`），也不收和代码扩展名同名的（md/sh/py/rs/go/ts/js…）。裸域名不链接（和 `main.go` 分不开）。

**打开**：
- 本机地址（主机为 `localhost`、`127.0.0.1`、`0.0.0.0`、`[::1]`）指的是**节点**那台机器，客户端直接打开会连到自己。`panes/browser/url.ts` 的 `parseLoopbackPort` 把 `0.0.0.0`、`[::1]` 也认作本机，统一换成 `127.0.0.1`。
- `Markdown.tsx` 导出 `MarkdownUrlContext = createContext<((url: string) => void) | undefined>(undefined)`。行内代码命中的网址，以及 `MarkdownLink` 里 http(s) 链接的普通左键点击，都走同一个分流：本机地址且有 context → 调 context；否则照旧新标签页 / 桌面端 `desktopOpenExternal`。Cmd/Ctrl/中键照旧放行。
- 提供 context 的只有三处，不动十几个 `<Markdown>` 调用点：
  - `session/SessionView.tsx` 根节点：`openBrowserUrl(scope, nodeId, workspace.name, url)`，一处罩住时间线、待确认提示、侧栏对话、后台任务、会话侧文件和知识窗格。
  - `session/timeline/SubagentOverlay.tsx` 的 `DelegatedOverlayContent`：用**子会话自己的** `nodeId` 和 workspace（子代理可能在别的节点上）。
  - `ide/Workbench.tsx`：IDE 窗口没有浏览器窗格，`openBrowserUrl` 在这里会静默无反应。只在桌面端提供：`desktopStartForward(nodeId, port)` 成功后用 `desktopOpenExternal` 在系统浏览器打开转发后的地址。纯网页 IDE 不提供，退回新标签页（节点在远端时打不开，这一版接受）。

## 5. 测试与文档

- Go：`server/hub/nodes/registry_test.go` 加一个用例：`application/pdf` 响应的 CSP 不含 `sandbox`，其他类型仍含。其余只改因改动而失败的现有测试。
- Web：`Markdown.test.tsx` 加一个表驱动用例覆盖 `parseWebRef`。命中：`127.0.0.1:47994`、`localhost:5733`、`0.0.0.0:8080`、`10.0.2.2:8765`、`github.com/1molchuan/trizano`、`golang.org/x/sys/windows`、`tail351ef3.ts.net:47900`、`https://example.com/a`。不命中：`http://localhost:<port>`、`https://备机域名`、`github.com/...`、`main.go:120`、`src/app.ts:42`、`Trizano.app/Contents/MacOS/trizano`、`100.0.0.0/8`、`:3773`、`127.0.0.1`、`example.com`、`room.spawn/check`。另断言 `parseFileRef("github.com/...")` 为 null。`tsc`、vitest 全量通过。
- 浏览器走查由 Claude 做：md 默认渲染、切源码、待审阅 md 接受后不跳、未保存文本预览、PDF 内嵌显示、点 `127.0.0.1:端口` 打开内置浏览器而不是文件标签。
- wiki 的 IDE 相关页（中英各一）各加一两句；tech-route 安全一节注明 PDF 的 CSP 例外。
- 待用户在 Mac 上验证：MyGo 桌面端（WKWebView）里 PDF 是否内嵌显示、`pdfViewerEnabled` 是否为真。

## 6. 分包

两个 agy 包并行，都基于 `feat/issue11-ide`，文件基本不重叠：
- A 预览（§2、§3）：`panes/files/*`、`ide/EditorArea.tsx`、`ide/views.tsx`、`state/panes.ts`、`editor/{types,models}.ts`、`lib/fileIcon.ts`、`lib/commands.ts`、hub `registry.go`、节点 `raw.go`。
- B 网址（§4）：`Markdown.tsx`（含测试）、`panes/browser/url.ts`、`session/SessionView.tsx`、`session/timeline/SubagentOverlay.tsx`、`ide/Workbench.tsx`。
- 文档（wiki、tech-route）由 A 顺带写，B 在报告里给一句话交 A 合并时补。
