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
      await n.click(/^Write /);
      await n.click(/notes\.md/);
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
      await n.click(/^Bash /);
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
      await n.open("长会话：多轮对话");
      await n.click(/显示更早的 \d+ 轮对话/);
      await n.top();
      await n.see("第一轮：介绍一下这个项目的目录结构。");
    },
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
];
