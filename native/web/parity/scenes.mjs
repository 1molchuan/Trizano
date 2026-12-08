// The scenes shoot.mjs shoots. A scene is a name (of the files), a title (in
// index.html), and how to bring each client to the same view: web(w) and
// native(n), given the driver of the client (see shoot.mjs) and the size
// ({ size: "wide" | "narrow", wide }). Each starts in a new browser context, signed
// in unless signedOut, at no page: begin with home() or open(title).
//
// The sessions are those seed.mjs makes, opened by their titles. A scene must
// not change them: those after it would see the change.
export default [
  {
    name: "signin",
    title: "登录页",
    signedOut: true,
    web: async (w) => {
      await w.home();
      await w.see("配对这台设备");
    },
    native: async (n) => {
      await n.home();
      await n.see("配对这台设备");
    },
  },
  {
    name: "list",
    title: "会话列表，未打开会话",
    web: async (w, { wide }) => {
      await w.home();
      // Narrow, the list is behind a button.
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.see("置顶的会话");
    },
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
      await n.see("置顶的会话");
    },
  },
  {
    name: "approval",
    title: "打开待批准的会话",
    web: (w) => w.open("待批准"),
    native: (n) => n.open("待批准"),
  },
  {
    name: "edit",
    title: "打开改文件的会话，展开改动",
    web: async (w) => {
      await w.open("改文件");
      await w.click("已工作");
      await w.click("修改了");
    },
    native: async (n) => {
      await n.open("改文件");
      await n.click(/^已工作/);
      await n.click(/^修改了/);
    },
  },
  {
    name: "longtool",
    title: "打开长输出的会话，展开输出",
    web: async (w) => {
      await w.open("长输出");
      await w.click("已工作");
      await w.click("运行了");
    },
    native: async (n) => {
      await n.open("长输出");
      await n.click(/^已工作/);
      await n.click(/^运行了/);
    },
  },
  {
    name: "long-top",
    title: "打开长会话，载入全部轮次，滚到顶",
    web: async (w) => {
      await w.open("长会话：多轮对话");
      await w.click(/显示更早的 \d+ 轮对话/);
      await w.top();
      await w.see("第一轮：介绍一下这个项目的目录结构。");
    },
    native: async (n) => {
      // Past the first six of its folder, it is under 更多.
      await n.home();
      await n.click("更多");
      await n.click("长会话：多轮对话");
      await n.see("消息");
      await n.click(/显示更早的 \d+ 轮对话/);
      await n.top();
      await n.see("第一轮：介绍一下这个项目的目录结构。");
    },
  },
  // The replies echoing the parts of native/cmd/shot/markdown.md, which the
  // page `go run ./cmd/shot -markdown` draws too.
  ...["一", "二", "三"].map((part, i) => ({
    name: `markdown-${i + 1}`,
    title: `Markdown 示例${part}的回复`,
    web: async (w) => {
      await w.open(`Markdown 示例${part}`);
      // The web loads mermaid as the diagram first shows.
      if (part === "三") await w.page.locator(`.chat-markdown-codeblock svg[id^="mmd-"]`).first().waitFor();
    },
    native: async (n) => {
      await n.open(`Markdown 示例${part}`);
      // So does the native client, whose window waits for nothing meanwhile.
      if (part === "三") await n.page.waitForTimeout(4000);
    },
  })),
  {
    name: "markdown-image",
    title: "Markdown 示例三：点开图片的灯箱",
    web: async (w) => {
      await w.open("Markdown 示例三");
      await w.page.getByRole("img", { name: "示例图片" }).last().click();
      await w.page.getByRole("button", { name: "关闭预览" }).waitFor();
    },
    native: async (n) => {
      await n.open("Markdown 示例三");
      await n.click("示例图片");
    },
  },
  {
    name: "subagent",
    title: "打开子智能体的会话",
    web: (w) => w.open("子智能体"),
    native: (n) => n.open("子智能体"),
  },
  {
    name: "subagent-open",
    title: "打开子智能体的会话，展开这一轮",
    web: async (w) => {
      await w.open("子智能体");
      await w.click("已工作");
    },
    native: async (n) => {
      await n.open("子智能体");
      await n.click(/^已工作/);
    },
  },
  {
    name: "plan",
    title: "打开计划待确认的会话",
    web: (w) => w.open("计划待确认"),
    native: (n) => n.open("计划待确认"),
  },
  {
    name: "ask",
    title: "打开提问的会话",
    web: (w) => w.open("提问"),
    native: (n) => n.open("提问"),
  },
  {
    name: "background",
    title: "打开后台任务的会话",
    web: (w) => w.open("后台任务"),
    native: (n) => n.open("后台任务"),
  },
  {
    name: "codex",
    title: "打开 Codex 会话",
    web: (w) => w.open("Codex 会话"),
    native: (n) => n.open("Codex 会话"),
  },
  {
    name: "long-end",
    title: "打开长会话（停在末尾）",
    web: (w) => w.open("长会话：多轮对话"),
    native: (n) => n.open("长会话：多轮对话"),
  },
  {
    name: "composer",
    title: "输入框里输入多行文字",
    web: async (w) => {
      await w.open("置顶的会话");
      // The placeholder is drawn by CSS, not text to find.
      await w.page.locator("[contenteditable=true]").click();
      await w.type("第一行\n第二行，稍微长一点的一行文字\n第三行");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click("消息");
      await n.type("第一行\n第二行，稍微长一点的一行文字\n第三行");
    },
  },
  // The command palette: both clients open it with Ctrl+K, over a session or
  // over the list, and the field is found by its label (the web draws its
  // placeholder in CSS, not as text).
  {
    name: "palette",
    title: "命令面板，在会话页打开，未输入",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+k");
      await w.page.getByRole("combobox").waitFor();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+k");
      await n.see("搜索会话、操作和设置");
    },
  },
  {
    name: "palette-home",
    title: "命令面板，在会话列表页打开，未输入",
    web: async (w) => {
      await w.home();
      await w.page.waitForTimeout(1500);
      // The new session's field has the focus on Home and keeps the keys of its formats.
      await w.page.mouse.click(w.page.viewportSize().width / 2, 24);
      await w.page.keyboard.press("Control+k");
      await w.page.getByRole("combobox").waitFor();
    },
    native: async (n) => {
      await n.home();
      await n.see("置顶的会话");
      // The new session's field has the focus on Home and keeps the keys of its formats.
      await n.page.mouse.click(n.page.viewportSize().width / 2, 24);
      await n.page.keyboard.press("Control+k");
      await n.see("搜索会话、操作和设置");
    },
  },
  {
    name: "palette-query",
    title: "命令面板，输入“设置”：操作和设置两组",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+k");
      await w.page.getByRole("combobox").waitFor();
      await w.type("设置");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+k");
      await n.see("搜索会话、操作和设置");
      await n.type("设置");
    },
  },
  {
    name: "palette-sessions",
    title: "命令面板，输入“会话”：会话、操作、工作区三组，向下移一行",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+k");
      await w.page.getByRole("combobox").waitFor();
      await w.type("会话");
      await w.page.keyboard.press("ArrowDown");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+k");
      await n.see("搜索会话、操作和设置");
      await n.type("会话");
      await n.page.keyboard.press("ArrowDown");
    },
  },
  {
    name: "palette-panes",
    title: "命令面板，输入“窗格”：会话页多出的窗格行",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+k");
      await w.page.getByRole("combobox").waitFor();
      await w.type("窗格");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+k");
      await n.see("搜索会话、操作和设置");
      await n.type("窗格");
    },
  },
  {
    name: "palette-nomatch",
    title: "命令面板，输入找不到的字",
    web: async (w) => {
      await w.home();
      await w.page.waitForTimeout(1500);
      // The new session's field has the focus on Home and keeps the keys of its formats.
      await w.page.mouse.click(w.page.viewportSize().width / 2, 24);
      await w.page.keyboard.press("Control+k");
      await w.page.getByRole("combobox").waitFor();
      await w.type("zzqqxx");
    },
    native: async (n) => {
      await n.home();
      await n.see("置顶的会话");
      // The new session's field has the focus on Home and keeps the keys of its formats.
      await n.page.mouse.click(n.page.viewportSize().width / 2, 24);
      await n.page.keyboard.press("Control+k");
      await n.see("搜索会话、操作和设置");
      await n.type("zzqqxx");
    },
  },
  {
    name: "notice",
    title: "看着另一个会话，通知用的会话结束了一轮：弹出提示，标题带待处理数",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.send("通知用的会话", "hello");
      await w.see("通知用的会话 已完成");
      await w.page.waitForFunction(() => document.title === "(3) Trizano");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.send("通知用的会话", "hello");
      await n.see("通知用的会话 已完成");
      await n.page.waitForFunction(() => document.title === "(3) Trizano");
    },
  },
  {
    name: "notice-offer",
    title: "没有通知权限：提示开启系统通知",
    ungranted: true,
    web: async (w) => {
      await w.home();
      await w.see("开启浏览器系统通知");
    },
    native: async (n) => {
      await n.home();
      await n.see("开启浏览器系统通知");
    },
  },
  {
    name: "usage",
    title: "用量统计页",
    web: async (w) => {
      await w.home();
      await w.page.evaluate(() => (location.href = "/usage"));
      await w.see("每日趋势");
    },
    native: async (n) => {
      await n.home();
      await n.page.evaluate(() => (location.hash = "#/usage"));
      await n.see("每日趋势");
    },
  },
  {
    name: "usage-pricing",
    title: "用量统计页，打开自定义价格",
    web: async (w) => {
      await w.home();
      await w.page.evaluate(() => (location.href = "/usage"));
      await w.see("每日趋势");
      // Narrow, the button is its icon alone.
      await w.page.locator("button:has(.lucide-coins)").click();
      await w.see("模型单价配置");
    },
    native: async (n) => {
      await n.home();
      await n.page.evaluate(() => (location.hash = "#/usage"));
      await n.see("每日趋势");
      await n.click("自定义价格");
      await n.see("模型单价配置（USD / 1M Tokens）");
    },
  },
  {
    name: "usage-rule",
    title: "用量统计页，自定义价格里加一条规则",
    web: async (w) => {
      await w.home();
      await w.page.evaluate(() => (location.href = "/usage"));
      await w.see("每日趋势");
      await w.page.locator("button:has(.lucide-coins)").click();
      await w.see("模型单价配置");
      await w.click("新增规则");
      await w.page.getByPlaceholder("模型前缀，如 gpt-5").fill("gpt-5");
    },
    native: async (n) => {
      await n.home();
      await n.page.evaluate(() => (location.hash = "#/usage"));
      await n.see("每日趋势");
      await n.click("自定义价格");
      await n.see("模型单价配置（USD / 1M Tokens）");
      await n.click("新增规则");
      await n.click("模型前缀，如 gpt-5");
      await n.type("gpt-5");
    },
  },
  {
    name: "usage-bottom",
    title: "用量统计页，滚到底",
    web: async (w) => {
      await w.home();
      await w.page.evaluate(() => (location.href = "/usage"));
      await w.see("每日趋势");
      await w.page.mouse.move(800, 400);
      // Turns of the wheel a long way down reach the bottom.
      for (let i = 0; i < 5; i++) {
        await w.page.mouse.wheel(0, 1000);
        await w.page.waitForTimeout(300);
      }
    },
    native: async (n) => {
      await n.home();
      await n.page.evaluate(() => (location.hash = "#/usage"));
      await n.see("每日趋势");
      await n.page.mouse.move(800, 400);
      // Turns of the wheel a long way down reach the bottom.
      for (let i = 0; i < 5; i++) {
        await n.page.mouse.wheel(0, 1000);
        await n.page.waitForTimeout(300);
      }
    },
  },

  // The add-workspace dialog opens from the sidebar's button; the native
  // client's sidebar has none yet, so it opens it by trizanoWorkspace
  // (native/app/workspace/parity.go). With one machine online, both go
  // straight to its directories, at its home.
  {
    name: "workspace-add",
    title: "添加工作区对话框，机器的主目录",
    web: addWorkspace,
    native: addWorkspaceNative,
  },
  {
    name: "workspace-filter",
    title: "添加工作区：筛选子目录",
    web: async (w, size) => {
      await addWorkspace(w, size);
      await w.page.getByLabel("筛选子目录").click();
      await w.type("claude");
    },
    native: async (n) => {
      await addWorkspaceNative(n);
      await n.click("筛选子目录");
      await n.type("claude");
    },
  },
  {
    name: "workspace-nomatch",
    title: "添加工作区：筛选不到子目录",
    web: async (w, size) => {
      await addWorkspace(w, size);
      await w.page.getByLabel("筛选子目录").click();
      await w.type("zz");
      await w.see("没有匹配的子目录");
    },
    native: async (n) => {
      await addWorkspaceNative(n);
      await n.click("筛选子目录");
      await n.type("zz");
      await n.see("没有匹配的子目录");
    },
  },
  {
    name: "workspace-folder",
    title: "添加工作区：新建文件夹的表单",
    web: async (w, size) => {
      await addWorkspace(w, size);
      await w.click("新建文件夹");
      await w.see("创建");
    },
    native: async (n) => {
      await addWorkspaceNative(n);
      await n.click("新建文件夹");
      await n.see("创建");
    },
  },
  {
    name: "workspace-path",
    title: "添加工作区：编辑路径",
    web: async (w, size) => {
      await addWorkspace(w, size);
      await w.page.getByRole("button", { name: "编辑路径" }).click();
      await w.see("使用这个目录");
    },
    native: async (n) => {
      await addWorkspaceNative(n);
      await n.click("编辑路径");
      await n.see("路径");
    },
  },
  {
    name: "workspace-existing",
    title: "添加工作区：进入已是工作区的目录",
    web: async (w, size) => {
      await addWorkspace(w, size);
      await w.page.getByRole("button", { name: "编辑路径" }).click();
      await w.type("~/../repos/demo-app");
      await w.page.keyboard.press("Enter");
      await w.see("打开该工作区");
    },
    native: async (n) => {
      await addWorkspaceNative(n);
      await n.click("编辑路径");
      await n.type("~/../repos/demo-app");
      await n.page.keyboard.press("Enter");
      await n.see("打开该工作区");
    },
  },
  {
    name: "file-picker-empty",
    title: "跳转到文件：什么都没输入",
    web: async (w) => {
      await w.open("改文件");
      await w.page.keyboard.press("Control+p");
      await w.see("输入文件名查找");
    },
    native: async (n) => {
      await n.open("改文件");
      await n.page.keyboard.press("Control+p");
      await n.see("输入文件名查找");
    },
  },
  {
    name: "file-picker",
    title: "跳转到文件：输入文件名",
    web: async (w) => {
      await w.open("改文件");
      await w.page.keyboard.press("Control+p");
      await w.page.getByRole("combobox", { name: "按名称查找文件" }).waitFor();
      await w.type("md");
      await w.see("notes.md");
    },
    native: async (n) => {
      await n.open("改文件");
      await n.page.keyboard.press("Control+p");
      await n.see("按名称查找文件");
      await n.type("md");
      await n.see("notes.md");
    },
  },
  {
    name: "launcher",
    title: "打开右侧面板：新标签页（窄屏没有这个按钮）",
    web: async (w, { wide }) => {
      await w.open("置顶的会话");
      if (wide) await w.page.getByRole("button", { name: "打开右侧面板" }).click();
    },
    native: async (n, { wide }) => {
      await n.open("置顶的会话");
      if (wide) await n.click("打开右侧面板");
    },
  },
  {
    name: "pane",
    title: "文件窗格（快捷键）：宽屏停靠在对话旁，窄屏全屏",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Shift+E");
      await w.still();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Shift+E");
      await n.still();
    },
  },
  {
    name: "pane-max",
    title: "文件窗格最大化（快捷键）",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Shift+E");
      await w.page.keyboard.press("Control+Alt+E");
      await w.still();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Shift+E");
      await n.page.keyboard.press("Control+Alt+E");
      await n.still();
    },
  },
  {
    name: "tasks-empty",
    title: "后台任务窗格（快捷键），没有任务",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Shift+B");
      await w.still();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Shift+B");
      await n.still();
    },
  },
  {
    name: "tasks",
    title: "后台任务窗格：一个后台命令",
    web: async (w) => {
      await w.open("后台任务");
      await w.page.keyboard.press("Control+Shift+B");
      await w.still();
    },
    native: async (n) => {
      await n.open("后台任务");
      await n.page.keyboard.press("Control+Shift+B");
      await n.still();
    },
  },
  {
    name: "tasks-open",
    title: "后台任务窗格：展开命令，看它的输出",
    web: async (w) => {
      await w.open("后台任务");
      await w.page.keyboard.press("Control+Shift+B");
      await w.click("Run the dev server in the background");
      await w.still();
    },
    native: async (n) => {
      await n.open("后台任务");
      await n.page.keyboard.press("Control+Shift+B");
      await n.click("Run the dev server in the background");
      await n.still();
    },
  },
  {
    name: "tasks-agents",
    title: "后台任务窗格：两个后台子智能体，展开一个",
    web: async (w) => {
      await w.open("后台子智能体");
      await w.page.keyboard.press("Control+Shift+B");
      await w.click("Scan backend");
      await w.still();
    },
    native: async (n) => {
      await n.open("后台子智能体");
      await n.page.keyboard.press("Control+Shift+B");
      await n.click("Scan backend");
      await n.still();
    },
  },
  {
    name: "sidechat",
    title: "侧栏对话窗格（快捷键），还没有对话",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Shift+K");
      await w.still();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Shift+K");
      await n.still();
    },
  },
  {
    name: "sidechat-bound",
    title: "侧栏对话窗格：对话着改文件的会话",
    web: async (w) => {
      await w.bindSide("置顶的会话", "改文件");
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Shift+K");
      await w.still();
    },
    native: async (n) => {
      await n.bindSide("置顶的会话", "改文件");
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Shift+K");
      await n.still();
    },
  },
  {
    name: "sidechat-prompt",
    title: "侧栏对话窗格：对话着有提问的会话",
    web: async (w) => {
      await w.bindSide("置顶的会话", "提问");
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Shift+K");
      await w.still();
    },
    native: async (n) => {
      await n.bindSide("置顶的会话", "提问");
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Shift+K");
      await n.still();
    },
  },
  {
    name: "services",
    title: "服务窗格（快捷键）：这台机器上监听的端口",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Shift+V");
      await w.still();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Shift+V");
      await n.still();
    },
  },
  {
    name: "split",
    title: "向右分屏（快捷键，窄屏只显示一格）",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.keyboard.press("Control+Alt+D");
      await w.still();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.page.keyboard.press("Control+Alt+D");
      await n.still();
    },
  },
  {
    name: "tabs",
    title: "先后打开两个会话：窄屏顶部的会话标签",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.open("待批准");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.open("待批准");
    },
  },
  {
    name: "composer-queue",
    title: "输入框上方的排队消息",
    web: (w) => w.open("排队的会话"),
    native: (n) => n.open("排队的会话"),
  },
  {
    name: "composer-hash",
    title: "输入 # 打开委派菜单",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.locator("[contenteditable=true]").click();
      await w.type("让 #");
      await w.see("委派智能体与引用会话");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click("消息");
      await n.type("让 #");
      await n.see("委派智能体与引用会话");
    },
  },
  {
    name: "composer-slash",
    title: "输入 / 打开命令菜单",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.locator("[contenteditable=true]").click();
      await w.type("/");
      await w.see("命令");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click("消息");
      await n.type("/");
      await n.see("命令");
    },
  },
  {
    name: "composer-chip",
    title: "选中委派菜单的一项，变成行内标签",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.locator("[contenteditable=true]").click();
      await w.type("请 #cl");
      await w.page.keyboard.press("Enter");
      await w.type("看一下这个改动");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click("消息");
      await n.type("请 #cl");
      await n.page.keyboard.press("Enter");
      await n.type("看一下这个改动");
    },
  },
  {
    name: "composer-stash",
    title: "打开空的草稿暂存箱",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.getByRole("button", { name: "草稿暂存箱" }).click();
      await w.see("暂无暂存草稿");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click("草稿暂存箱");
      await n.see(/^暂无暂存草稿/);
    },
  },
  {
    name: "sidebar-menu",
    title: "侧栏的筛选与分组菜单，打开“分组”",
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.page.getByRole("button", { name: "筛选与分组" }).click();
      await w.page.getByRole("menuitem", { name: "分组" }).hover();
      await w.see("工作区");
    },
    native: async (n) => {
      await n.home();
      await n.click("筛选与分组");
      await n.click("分组");
      await n.see("工作区");
    },
  },
  {
    name: "sidebar-time",
    title: "侧栏按时间分组",
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.page.getByRole("button", { name: "筛选与分组" }).click();
      await w.page.getByRole("menuitem", { name: "分组" }).hover();
      await w.page.getByRole("menuitemradio", { name: "时间" }).click();
      await w.page.keyboard.press("Escape");
      await w.page.keyboard.press("Escape");
      await w.see("今天");
    },
    native: async (n) => {
      await n.home();
      await n.click("筛选与分组");
      await n.click("分组");
      await n.click("时间");
      await n.page.keyboard.press("Escape");
      await n.page.keyboard.press("Escape");
      await n.see("今天");
    },
  },
  {
    name: "sidebar-archived",
    title: "侧栏列出已归档的会话",
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.page.getByRole("button", { name: "筛选与分组" }).click();
      await w.page.getByRole("menuitemcheckbox", { name: "已归档" }).click();
      await w.page.keyboard.press("Escape");
      await w.see("已归档的会话");
    },
    native: async (n) => {
      await n.home();
      await n.click("筛选与分组");
      await n.click("已归档");
      await n.page.keyboard.press("Escape");
      await n.see("已归档的会话");
    },
  },
  {
    name: "sidebar-context",
    title: "侧栏会话行的右键菜单",
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.page.getByText("改文件").filter({ visible: true }).first().click({ button: "right" });
      await w.see("复制会话 ID");
    },
    native: async (n) => {
      await n.home();
      const { bounds: b } = await n.see("改文件");
      await n.page.mouse.click(b.x + b.width / 2, b.y + b.height / 2, { button: "right" });
      await n.see("复制会话 ID");
    },
  },
];

// addWorkspace opens the web client's add-workspace dialog; narrow, the
// sidebar with its button is behind a button.
async function addWorkspace(w, { wide }) {
  await w.home();
  if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
  await w.page.getByRole("button", { name: "添加工作区", exact: true }).first().click();
  await w.see("使用这个目录");
}

async function addWorkspaceNative(n) {
  await n.home();
  // The machine's state has come once the list shows its sessions.
  await n.see("置顶的会话");
  await n.page.evaluate(() => trizanoWorkspace("add"));
  await n.see("使用这个目录");
}
