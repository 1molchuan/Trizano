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
    native: async (n) => {
      await n.home();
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
