# 文件：用本机程序打开 + docx 预览

来源：用户转来的一条反馈（2026-12-06，截图第 1 条）原话：“文件树可以支持打开更多的文件类型：例如提供docx，pdf 文件这些的预览吗，现在在侧边栏打开发现都是不支持的，其实还挺影响使用的；或者是可以右键可以提供类似于选择对应的程序来打开比如选择 WPS 打开这些文档”。用户让“新开worktree实现”。

原则同 Issue #11（`docs/plans/issue11-ide.md`）：设计要轻，不改 proto，不加设置项，不加快捷键。唯一新增的依赖是前端的 `docx-preview`（已在基础分支加入 `web/package.json` 与锁文件，只在打开 docx 时按需加载）。

PDF 预览已在 v0.12.0（Issue #11）完成；反馈者看到“不支持”可能是版本旧，或客户端没有自带 PDF 查看器（Linux 桌面端、手机浏览器，Mac 桌面端未验证）。本次把 PDF 的回退按钮也换成“用本机默认程序打开”。

## 1. 用本机程序打开（仅桌面端）

**菜单**：`web/src/components/panes/files/FileMenuItems.tsx`（文件树右键和编辑区「更多文件操作」共用），在「在 X 中打开」之后，仅文件（非目录）且 `isDesktop()` 时加：
- 「用本机默认程序打开」
- 「在本机文件夹中显示」（用户可以在访达 / 资源管理器里右键“打开方式”选 WPS）
- 仅 Windows（`desktopPlatform() === "windows"`）再加「打开方式…」：系统自带的“打开方式”对话框。

**文件在哪**（新文件 `web/src/lib/openLocal.ts`，导出 `openLocally(node: Node, workspace: Workspace, path: string, action: "open" | "reveal" | "openWith")`）：
- 节点就是这台电脑：`node.kind === NodeKind.LOCAL && !node.wslDistro`，且桌面端连的 hub 在本机回环地址（复用 `lib/openIn.tsx` 的 `desktopHubHost()` 和 `LOOPBACK`，按需导出）。此时直接对原文件 `absolutePath(workspace, path)` 操作，在 WPS 里改完保存就落在原文件。
- 其他情况（SSH、反向、WSL 节点，或 hub 在别的机器）：页面 `fetch(rawUrl(nodeId, workspace.name, path, { download: true }))` 取字节，交给桌面端写到本机临时目录再操作；成功后 toast 提示「已在本机打开副本，修改不会同步回节点」。
- 出错用 `attempt` 弹 toast，错误带原因。

**桌面端**（`desktop-go`）：
- `POST /_desktop/open-path`，JSON `{path, action}`。
- `POST /_desktop/open-copy?name=<文件名>&action=<action>`，请求体是文件字节；写到 `os.TempDir()/trizano-open/<随机目录>/<文件名>`（每次新目录，不覆盖用户可能改过的旧副本），再按 action 操作；响应 `{path}`。
- 两个接口都走 `requireSecret`。
- `desktop.NativeHooks` 加：`OpenPath(path string) error`（`mygo.Shell.OpenPath`）、`ShowItemInFolder(path string)`（`mygo.Shell.ShowItemInFolder`）、`OpenWith(path string) error`。`OpenWith` 在 Windows 上是 `exec.Command("rundll32.exe", "shell32.dll,OpenAs_RunDLL", path).Start()`，其他平台返回错误（菜单本来不显示）；按平台拆文件（`*_windows.go` / `*_other.go`）。错误信息中文。
- web `lib/desktop.ts` 加 `desktopOpenPath(path, action)`、`desktopOpenCopy(name, bytes, action)`；后者请求体是原始字节，不能走只发 JSON 的 `desktopRequest`，直接用 `fetch` 加 `secretHeader()`。

**回退按钮**：`FilePreview` 里 PDF 在 `navigator.pdfViewerEnabled` 为假时，桌面端按钮从“用系统浏览器打开 /raw 网址”改为「用本机默认程序打开」，走 `openLocally`（`useNode(nodeId)` 取 node）。只对工作区内文件；外部文件（绝对路径）仍是现有的「复制路径」。

## 2. docx 预览

- `lib/fileIcon.ts` 加 `isDocx(path)`（只认 `.docx`；`.doc` 是旧二进制格式，不支持）。
- `OpenFile`（`FileEditor.tsx`）：`isPdf(path) || isDocx(path)` 都走 `FilePreview`，不进 Monaco。
- `FilePreview`：工作区内的 docx 不调 `readShown`；`fetch(url())` 取字节，按需 `import("docx-preview")` 后 `renderAsync` 渲染进一个可滚动容器。页面保持 Word 的白纸样式（和 PDF 一样），容器背景用中性灰。`version` 变化（刷新）时重新渲染。外部 docx（绝对路径）走现有二进制回退。
- 加载中用现有骨架；渲染失败显示 `PaneEmpty`：错误信息，加按钮（桌面端「用本机默认程序打开」，网页端「下载」）。

## 3. 测试与文档

- desktop-go：`internal/proxy/proxy_test.go` 的 `fakeNative` 补新方法；在 `TestProxySecurityAndControlAPI` 里加一段：`open-copy` 写出的文件名和内容正确、调用了 `OpenPath`。不另加测试。
- Web：不新增单测；`tsc`、vitest 全量通过。
- 检查：`cd desktop-go && go vet ./... && GOOS=windows go vet ./... && GOOS=darwin go vet ./... && go test ./internal/proxy/`；`cd server && go vet ./...`（若改到）。
- 浏览器走查由 Claude 做：docx 预览渲染、网页端不出现新菜单项。桌面端菜单与三个动作要在 Windows / Mac 真机验证。
- wiki `Daily-Use`（中英）补一两句；tech-route 桌面端一节补两个控制接口。
