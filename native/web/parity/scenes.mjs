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
];
