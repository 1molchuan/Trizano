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
