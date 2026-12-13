import { readFileSync } from "node:fs";
import { createServer } from "node:http";

import { cleanup, enrollment, entries, mock, pairing, pb, proxy } from "./requests.mjs";

// The scenes shoot.mjs shoots. A scene is a name (of the files), a title (in
// index.html), and how to bring each client to the same view: web(w) and
// native(n), given the driver of the client (see shoot.mjs) and the size
// ({ size: "wide" | "narrow", wide, hub: the hub's URL }). Each starts in a new browser context, signed
// in unless signedOut, at no page: begin with home() or open(title); with
// touch, on a touch screen alone.
//
// The sessions are those seed.mjs makes, opened by their titles. A scene must
// not change them: those after it would see the change.
// The editor's scenes. The web opens a file of demo-app in the files pane,
// maximized, by the tree, in the editor (a file awaiting review opens there
// at once). Only the editor is shot, where the web client has it, wide
// alone: phones show no editor.
const editorScenes = [
  { name: "editor", title: "编辑器：普通文件", path: "src/main.go" },
  { name: "editor-review", title: "编辑器：审阅三处改动", path: "src/server.go", reviewing: true },
  { name: "editor-review-new", title: "编辑器：审阅新文件", path: "src/feature.go", reviewing: true },
  {
    name: "editor-conflict",
    title: "编辑器：保存冲突的横幅",
    path: "scratch/conflict.txt",
    // The file goes back to its text, gets a word typed, changes on disk,
    // and the save meets the change.
    before: (d, o) => writeConflict(d, o, "第一行\n第二行\n"),
    then: async (d, o) => {
      await d.page.keyboard.type("改了");
      await writeConflict(d, o, "第一行\n磁盘上改了\n");
      await d.page.keyboard.press("Control+s");
      await d.see(/保存冲突/);
    },
  },
  {
    name: "editor-find",
    title: "编辑器：查找栏",
    path: "src/main.go",
    then: async (d) => {
      await d.page.keyboard.press("Control+f");
      // The bar's field takes the focus as the bar shows.
      await d.still();
      await d.page.keyboard.type("greeting");
    },
  },
  {
    name: "editor-complete",
    title: "编辑器：单词补全菜单",
    path: "src/main.go",
    // A new line below the first, and two letters of words the file holds: the menu below the caret.
    then: async (d) => {
      await d.page.keyboard.press("Control+Home");
      await d.page.keyboard.press("End");
      await d.page.keyboard.press("Enter");
      await d.page.keyboard.type("Ar");
      await d.still();
    },
  },
  // A file of each language the native editor tokenizes itself (fixture/langsamples).
  ...JSON.parse(readFileSync(new URL("../../fixture/langsamples/index.json", import.meta.url), "utf8")).map((f) => ({
    name: `lang-${f.id}`,
    title: `编辑器：${f.title ?? `${f.id} 的语法高亮`}`,
    path: f.path,
  })),
].map((e) => ({
  name: e.name,
  title: e.title,
  wideOnly: true,
  web: async (w, o) => {
    await e.before?.(w, o);
    await w.open("改文件");
    await w.page.keyboard.press("Control+Shift+E");
    await w.page.keyboard.press("Control+Alt+E");
    const parts = e.path.split("/");
    for (const dir of parts.slice(0, -1)) await w.page.getByRole("treeitem", { name: dir, exact: true }).click();
    await w.page.getByRole("treeitem", { name: parts.at(-1), exact: true }).click();
    if (!e.reviewing) await w.page.getByRole("button", { name: "编辑", exact: true }).click();
    const editor = w.page.locator("[data-editor]");
    await editor.locator(".view-lines").first().waitFor();
    await w.still();
    if (e.then) {
      await editor.locator(".view-lines").first().click({ position: { x: 300, y: 30 } });
      await e.then(w, o);
    }
    await w.still();
    return await editor.boundingBox();
  },
  native: async (n, o) => {
    await e.before?.(n, o);
    await n.open("改文件");
    await n.click("消息");
    await n.page.keyboard.press("Control+Shift+E");
    await n.page.keyboard.press("Control+Alt+E");
    const parts = e.path.split("/");
    for (let i = 1; i <= parts.length; i++) await n.click(parts.slice(0, i).join("/"));
    if (e.reviewing) await n.see("审阅操作");
    else await n.click("在编辑器中编辑");
    await n.still();
    if (e.then) {
      // The editor is where the web's is.
      await n.page.mouse.click(o.clip.x + 300, o.clip.y + 30);
      await e.then(n, o);
    }
    await n.still();
    return o.clip;
  },
}));

// knowledge opens the knowledge's session and its knowledge pane, by its
// shortcut, and returns the driver.
async function knowledge(d) {
  await d.open("项目知识");
  await d.page.keyboard.press("Control+Alt+K");
  await d.see("Windows 锁文件方案");
  await d.still();
  return d;
}

// webTab and nativeTab click a view's tab of the knowledge, whose words the
// capsules over the composer share.
async function webTab(w, label) {
  await w.page.getByRole("tab", { name: new RegExp(`^${label}`) }).click();
  await w.still();
}

// A phone's tabs scroll sideways, as Playwright's click scrolls the web's
// into view.
async function nativeTab(n, label) {
  const tab = async () => (await n.ask("tree")).nodes.find((x) => x.role === "tab" && x.label === label);
  await n.ask("act", { id: (await tab()).id, action: "scrollIntoView" });
  await n.still();
  const { bounds: b } = await tab();
  await n.page.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
  await n.still();
}

// The files pane over the session that edited files of demo-app, opened with
// its shortcut and maximized: each scene opens what it shows through the
// tree, whose rows the web names by their file's name and the native client
// by its path. A file shows by what it is: code, Markdown, an image, a log
// too long to read whole.
const filesScenes = [
  // Narrow, the tree has the pane to itself, with no words of its own.
  { name: "files", title: "文件窗格：文件树", see: "在文件树里选择一个文件。", narrowSee: "文件树", role: "tree" },
  { name: "files-code", title: "文件窗格：代码预览", open: [["src", "src"], ["main.go", "src/main.go"]], see: "main.go", role: "tab" },
  { name: "files-md", title: "文件窗格：Markdown 预览", open: [["README.md", "README.md"]], see: "一个示例项目。" },
  { name: "files-image", title: "文件窗格：图片预览", open: [["assets", "assets"], ["logo.png", "assets/logo.png"]], see: "全尺寸预览", role: "button" },
  // The frames of the embedded pages: a Word document, whose page the hub serves, and a PDF, which
  // only a browser with a viewer of its own shows (a headless one has none: the words of its fallback).
  { name: "files-docx", title: "文件窗格：Word 文档（内嵌页）", open: [["docs", "docs"], ["report.docx", "docs/report.docx"]], see: "report.docx", role: "tab", wait: 2500 },
  { name: "files-pdf", title: "文件窗格：PDF", open: [["docs", "docs"], ["spec.pdf", "docs/spec.pdf"]], see: "spec.pdf", role: "tab", wait: 1500 },
  { name: "files-large", title: "文件窗格：大文件查看器", open: [["logs", "logs"], ["big.log", "logs/big.log"]], see: "文件较大，只读查看" },
  { name: "files-menu", title: "文件窗格：文件的右键菜单（有意不同：原生把打开方式、复制路径收进二级菜单，只看原生一侧）", menu: ["README.md", "README.md"], see: "复制相对路径", nativeSee: "复制路径" },
].map((f) => ({
  name: f.name,
  title: f.title,
  web: async (w, { wide }) => {
    await w.open("改文件");
    await w.page.keyboard.press("Control+Shift+E");
    await w.page.keyboard.press("Control+Alt+E");
    for (const [web] of f.open ?? []) await w.page.getByRole("treeitem", { name: web, exact: true }).click();
    if (f.menu) await w.page.getByRole("treeitem", { name: f.menu[0], exact: true }).click({ button: "right" });
    const label = wide ? f.see : (f.narrowSee ?? f.see);
    if (f.role && (!f.narrowSee || !wide)) await w.page.getByRole(f.role, { name: label, exact: true }).first().waitFor();
    else await w.see(label);
    await w.page.waitForTimeout(f.wait ?? 0);
    await w.still();
  },
  native: async (n, { wide }) => {
    await n.open("改文件");
    await n.click("消息");
    await n.page.keyboard.press("Control+Shift+E");
    await n.page.keyboard.press("Control+Alt+E");
    for (const [, native] of f.open ?? []) await n.click(native);
    if (f.menu) {
      const { bounds: b } = await n.see(f.menu[1]);
      await n.page.mouse.click(b.x + b.width / 2, b.y + b.height / 2, { button: "right" });
    }
    await n.see(f.nativeSee ?? (wide ? f.see : (f.narrowSee ?? f.see)));
    await n.page.waitForTimeout(f.wait ?? 0);
    await n.still();
  },
}));

// The browser pane over the session that edited files of demo-app, opened
// with its shortcut, on a page of fixed words a server of this bench serves
// on the node's machine, which its Chromium streams to both clients: each
// scene takes the steps the one before took, and one more. The page's
// button is where a pick lands.
const fixedHTML = `<!doctype html><meta charset="utf-8"><title>示例页面</title>
<style>body{font:16px system-ui,sans-serif;margin:0;padding:24px;background:#f8fafc;color:#0f172a}h1{margin:0 0 12px;font-size:24px}p{margin:0 0 16px;color:#475569}button{padding:8px 16px;font-size:14px;border:0;border-radius:8px;background:#2563eb;color:#fff}</style>
<h1>示例页面</h1><p>这是对拍用的固定页面。</p><button id="save">保存设置</button>`;
let fixedURL;

// fixedPage is the address of the fixed page, serving it from a port of the
// machine's loopback once, until the shooting ends.
async function fixedPage() {
  if (!fixedURL) {
    const server = createServer((_, res) => res.setHeader("Content-Type", "text/html; charset=utf-8").end(fixedHTML)).unref();
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    fixedURL = `http://127.0.0.1:${server.address().port}/`;
  }
  return fixedURL;
}

const emptyBrowser = "在上方地址栏输入 URL，或从「服务」窗格打开开发服务器";
// Where a pick lands in the page, as its stage's own pixels: on the button.
const pick = { x: 70, y: 122 };
const note = "按钮右边距太窄";

// closeTabs closes the tabs of the node's browser, which both clients leave
// open: the pane of the next scene starts empty.
async function closeTabs(request, hub, node) {
  const base = `${hub}/nodes/${node}/trizano.node.v1.BrowserService`;
  const { tabs = [] } = await (await request.post(`${base}/ListTabs`, { data: {} })).json();
  for (const tab of tabs) await request.post(`${base}/CloseTab`, { data: { name: tab.name } });
}

const browserSteps = {
  // The pane open, empty.
  empty: {
    web: async (w, { hub, node }) => {
      await closeTabs(w.page.request, hub, node);
      await w.open("改文件");
      await w.page.keyboard.press("Control+Alt+W");
      await w.see(emptyBrowser);
    },
    native: async (n, { hub, node }) => {
      await closeTabs(n.page.request, hub, node);
      await n.open("改文件");
      await n.click("消息");
      await n.page.keyboard.press("Control+Alt+W");
      await n.see(emptyBrowser);
    },
  },
  // The fixed page typed in the address bar and entered.
  page: {
    web: async (w) => {
      const bar = w.page.getByLabel("浏览器地址栏");
      await bar.fill(await fixedPage());
      await bar.press("Enter");
      await w.page.waitForTimeout(4000);
    },
    native: async (n) => {
      await n.click("浏览器地址栏");
      await n.page.keyboard.type(await fixedPage());
      await n.page.keyboard.press("Enter");
      await n.see("浏览器画面");
      await n.page.waitForTimeout(4000);
    },
  },
  annotate: {
    web: (w) => w.page.getByRole("button", { name: "批注", exact: true }).click(),
    native: (n) => n.click("批注"),
  },
  // A click on the button asks for its element, and the card for a comment.
  pick: {
    web: async (w) => {
      const b = await w.page.getByLabel("网页批注覆盖层").boundingBox();
      await w.page.mouse.move(b.x + pick.x, b.y + pick.y);
      await w.page.waitForTimeout(500);
      await w.page.mouse.click(b.x + pick.x, b.y + pick.y);
      await w.page.getByRole("dialog", { name: "添加网页批注" }).waitFor();
    },
    native: async (n) => {
      const { bounds: b } = await n.see("网页批注覆盖层");
      await n.page.mouse.move(b.x + pick.x, b.y + pick.y);
      await n.page.waitForTimeout(500);
      await n.page.mouse.click(b.x + pick.x, b.y + pick.y);
      await n.see("添加网页批注");
    },
  },
  // The comment written and entered: the note is a pin on the page and a card in the dock.
  comment: {
    web: async (w) => {
      await w.type(note);
      await w.page.keyboard.press("Control+Enter");
      await w.page.getByLabel("待发送的网页批注").waitFor();
    },
    native: async (n) => {
      await n.page.keyboard.type(note);
      await n.page.keyboard.press("Control+Enter");
      await n.see("待发送的网页批注");
    },
  },
};

const browserScenes = [
  { name: "browser", title: "浏览器窗格：空", steps: ["empty"] },
  { name: "browser-page", title: "浏览器窗格：打开一个页面", steps: ["empty", "page"] },
  { name: "browser-annotate", title: "浏览器窗格：批注模式的提示", steps: ["empty", "page", "annotate"] },
  { name: "browser-pick", title: "浏览器窗格：点选元素后的批注卡", steps: ["empty", "page", "annotate", "pick"] },
  { name: "browser-note", title: "浏览器窗格：批注的针与输入框上方的坞（窄屏时窗格盖住输入框，不拍）", wideOnly: true, steps: ["empty", "page", "annotate", "pick", "comment"] },
  {
    // The launcher of the panes lists the servers of the node.
    name: "browser-launcher",
    title: "窗格启动器：开发服务器（窄屏没有启动器快捷键，不拍）",
    wideOnly: true,
    steps: [],
    web: async (w) => {
      await fixedPage();
      await w.open("改文件");
      await w.page.keyboard.press("Control+\\");
      await w.see("开发服务器");
    },
    native: async (n) => {
      await fixedPage();
      await n.open("改文件");
      await n.click("消息");
      await n.page.keyboard.press("Control+\\");
      await n.see("开发服务器");
    },
  },
].map((b) => ({
  name: b.name,
  title: b.title,
  wideOnly: b.wideOnly,
  web: b.web ?? (async (w, o) => { for (const s of b.steps) await browserSteps[s].web(w, o); }),
  native: b.native ?? (async (n, o) => { for (const s of b.steps) await browserSteps[s].native(n, o); }),
  // The last scene's tabs go with it.
  cleanup: async (request, hub) => {
    const { nodes } = await (await request.post(`${hub}/trizano.hub.v1.NodeService/ListNodes`, { data: {} })).json();
    await closeTabs(request, hub, nodes[0].name.replace("nodes/", ""));
  },
}));

// noticeTitle is the title the web client showed in the notice scene, which
// the native one is to show too.
let noticeTitle;

// compose has the page's input method compose text in the focused input,
// uncommitted, as Pinyin before a candidate is chosen.
async function compose(page, text) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Input.imeSetComposition", { text, selectionStart: text.length, selectionEnd: text.length });
}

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
    name: "list-touch",
    title: "会话列表，触屏：折叠着子会话的父会话",
    touch: true,
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      // The pending sessions push the second workspace below the fold.
      await w.see("置顶的会话");
      await w.page.mouse.move(110, 475);
      await w.page.mouse.wheel(0, 700);
      await w.see("委派的父会话");
    },
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
      await n.see("置顶的会话");
      await n.page.mouse.move(110, 475);
      await n.page.mouse.wheel(0, 700);
      await n.see("委派的父会话");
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
      await n.open("长会话：多轮对话");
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
    name: "math",
    title: "数学公式：行内、块、过宽的块和写错的公式",
    web: async (w) => {
      await w.open("数学公式");
      await w.page.locator(".katex").first().waitFor();
    },
    native: async (n) => {
      await n.open("数学公式");
      // MathJax loads as the first formula shows, and the window waits for
      // nothing meanwhile.
      await n.page.waitForTimeout(5000);
    },
  },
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
  {
    name: "composer-composing",
    title: "输入框里输入法正在组字，未上屏",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.locator("[contenteditable=true]").click();
      await compose(w.page, "hiq y");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click("消息");
      await compose(n.page, "hiq y");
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
    native: async (n, o) => {
      await n.home();
      await arrived(n, o);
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
    native: async (n, o) => {
      await n.home();
      await arrived(n, o);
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
    // How many wait depends on the sessions seeded: the native client's
    // title is to count as the web's does.
    web: async (w) => {
      await w.open("置顶的会话");
      await w.send("通知用的会话", "hello");
      await w.see("通知用的会话 已完成");
      const title = await w.page.waitForFunction(() => /^\(\d+\) Trizano$/.test(document.title) && document.title);
      noticeTitle = await title.jsonValue();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.send("通知用的会话", "hello");
      await n.see("通知用的会话 已完成");
      await n.page.waitForFunction((title) => document.title === title, noticeTitle);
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

  // The machines page: the hub's own node alone, chosen, its telemetry live
  // (the figures are the machine's own, and move between the two shots).
  {
    name: "machines",
    title: "机器页：拓扑和本机遥测",
    web: async (w) => {
      await w.home();
      await w.page.evaluate(() => (location.href = "/machines"));
      await w.see("实时");
    },
    native: async (n) => {
      await n.home();
      await n.page.evaluate(() => (location.hash = "#/machines"));
      await n.see("实时");
    },
  },
  {
    name: "machines-bottom",
    title: "机器页，滚到底：网络、磁盘和占用最高的程序",
    web: async (w) => {
      await w.home();
      await w.page.evaluate(() => (location.href = "/machines"));
      await w.see("实时");
      // Over the page, narrow too.
      await w.page.mouse.move(w.page.viewportSize().width / 2, 400);
      for (let i = 0; i < 5; i++) {
        await w.page.mouse.wheel(0, 1000);
        await w.page.waitForTimeout(300);
      }
    },
    native: async (n) => {
      await n.home();
      await n.page.evaluate(() => (location.hash = "#/machines"));
      await n.see("实时");
      await n.page.mouse.move(n.page.viewportSize().width / 2, 400);
      for (let i = 0; i < 5; i++) {
        await n.page.mouse.wheel(0, 1000);
        await n.page.waitForTimeout(300);
      }
    },
  },

  // The add-workspace dialog opens from the sidebar's button. With one
  // machine online, both go straight to its directories, at its home.
  {
    name: "workspace-add",
    title: "添加工作区对话框，机器的主目录",
    web: addWorkspace,
    native: addWorkspaceNative,
  },
  // With a second machine online (up.sh with PARITY_SECOND_NODE), the dialog
  // starts with the choice of the machine.
  {
    name: "workspace-machine",
    title: "添加工作区：选机器（两台机器在线）",
    needsSecondNode: true,
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.page.getByRole("button", { name: "添加工作区", exact: true }).first().click();
      await w.see("选择要添加工作区的机器。");
    },
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
      await n.see("置顶的会话");
      await n.click("添加工作区");
      await n.see("选择要添加工作区的机器。");
    },
  },
  {
    name: "workspace-machine-next",
    title: "添加工作区：选了第二台机器后的目录",
    needsSecondNode: true,
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.page.getByRole("button", { name: "添加工作区", exact: true }).first().click();
      await w.page.getByRole("button", { name: "Mac mini 二号" }).click();
      await w.see("使用这个目录");
    },
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
      await n.see("置顶的会话");
      await n.click("添加工作区");
      await n.click("Mac mini 二号");
      await n.see("使用这个目录");
    },
  },
  {
    name: "workspace-filter",
    title: "添加工作区：筛选子目录",
    web: async (w, size) => {
      await addWorkspace(w, size);
      await w.page.getByLabel("筛选子目录").click();
      await w.type("claude");
    },
    native: async (n, o) => {
      await addWorkspaceNative(n, o);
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
    native: async (n, o) => {
      await addWorkspaceNative(n, o);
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
    native: async (n, o) => {
      await addWorkspaceNative(n, o);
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
    native: async (n, o) => {
      await addWorkspaceNative(n, o);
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
    native: async (n, o) => {
      await addWorkspaceNative(n, o);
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
    name: "knowledge",
    title: "项目知识窗格（快捷键）：笔记，输入框上方挂接的胶囊",
    web: async (w) => {
      await knowledge(w);
    },
    native: async (n) => {
      await knowledge(n);
    },
  },
  {
    name: "knowledge-note",
    title: "项目知识：打开一条笔记",
    web: async (w) => {
      await knowledge(w);
      await w.click("用作业对象管理子进程。");
      await w.still();
    },
    native: async (n) => {
      await knowledge(n);
      await n.click("Windows 锁文件方案");
      await n.still();
    },
  },
  {
    name: "knowledge-todos",
    title: "项目知识：项目待办（已完成的沉底，等前置的上锁）",
    web: async (w) => webTab(await knowledge(w), "项目待办"),
    native: async (n) => nativeTab(await knowledge(n), "项目待办"),
  },
  {
    name: "knowledge-plans",
    title: "项目知识：计划列表",
    web: async (w) => webTab(await knowledge(w), "计划"),
    native: async (n) => nativeTab(await knowledge(n), "计划"),
  },
  {
    name: "knowledge-plan",
    title: "项目知识：打开计划（Markdown 与它的待办）",
    web: async (w) => {
      await webTab(await knowledge(w), "计划");
      await w.page.getByText("发版清单").first().click();
      await w.still();
    },
    native: async (n) => {
      await nativeTab(await knowledge(n), "计划");
      await n.click("发版清单");
      await n.still();
    },
  },
  {
    name: "knowledge-memory",
    title: "项目知识：记忆与规则",
    web: async (w) => webTab(await knowledge(w), "记忆与规则"),
    native: async (n) => nativeTab(await knowledge(n), "记忆与规则"),
  },
  {
    name: "knowledge-search",
    title: "项目知识：搜索“锁”，高亮命中",
    web: async (w) => {
      await knowledge(w);
      await w.page.getByRole("button", { name: /^搜索 demo-app/ }).first().click();
      await w.type("锁");
    },
    native: async (n) => {
      await knowledge(n);
      await n.click("搜索 demo-app");
      await n.type("锁");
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
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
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
      // The seeded sessions are today's until midnight, then the last week's.
      await w.see(/今天|最近 7 天/);
    },
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
      await n.click("筛选与分组");
      await n.click("分组");
      await n.click("时间");
      await n.page.keyboard.press("Escape");
      await n.page.keyboard.press("Escape");
      await n.see(/今天|最近 7 天/);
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
      // The pending sessions push the second workspace below the fold.
      await w.see("置顶的会话");
      await w.page.mouse.move(110, 475);
      await w.page.mouse.wheel(0, 700);
      await w.see("已归档的会话");
    },
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
      await n.click("筛选与分组");
      await n.click("已归档");
      await n.page.keyboard.press("Escape");
      await n.see("置顶的会话");
      await n.page.mouse.move(110, 475);
      await n.page.mouse.wheel(0, 700);
      await n.see("已归档的会话");
    },
  },
  {
    name: "sidebar-context",
    title: "侧栏会话行的右键菜单",
    web: async (w, { wide }) => {
      await w.home();
      if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
      await w.page.getByText("Markdown 示例一").filter({ visible: true }).first().click({ button: "right" });
      await w.see("复制会话 ID");
    },
    native: async (n, { wide }) => {
      await n.home();
      if (!wide) await n.click("显示侧栏");
      const { bounds: b } = await n.see("Markdown 示例一");
      await n.page.mouse.click(b.x + b.width / 2, b.y + b.height / 2, { button: "right" });
      await n.see("复制会话 ID");
    },
  },
  {
    name: "pairing-cards",
    title: "两台设备请求配对：一台已验证，一台还在等对方验证",
    cleanup,
    // The web side makes the requests, which the native side finds waiting.
    web: async (w, { hub }) => {
      await pairing(hub, { title: "Pixel 8", proven: true });
      await pairing(hub, { title: "Trizano 桌面端", proven: false });
      await w.home();
      await w.see("「Pixel 8」请求登录");
    },
    native: async (n) => {
      await n.home();
      await n.see("「Pixel 8」请求登录");
    },
  },
  {
    name: "enrollment-node",
    title: "节点请求接入：已验证，验证码填到一半",
    cleanup,
    web: async (w, { hub }) => {
      await enrollment(hub, { title: "build-box", metadata: BUILD_BOX, proven: true });
      await w.home();
      await w.page.getByLabel("节点 6 位验证码").fill("2468");
    },
    native: async (n) => {
      await n.home();
      await n.click("节点 6 位验证码");
      await n.type("2468");
    },
  },
  {
    name: "enrollment-entry",
    title: "另一个入口请求加入",
    cleanup,
    // The hub lists an enrollment once its key is proven, so none waits for the proof,
    // and it takes ten of them from an address in a while: so one enrollment here, and a
    // hub up.sh starts anew for each run of the enrollment scenes.
    web: async (w, { hub }) => {
      await enrollment(hub, { title: "备用入口", metadata: { hostname: "backup", os: "linux", arch: "arm64" }, role: "ENROLLMENT_ROLE_ENTRY", proven: true });
      await w.home();
      await w.see("「备用入口」请求作为入口加入");
    },
    native: async (n) => {
      await n.home();
      await n.see("「备用入口」请求作为入口加入");
    },
  },
  {
    name: "fallback-banner",
    title: "入口连不上十秒后：提示改用名册里的其他入口（名册有四个别的入口，只列三个）",
    web: async (w, { hub }) => {
      const p = await outage(w, hub);
      await w.page.goto(`${p.url}/`);
      // Narrow, the list is behind a button: the stream has said hello after a moment.
      await w.page.waitForTimeout(3000);
      p.cut();
      await w.see("当前入口暂时连不上");
    },
    native: async (n, o) => {
      const p = await outage(n, o.hub);
      await n.page.goto(`${p.url}/native/`);
      await n.page.waitForFunction(() => typeof trizanoAutomation === "function", null, { timeout: 15_000 });
      await arrived(n, o);
      p.cut();
      // The banner comes ten seconds after the stream is seen to be down.
      await n.page.waitForTimeout(10_000);
      await n.see(/^当前入口暂时连不上/);
    },
  },
  // The session page's header and what it opens (C4), over the pinned
  // session of demo-docs. A scene shows what it opens and leaves it be.
  {
    name: "title-menu",
    title: "会话标题菜单",
    web: (w) => titleMenu(w),
    native: (n) => titleMenuNative(n),
  },
  {
    name: "split-menu",
    title: "标题菜单：与另一会话分屏对比（窄屏没有这一项）",
    web: async (w, { wide }) => {
      await titleMenu(w);
      if (!wide) return;
      // Opened by the keys, the submenu stays as the pointer leaves for the shot.
      await w.page.getByRole("menuitem", { name: "与另一会话分屏对比" }).hover();
      await w.page.keyboard.press("ArrowRight");
      await w.page.getByRole("menuitem", { name: /通知用的会话/ }).waitFor();
    },
    native: async (n, { wide }) => {
      await titleMenuNative(n);
      if (wide) await n.click("与另一会话分屏对比");
    },
  },
  {
    name: "rename",
    title: "标题菜单：重命名，标题变成输入框",
    web: async (w) => {
      await titleMenu(w);
      await w.click("重命名");
      await w.page.getByRole("textbox", { name: "会话标题" }).waitFor();
    },
    native: async (n) => {
      await titleMenuNative(n);
      await n.click("重命名");
      await n.see("会话标题");
    },
  },
  {
    name: "delete",
    title: "标题菜单：删除会话，确认框",
    web: async (w) => {
      await titleMenu(w);
      await w.click("删除会话");
      await w.see("对话记录会一起删除，无法恢复。");
    },
    native: async (n) => {
      await titleMenuNative(n);
      await n.click("删除会话");
      await n.see("对话记录会一起删除，无法恢复。");
    },
  },
  {
    name: "handoff",
    title: "标题菜单：交接上下文对话框",
    web: async (w) => {
      await titleMenu(w);
      await w.click("交接上下文…");
      await w.see("上下文交接（Context Handoff）");
    },
    native: async (n) => {
      await titleMenuNative(n);
      await n.click("交接上下文…");
      await n.see("上下文交接（Context Handoff）");
    },
  },
  {
    name: "open-in",
    title: "打开方式与项目脚本菜单（窄屏没有这个按钮）",
    web: async (w, { wide }) => {
      await w.open("置顶的会话");
      if (wide) await w.page.getByRole("button", { name: "打开方式与项目脚本" }).click();
    },
    native: async (n, { wide }) => {
      await n.open("置顶的会话");
      if (wide) await n.click("打开方式与项目脚本");
    },
  },
  {
    name: "scripts",
    title: "添加项目脚本对话框（窄屏没有入口）",
    web: async (w, { wide }) => {
      await w.open("置顶的会话");
      if (!wide) return;
      await w.page.getByRole("button", { name: "打开方式与项目脚本" }).click();
      await w.click("添加项目脚本");
      await w.see("添加脚本");
    },
    native: async (n, { wide }) => {
      await n.open("置顶的会话");
      if (!wide) return;
      await n.click("打开方式与项目脚本");
      await n.click("添加项目脚本");
      await n.see("名称");
    },
  },
  {
    name: "context",
    title: "命令面板“显示上下文”：输入框上方的上下文浮层",
    web: (w) => contextPopover(w),
    native: (n) => contextPopoverNative(n),
  },
  {
    name: "branch",
    title: "上下文浮层：分支菜单",
    web: async (w) => {
      await contextPopover(w);
      await w.page.getByRole("button", { name: /^main/ }).click();
      await w.see("新建分支…");
    },
    native: async (n) => {
      await contextPopoverNative(n);
      await n.click("分支");
      await n.see("新建分支…");
    },
  },
  {
    name: "import",
    title: "发现并导入本机 CLI 会话对话框",
    // A phone's header buttons have no words to find them by.
    wideOnly: true,
    // From the new session page, in the first workspace of the machine.
    web: async (w) => {
      await w.home();
      await w.click("导入本机会话");
      await w.see(/共发现 [1-9]/);
    },
    native: async (n) => {
      await n.home();
      await n.click("导入本机会话");
      await n.see(/共发现 [1-9]/);
    },
  },

  // The settings over the page: both open them at a section by the URL, the
  // web's ?settings= over Home, which the native router reads the same.
  { name: "settings-general", title: "设置：通用页（有意不同：原生收起了一部分设置，只看原生一侧）", ...settingsScene("general") },
  { name: "settings-appearance", title: "设置：外观页，配色预设与自定义配色（有意不同：原生收起了一部分设置，只看原生一侧）", ...settingsScene("appearance") },
  {
    name: "settings-accent",
    title: "设置：外观页，选了自定义强调色（有意不同：原生收起了一部分设置，只看原生一侧）",
    web: async (w, size) => {
      await settingsScene("appearance").web(w, size);
      await w.page.getByRole("button", { name: "系统强调色：翠绿" }).click();
      await w.still();
    },
    native: async (n, size) => {
      await settingsScene("appearance").native(n, size);
      await n.click("展开自定义颜色");
      // A phone's page is shorter than the presets and the colors under them.
      if (!size.wide) {
        const { width, height } = n.page.viewportSize();
        await n.page.mouse.move(width / 2, height / 2);
        await n.page.mouse.wheel(0, 400);
        await n.still();
      }
      await n.click("系统强调色：翠绿");
      await n.still();
    },
  },
  { name: "settings-chat", title: "设置：聊天页，机器的自动命名（有意不同：原生按机器折叠，只看原生一侧）", ...settingsScene("chat") },
  { name: "settings-keys", title: "设置：快捷键页", ...settingsScene("keybindings") },
  { name: "settings-ide", title: "设置：IDE 页（有意不同：原生每节折成一行，只看原生一侧）", ...settingsScene("ide") },
  { name: "settings-editor", title: "设置：编辑器页，机器的 SSH 主机（有意不同：原生按机器折叠，只看原生一侧）", ...settingsScene("editor") },
  {
    name: "settings-search",
    title: "设置：搜索“字号”，结果按页分组（窄屏没有导航，只有页面选择）（有意不同：原生收起了一部分设置，只看原生一侧）",
    web: async (w, size) => {
      await settingsScene("general").web(w, size);
      if (!size.wide) return;
      await w.page.getByLabel("搜索设置").click();
      await w.type("字号");
    },
    native: async (n, size) => {
      await settingsScene("general").native(n, size);
      if (!size.wide) return;
      await n.click("搜索设置");
      await n.type("字号");
    },
  },
  {
    name: "settings-nomatch",
    title: "设置：搜索找不到的字（有意不同：原生收起了一部分设置，只看原生一侧）",
    web: async (w, size) => {
      await settingsScene("general").web(w, size);
      if (!size.wide) return;
      await w.page.getByLabel("搜索设置").click();
      await w.type("没有这一项");
    },
    native: async (n, size) => {
      await settingsScene("general").native(n, size);
      if (!size.wide) return;
      await n.click("搜索设置");
      await n.type("没有这一项");
    },
  },
  { name: "settings-machines", title: "设置：机器页（有意不同：原生按机器折叠，只看原生一侧）", ...settingsScene("machines") },
  {
    name: "settings-add-machine",
    title: "设置：添加机器，节点主动接入的一键命令",
    web: async (w, size) => {
      await settingsScene("machines").web(w, size);
      await w.page.getByRole("button", { name: "添加机器" }).click();
      await w.see("节点主动接入");
      await w.still();
    },
    native: async (n, size) => {
      await settingsScene("machines").native(n, size);
      await n.click("添加机器");
      await n.see("节点主动接入");
      await n.still();
    },
  },
  { name: "settings-devices", title: "设置：设备与登录页", ...settingsScene("devices") },
  {
    name: "settings-entry",
    title: "设置：添加入口的步骤",
    web: async (w, size) => {
      await settingsScene("devices").web(w, size);
      await w.page.getByRole("button", { name: "添加入口" }).click();
      await w.see("在另一台机器（比如 VPS）上再部署一个入口，作为备用。");
      await w.still();
    },
    native: async (n, size) => {
      await settingsScene("devices").native(n, size);
      await n.click("添加入口");
      await n.see("在另一台机器（比如 VPS）上再部署一个入口，作为备用。");
      await n.still();
    },
  },
  {
    name: "settings-add-ssh",
    title: "设置：添加机器，通过 SSH 连接",
    web: async (w, size) => {
      await settingsScene("machines").web(w, size);
      await w.page.getByRole("button", { name: "添加机器" }).click();
      await w.click("通过 SSH 连接");
      await w.see("WSL 分发（可选）");
      await w.still();
    },
    native: async (n, size) => {
      await settingsScene("machines").native(n, size);
      await n.click("添加机器");
      await n.click("通过 SSH 连接");
      await n.see("WSL 分发（可选）");
      await n.still();
    },
  },
  { name: "settings-agents", title: "设置：智能体页，探测结果、进程合用与自定义 ACP 智能体（有意不同：原生按机器折叠，只看原生一侧）", ...settingsScene("agents") },
  {
    name: "settings-agent-advanced",
    title: "设置：智能体页，展开第一个智能体的“高级”（有意不同：原生按机器折叠，只看原生一侧）",
    web: async (w, size) => {
      await settingsScene("agents").web(w, size);
      await w.page.getByRole("button", { name: "高级" }).first().click();
      await w.see("可执行文件");
      await w.still();
    },
    native: async (n, size) => {
      await settingsScene("agents").native(n, size);
      await n.click("高级");
      await n.see("可执行文件");
      await n.still();
    },
  },
  { name: "settings-workspaces", title: "设置：工作区页（有意不同：原生按机器折叠，只看原生一侧）", ...settingsScene("workspaces") },
  { name: "settings-archived", title: "设置：归档页", ...settingsScene("archived") },
  {
    name: "search",
    title: "长会话里按 Ctrl+F 搜索",
    web: async (w) => {
      await w.open("长会话：多轮对话");
      await w.page.keyboard.press("Control+f");
      await w.page.getByPlaceholder("在当前会话中查找…").waitFor();
      await w.page.waitForTimeout(300);
      await w.type("轮");
      await w.page.waitForTimeout(800);
    },
    native: async (n) => {
      await n.open("长会话：多轮对话");
      await n.page.keyboard.press("Control+f");
      await n.see("在当前会话中查找");
      await n.page.waitForTimeout(300);
      await n.type("轮");
      await n.page.waitForTimeout(800);
    },
  },
  {
    name: "minimap",
    title: "长会话左侧的轮次导航（窄屏没有）",
    web: (w) => w.open("长会话：多轮对话"),
    native: (n) => n.open("长会话：多轮对话"),
  },
  {
    name: "subagent-overlay",
    title: "点子智能体卡片打开浮层",
    web: async (w) => {
      await w.open("子智能体");
      await w.click("已工作");
      await w.click("Explore the session store");
      await w.page.getByRole("button", { name: "关闭子代理详情" }).waitFor();
    },
    native: async (n) => {
      await n.open("子智能体");
      await n.click(/^已工作/);
      await n.click("Explore the session store");
      await n.see("关闭子代理详情");
    },
  },
  {
    name: "edit-mode",
    title: "编辑一条消息，输入框进入编辑模式",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.getByRole("button", { name: "编辑", exact: true }).first().click();
      await w.see(/正在编辑第 1 轮的消息/);
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click("编辑");
      await n.see("正在编辑第 1 轮的消息");
    },
  },
  {
    name: "edit-confirm",
    title: "编辑改过文件的消息后发送，确认回退文件",
    web: async (w) => {
      await w.open("改文件");
      await w.page.getByRole("button", { name: "编辑", exact: true }).first().click();
      await w.page.getByRole("button", { name: "发送", exact: true }).click();
      await w.page.getByRole("alertdialog").waitFor();
    },
    native: async (n) => {
      await n.open("改文件");
      await n.click("编辑");
      await n.click("发送");
      await n.see(/^重发并回退文件|^确认重新发送|^撤回这条消息/);
    },
  },
  ...[
    ["quote-menu", "划选回复里的文字，出现划词菜单"],
    ["quote-card", "点批注并加入对话，写批注的卡片"],
    ["quote-dock", "加入对话后，输入框上方的引用"],
  ].map(([name, title], i) => ({
    name,
    title,
    web: async (w) => {
      await w.open("长会话：多轮对话");
      const b = await w.page.getByText("echo: 第八轮：最后总结一下前面说的内容。").filter({ visible: true }).last().boundingBox();
      await drag(w.page, b);
      await w.see("批注并加入对话");
      if (i > 0) await w.click("批注并加入对话");
      if (i > 1) await w.page.getByRole("button", { name: "加入对话", exact: true }).click();
    },
    native: async (n) => {
      await n.open("长会话：多轮对话");
      const { bounds } = await n.see("echo: 第八轮：最后总结一下前面说的内容。");
      await drag(n.page, bounds);
      await n.see("批注并加入对话");
      if (i > 0) await n.click("批注并加入对话");
      if (i > 1) await n.click("加入对话");
      if (i > 1) await n.see("移除引用 #1");
    },
  })),
  // The page of a new session.
  {
    name: "new-session",
    title: "新会话页",
    web: async (w) => {
      await w.home();
      await w.see("最近会话");
    },
    native: async (n) => {
      await n.home();
      await n.see("最近会话");
    },
  },
  {
    name: "new-session-typed",
    title: "新会话页，写了一段话",
    web: async (w) => {
      await w.home();
      await w.page.locator("[contenteditable=true]").click();
      await w.type("给登录页加一个忘记密码的链接");
    },
    native: async (n) => {
      await n.home();
      // The input takes text once the machine's state has come.
      await n.see("最近会话");
      await n.click("消息");
      await n.type("给登录页加一个忘记密码的链接");
    },
  },
  {
    name: "new-session-machine",
    title: "新会话页，打开机器菜单",
    web: async (w) => {
      await w.home();
      await w.page.getByRole("button", { name: "选择机器" }).click();
      await w.page.getByRole("menuitemradio").first().waitFor();
    },
    native: async (n) => {
      await n.home();
      // The machine's state has come once the sessions show.
      await n.see("最近会话");
      await n.click("选择机器");
      await n.still();
    },
  },
  {
    name: "new-session-workspace",
    title: "新会话页，打开工作区菜单",
    web: async (w) => {
      await w.home();
      await w.page.getByRole("button", { name: "选择工作区" }).click();
      await w.see("demo-docs");
    },
    native: async (n) => {
      await n.home();
      // The machine's state has come once the sessions show.
      await n.see("最近会话");
      await n.click("选择工作区");
      await n.still();
    },
  },
  {
    name: "new-session-model",
    title: "新会话页，打开模型选择器",
    web: async (w) => {
      await w.home();
      await w.page.getByRole("button", { name: /^模型：/ }).click();
      await w.page.getByRole("combobox", { name: "搜索模型" }).waitFor();
    },
    native: async (n) => {
      await n.home();
      await n.see("最近会话");
      await n.click(/^模型：/);
      await n.see("搜索模型");
    },
  },
  {
    name: "new-session-worktree",
    title: "新会话页，指定了要新建的 Worktree",
    web: async (w, o) => {
      await w.page.goto(`${o.hub}/?${newSessionQuery(o)}`);
      // The machine's state has come once the input takes text.
      await w.see("最近会话");
      await w.see("将在 Worktree 中新建：");
    },
    native: async (n, o) => {
      await n.home();
      await n.page.evaluate((r) => (location.href = r), `${o.hub}/native/#/?${newSessionQuery(o)}`);
      await n.see("最近会话");
      await n.see("取消指定 Worktree");
      await n.still();
    },
  },
  // The discussion room: the setup on the new session page, the dialogs it
  // opens, the room's own timeline and its tree.
  ...[
    { name: "discussion-setup", title: "新会话页，选了讨论室：设置" },
    {
      name: "discussion-mode-menu",
      title: "讨论室设置：一个模式的菜单",
      then: async (d, web) => {
        // The web's ⋯ is named by its aria-label alone.
        if (web) await d.page.getByRole("button", { name: "圆桌会诊 更多操作" }).click();
        else await d.click("圆桌会诊 更多操作");
        await d.see("自定义此模式");
      },
    },
    {
      name: "discussion-mode-create",
      title: "讨论室设置：新建模式的对话框（让智能体写）",
      then: async (d, _web, o) => {
        await scrollDown(d, o);
        await d.click("新建自定义模式");
        await d.see("讨论流程描述");
      },
    },
    {
      name: "discussion-mode-create-manual",
      title: "讨论室设置：新建模式的对话框（从模板创建）",
      then: async (d, _web, o) => {
        await scrollDown(d, o);
        await d.click("新建自定义模式");
        await d.click("手动从模板创建");
        await d.see("模式名称");
      },
    },
    {
      name: "discussion-oxford",
      title: "讨论室设置：选了正反辩论，流程预览出来了",
      then: async (d) => {
        await d.click("正反辩论");
        await d.see(/个阶段/);
      },
    },
    {
      name: "discussion-setup-bottom",
      title: "讨论室设置：滚到底，参与者与流程预览",
      then: async (d) => {
        await d.page.mouse.move(d.page.viewportSize().width > 600 ? 700 : 195, 400);
        for (let i = 0; i < 3; i++) await d.page.mouse.wheel(0, 1500);
        await d.see("添加参与者");
      },
    },
    {
      name: "discussion-preview-graph",
      title: "讨论室设置：流程预览的大图",
      then: async (d) => {
        await d.page.mouse.move(d.page.viewportSize().width > 600 ? 700 : 195, 400);
        for (let i = 0; i < 3; i++) await d.page.mouse.wheel(0, 1500);
        await d.see("查看流程图");
        await d.click("查看流程图");
        await d.see("流程预览（示意）");
      },
    },
  ].map((e) => ({
    name: e.name,
    title: e.title,
    web: async (w, o) => {
      await w.home();
      await w.click("讨论室");
      await w.see("多智能体讨论室");
      await w.see(/个阶段/);
      await e.then?.(w, true, o);
      await w.still();
    },
    native: async (n, o) => {
      await n.home();
      await n.see("最近会话");
      await n.click("讨论室");
      await n.see("多智能体讨论室");
      await n.see(/个阶段/);
      await e.then?.(n, false, o);
      await n.still();
    },
  })),
  {
    name: "discussion-room",
    title: "讨论室会话：时间线、头部的模式和输入框的立即总结",
    web: async (w) => {
      await w.open("要不要换原生列表");
      await w.see("立即总结");
      await w.still();
    },
    native: async (n) => {
      await n.open("要不要换原生列表");
      await n.see("立即总结");
      await n.still();
    },
  },
  {
    name: "discussion-room-graph",
    title: "讨论室会话：讨论树的大图",
    web: async (w) => {
      await w.open("要不要换原生列表");
      await w.click("查看讨论树");
      await w.see("个阶段");
      await w.still();
    },
    native: async (n) => {
      await n.open("要不要换原生列表");
      // The card is up the timeline, which the wheel brings into sight.
      for (let i = 0; i < 30; i++) {
        const { nodes } = await n.ask("tree");
        if (nodes.some((x) => x.label === "查看讨论树" && !x.states?.includes("offscreen"))) break;
        await n.page.mouse.move(n.page.viewportSize().width > 600 ? 700 : 195, 400);
        await n.page.mouse.wheel(0, -400);
        await n.still();
      }
      await n.click("查看讨论树");
      await n.see("讨论树画布");
      await n.still();
    },
  },
  ...editorScenes,
  ...filesScenes,
  ...browserScenes,
  // Around the composer: the model picker, the permission mode.
  {
    name: "composer-model",
    title: "打开模型选择器",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.getByRole("button", { name: /^模型：/ }).click();
      await w.page.getByRole("combobox", { name: "搜索模型" }).waitFor();
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click(/^模型：/);
      await n.see("搜索模型");
    },
  },
  {
    name: "composer-model-search",
    title: "模型选择器里搜索 haiku",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.getByRole("button", { name: /^模型：/ }).click();
      await w.page.getByRole("combobox", { name: "搜索模型" }).fill("haiku");
      await w.see("Haiku 4.5");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click(/^模型：/);
      await n.see("搜索模型");
      await n.type("haiku");
      await n.see("Haiku 4.5");
    },
  },
  {
    name: "composer-model-codex",
    title: "Codex 会话的模型选择器",
    web: async (w) => {
      await w.open("Codex 会话");
      await w.page.getByRole("button", { name: /^模型：/ }).click();
      await w.page.getByRole("combobox", { name: "搜索模型" }).waitFor();
    },
    native: async (n) => {
      await n.open("Codex 会话");
      await n.click(/^模型：/);
      await n.see("搜索模型");
    },
  },
  {
    name: "composer-mode",
    title: "打开权限模式",
    web: async (w) => {
      await w.open("置顶的会话");
      await w.page.getByRole("button", { name: /^权限：/ }).click();
      await w.see("权限");
    },
    native: async (n) => {
      await n.open("置顶的会话");
      await n.click(/^权限：/);
      await n.see("权限");
    },
  },
  {
    name: "terminal-pane",
    title: "打开终端窗格（种好的两个终端，第二个在前）",
    web: (w) => terminalPane(w),
    native: (n) => terminalPane(n, true),
  },
  {
    name: "terminal-menu",
    title: "终端窗格的“更多终端操作”菜单",
    web: async (w) => {
      await terminalPane(w);
      await w.page.getByRole("button", { name: "更多终端操作" }).click();
      await w.see("关闭其他终端");
    },
    native: async (n) => {
      await terminalPane(n, true);
      await n.click("更多终端操作");
      await n.see("关闭其他终端");
    },
  },
  {
    name: "terminal-find",
    title: "终端里查找 abc（从“更多终端操作”打开）",
    web: async (w) => {
      await terminalPane(w);
      await w.page.getByRole("button", { name: "更多终端操作" }).click();
      await w.click("在终端中查找…");
      await w.page.getByRole("textbox", { name: "在终端中查找" }).waitFor();
      await w.page.keyboard.type("abc");
      await w.page.waitForTimeout(800);
    },
    native: async (n) => {
      await terminalPane(n, true);
      await n.click("更多终端操作");
      await n.click("在终端中查找…");
      await n.see("在终端中查找");
      await n.page.keyboard.type("abc");
      await n.still();
    },
  },
  {
    name: "terminal-page",
    title: "终端页（种好的第一个终端）",
    web: async (w) => {
      await w.terminal(0);
      await w.page.getByRole("button", { name: "关闭终端" }).waitFor();
      await w.page.waitForTimeout(1500);
    },
    native: async (n) => {
      await n.terminal(0);
      await n.see("关闭终端");
      // The screen opens once its fonts loaded, then attaches.
      await n.page.waitForTimeout(3000);
    },
  },
  {
    name: "settings-notify",
    title: "设置：通知渠道页（渠道和插件是假的）",
    web: async (w, size) => {
      await notifyMocks(w.page);
      await settingsScene("notify").web(w, size);
      await w.see("构建通知");
    },
    native: async (n, size) => {
      await notifyMocks(n.page);
      await settingsScene("notify").native(n, size);
      await n.see("构建通知");
    },
  },
  {
    name: "settings-notify-dialog",
    title: "设置：添加 Webhook 渠道的表单",
    web: async (w, size) => {
      await notifyMocks(w.page);
      await settingsScene("notify").web(w, size);
      await w.page.getByRole("button", { name: "添加渠道" }).click();
      await w.page.getByRole("dialog").getByRole("button", { name: /Webhook/ }).click();
      await w.see("添加 Webhook");
      await w.still();
    },
    native: async (n, size) => {
      await notifyMocks(n.page);
      await settingsScene("notify").native(n, size);
      await n.click("添加渠道");
      await n.click("选择插件 Webhook");
      await n.see("添加 Webhook");
      await n.still();
    },
  },
  { name: "settings-about", title: "设置：关于页（开发构建的 Hub 不自己升级；有意不同：原生没有按机器的版本一节）", ...settingsScene("about") },
  {
    name: "settings-about-update",
    title: "设置：关于页，Hub 有新版（更新状态是假的）",
    web: async (w, size) => {
      await updateMock(w.page);
      await settingsScene("about").web(w, size);
      await w.see("升级 Hub");
    },
    native: async (n, size) => {
      await updateMock(n.page);
      await settingsScene("about").native(n, size);
      await n.see("升级 Hub");
    },
  },
  // The Git pane over the session that edited notes.md in demo-app, opened
  // with its shortcut.
  ...[
    { name: "git", title: "Git 窗格：变更（快捷键）" },
    { name: "git-max", title: "Git 窗格最大化：变更和文件树", keys: ["Control+Alt+E"] },
    { name: "git-worktrees", title: "Git 窗格：Worktrees", tab: "Worktrees", see: "共 1 个 Worktree" },
    // The web's commit row is "init"'s, whose subject the sessions' chips
    // squeeze out; the native one is a button named by it.
    { name: "git-graph", title: "Git 窗格：提交图", tab: "提交图", see: "main", nativeSee: "init" },
  ].map((g) => ({
    name: g.name,
    title: g.title,
    web: async (w) => {
      await w.open("改文件");
      await w.page.keyboard.press("Control+Shift+G");
      for (const k of g.keys ?? []) await w.page.keyboard.press(k);
      await w.page.getByRole("button", { name: "折叠 notes.md" }).first().waitFor();
      if (g.tab) {
        await w.page.getByRole("tab", { name: g.tab }).click();
        await w.see(g.see);
      }
      await w.still();
    },
    native: async (n) => {
      await n.open("改文件");
      await n.page.keyboard.press("Control+Shift+G");
      for (const k of g.keys ?? []) await n.page.keyboard.press(k);
      await n.see("折叠 notes.md");
      if (g.tab) {
        await n.click(g.tab);
        await n.see(g.nativeSee ?? g.see);
      }
      await n.still();
    },
  })),
  {
    name: "git-staged",
    title: "Git 窗格：已暂存，没有改动",
    web: async (w) => {
      await w.open("改文件");
      await w.page.keyboard.press("Control+Shift+G");
      await w.page.getByRole("combobox", { name: "差异范围" }).click();
      await w.page.getByRole("option", { name: "已暂存" }).click();
      await w.see("没有已暂存的改动");
      await w.still();
    },
    native: async (n) => {
      await n.open("改文件");
      await n.page.keyboard.press("Control+Shift+G");
      await n.click("差异范围");
      await n.click("已暂存");
      await n.see("没有已暂存的改动");
      await n.still();
    },
  },
  {
    name: "git-dock",
    title: "输入框上方的待审阅栏，展开文件",
    web: async (w) => {
      await w.open("改文件");
      await w.click(/个文件待审阅/);
      await w.page.getByRole("list", { name: "待审阅文件" }).waitFor();
      await w.still();
    },
    native: async (n) => {
      await n.open("改文件");
      await n.click(/个文件待审阅/);
      await n.see("待审阅文件");
      await n.still();
    },
  },

  // The IDE window (docs/ide.md §16): the welcome page, a project with a file
  // open, its views, the menu bar, and the status bar's language picker. Wide
  // alone: phones have no IDE window.
  ...[
    { name: "ide-welcome", title: "IDE：欢迎页" },
    { name: "ide-project", title: "IDE：打开项目后的整体布局", project: "?file=src/main.go" },
    { name: "ide-scm", title: "IDE：源代码管理视图", project: "?file=src/main.go", then: (d, press) => press("源代码管理") },
    {
      name: "ide-search",
      title: "IDE：搜索视图",
      project: "?file=src/main.go",
      then: async (d, press) => {
        await press("搜索");
        await d.page.keyboard.type("greeting");
        await d.see(/个文件中找到/);
      },
    },
    { name: "ide-menu", title: "IDE：菜单栏展开", project: "?file=src/main.go", then: (d) => d.click("查看") },
    { name: "ide-language", title: "IDE：状态栏的语言选择器", project: "?file=src/main.go", then: (d, press) => press("切换语言模式") },
  ].map((e) => ({
    name: e.name,
    title: e.title,
    wideOnly: true,
    web: async (w, o) => {
      await w.home();
      await w.page.evaluate((r) => (location.href = r), ideRoute(o, e.project, false));
      await w.see(e.project ? "资源管理器" : "最近的项目");
      await w.still();
      // The web's icon buttons have names, not words.
      await e.then?.(w, (name) => w.page.getByRole("button", { name, exact: true }).first().click());
      await w.still();
    },
    native: async (n, o) => {
      await n.home();
      await n.page.evaluate((r) => (location.hash = r), ideRoute(o, e.project, true));
      await n.see(e.project ? "资源管理器" : "最近的项目");
      await n.still();
      await e.then?.(n, (name) => n.click(name));
      await n.still();
    },
  })),
];

// notifyMocks gives the entry, as far as the page can tell, three channels
// (a Telegram bot not bound, a WeChat bot bound whose window has five hours
// left by the page's clock, a webhook turned off) and the plugins of each,
// with one to download and one added by path.
async function notifyMocks(page) {
  const expire = (await page.evaluate(() => Date.now())) + 5 * 3600_000;
  const kinds = { NOTICE_KIND_INPUT: 1, NOTICE_KIND_COMPLETED: 2, NOTICE_KIND_FAILED: 3 };
  const states = { NOTIFY_CHANNEL_STATE_STOPPED: 1, NOTIFY_CHANNEL_STATE_READY: 3 };
  const types = { NOTIFY_FIELD_TYPE_STRING: 1, NOTIFY_FIELD_TYPE_SECRET: 2, NOTIFY_FIELD_TYPE_SELECT: 3, NOTIFY_FIELD_TYPE_TEXT: 4 };
  const channels = [
    { name: "notifyChannels/c1", title: "Telegram", enabled: true, events: ["NOTICE_KIND_INPUT", "NOTICE_KIND_FAILED"], inputDelaySeconds: 10, allowInbound: true,
      status: { state: "NOTIFY_CHANNEL_STATE_READY" }, bot: "@trizano_bot", plugin: "telegram", secretsSet: ["token"] },
    { name: "notifyChannels/c2", title: "微信", enabled: true, events: Object.keys(kinds), inputDelaySeconds: 10, allowInbound: true,
      binding: { userId: "wx-1", displayName: "我" }, plugin: "weixin",
      status: { state: "NOTIFY_CHANNEL_STATE_READY", window: { expireTime: new Date(expire).toISOString(), sent: 3, limit: 10 } } },
    { name: "notifyChannels/c3", title: "构建通知", events: ["NOTICE_KIND_COMPLETED", "NOTICE_KIND_FAILED"], inputDelaySeconds: 10,
      status: { state: "NOTIFY_CHANNEL_STATE_STOPPED" }, plugin: "webhook", values: { url: "https://hooks.example.com/build", method: "POST" } },
  ];
  const channel = (c) =>
    pb([[1, c.name], [2, c.title], [3, c.enabled], [4, c.events.map((k) => kinds[k])], [5, c.inputDelaySeconds], [6, c.allowInbound],
      [20, c.binding && pb([[2, c.binding.userId], [3, c.binding.displayName]])],
      [21, pb([[1, states[c.status.state]], [8, c.status.window && pb([[1, pb([[1, Math.floor(expire / 1000)]])], [2, 3], [3, 10]])]])],
      [22, c.bot], [23, c.plugin], [24, Object.entries(c.values ?? {}).map(([k, v]) => pb([[1, k], [2, v]]))], [25, c.secretsSet]]);
  const plugins = [
    { name: "telegram", title: "Telegram", description: "1. 在 Telegram 里找 **@BotFather** 新建机器人\n2. 把它给的 token 填在下面", official: true, installed: true, version: "0.13.0",
      capabilities: { receive: true, edit: true },
      fields: [
        { key: "token", label: "Bot Token", type: "NOTIFY_FIELD_TYPE_SECRET", placeholder: "123456:ABC…", required: true },
        { key: "proxy", label: "代理", type: "NOTIFY_FIELD_TYPE_STRING", placeholder: "socks5://127.0.0.1:1080", help: "连不上 Telegram 时经它转发。", advanced: true },
      ] },
    { name: "weixin", title: "微信", official: true, installed: true, version: "0.13.0", capabilities: { receive: true, bindQr: true, window: true } },
    { name: "webhook", title: "Webhook", official: true, installed: true, version: "0.13.0",
      fields: [
        { key: "url", label: "地址", type: "NOTIFY_FIELD_TYPE_STRING", placeholder: "https://example.com/hook", required: true },
        { key: "method", label: "方法", type: "NOTIFY_FIELD_TYPE_SELECT", defaultValue: "POST", options: [{ value: "POST" }, { value: "GET", label: "GET（参数在网址里）" }] },
        { key: "body", label: "消息体模板", type: "NOTIFY_FIELD_TYPE_TEXT", showIfKey: "method", showIfValues: ["POST"], help: "{{title}} 和 {{body}} 会被替换。" },
        { key: "secret", label: "签名密钥", type: "NOTIFY_FIELD_TYPE_SECRET", advanced: true },
      ] },
    { name: "lark", title: "飞书", description: "飞书自建应用机器人，可在群里按按钮批准。", official: true },
    { name: "ntfy", title: "ntfy", installed: true, version: "1.2.0", path: "/usr/local/bin/trizano-notify-ntfy",
      fields: [{ key: "topic", label: "主题", type: "NOTIFY_FIELD_TYPE_STRING", required: true }] },
  ];
  const plugin = (p) =>
    pb([[1, p.name], [2, p.title], [3, p.description], [4, p.official], [5, p.installed], [6, p.path], [7, p.version],
      [8, (p.fields ?? []).map((f) =>
        pb([[1, f.key], [2, f.label], [3, types[f.type]], [4, f.placeholder], [5, f.help], [6, (f.options ?? []).map((o) => pb([[1, o.value], [2, o.label]]))],
          [7, f.defaultValue], [8, f.required], [9, f.advanced], [10, f.showIfKey], [11, f.showIfValues]]))],
      [9, p.capabilities && pb([[1, p.capabilities.receive], [2, p.capabilities.edit], [3, p.capabilities.bindQr], [4, p.capabilities.window]])]]);
  await mock(page, "NotifyService/ListChannels", { channels }, pb([[1, channels.map(channel)]]));
  await mock(page, "NotifyService/ListPlugins", { plugins }, pb([[1, plugins.map(plugin)]]));
}

// updateMock has the hub, as far as the page can tell, run 0.13.0 with 0.14.0
// out, checked an hour before the page's clock.
async function updateMock(page) {
  const checked = (await page.evaluate(() => Date.now())) - 3600_000;
  const u = { currentVersion: "0.13.0", availableVersion: "0.14.0", notes: "## 新功能\n\n- 原生界面\n- 设置里的设备、通知渠道和关于页",
    releaseUrl: "https://github.com/1molchuan/Trizano/releases/tag/v0.14.0", checkedAt: String(checked) };
  await mock(page, "HubService/GetHubUpdate", { update: u }, pb([[1, pb([[1, u.currentVersion], [2, u.availableVersion], [3, u.notes], [4, u.releaseUrl], [5, checked]])]]));
}

const BUILD_BOX = { hostname: "build-box", user: "ci", os: "linux", arch: "amd64" };

// outage puts the page behind a proxy of the hub, which the scene cuts, and
// gives it a roster of five entries, the first of them the page's own.
async function outage(d, hub) {
  const p = await proxy(hub);
  d.page.context().on("close", p.close);
  // The banner waits ten seconds of the page's clock, which shoot.mjs fixes: let it run on from where it stands.
  await d.page.clock.setSystemTime(await d.page.evaluate(() => Date.now()));
  await entries(d.page, [
    { name: "entries/a", title: "本机", origin: p.url },
    { name: "entries/b", title: "备用入口", origin: "https://backup.example.net" },
    { name: "entries/c", title: "VPS", origin: "https://vps.example.net:8443" },
    { name: "entries/d", title: "家里电脑", origin: "https://home.example.net" },
    { name: "entries/e", title: "第四个入口", origin: "https://spare.example.net" },
  ]);
  return p;
}

// titleMenu opens the title's menu of the pinned session.
async function titleMenu(w) {
  await w.open("置顶的会话");
  await w.page.getByRole("button", { name: "置顶的会话 的操作" }).click();
  await w.see("会话内搜索");
}

async function titleMenuNative(n) {
  await n.open("置顶的会话");
  await n.click("置顶的会话 的操作");
  await n.see("会话内搜索");
}

// contextPopover opens the pinned session's context by the palette.
async function contextPopover(w) {
  await w.open("置顶的会话");
  await w.page.keyboard.press("Control+k");
  await w.page.getByRole("combobox").waitFor();
  await w.type("上下文");
  await w.page.keyboard.press("Enter");
  await w.see("环境");
}

async function contextPopoverNative(n) {
  await n.open("置顶的会话");
  await n.see("置顶的会话 的操作");
  await n.page.keyboard.press("Control+k");
  await n.see("搜索会话、操作和设置");
  await n.type("上下文");
  await n.see("显示上下文");
  await n.page.keyboard.press("Enter");
  await n.see("环境");
}

// settingsScene opens the settings at a section over Home.
function settingsScene(section) {
  return {
    web: async (w) => {
      await w.home();
      await w.page.evaluate((s) => (location.href = `/?settings=${s}`), section);
      await w.see("恢复设备默认设置");
      await w.still();
    },
    native: async (n) => {
      await n.home();
      // The machines' state comes as the stream connects.
      await n.page.waitForTimeout(1500);
      await n.page.evaluate((s) => (location.hash = `#/?settings=${s}`), section);
      await n.see("恢复设备默认设置");
      await n.still();
    },
  };
}

// arrived waits for the hub's state to reach the native client on Home: wide,
// the sidebar lists its sessions; narrow, where the sidebar is a drawer, a
// moment after the page is up, as the web's scenes wait.
async function arrived(n, { wide }) {
  if (wide) await n.see("置顶的会话");
  else await n.page.waitForTimeout(3000);
}

// drag selects the start of the text in box b, as a mouse does.
async function drag(page, b) {
  const y = b.y + (b.height ?? b.h) / 2;
  const x = b.x;
  await page.mouse.move(x + 2, y);
  await page.mouse.down();
  await page.mouse.move(x + 60, y, { steps: 4 });
  await page.mouse.move(x + 150, y, { steps: 4 });
  await page.mouse.up();
  await page.waitForTimeout(300);
}

// writeConflict writes the conflict scene's file on disk, as another device.
async function writeConflict(d, { hub, node, seed }, text) {
  const res = await d.page.request.post(`${hub}/nodes/${node}/trizano.node.v1.FileService/WriteFile`, {
    data: { workspace: seed.workspaces["demo-app"], path: "scratch/conflict.txt", text, force: true },
  });
  if (!res.ok()) throw new Error(`write: ${res.status()} ${await res.text()}`);
}

// terminalPane opens the terminal pane of a session of demo-docs, where two
// terminals were seeded, with its shortcut, and waits for the shell's lines.
// The native client's canvas takes keys once it has the focus: its composer
// takes it.
async function terminalPane(d, native) {
  await d.open("置顶的会话");
  if (native) await d.click("消息");
  await d.page.keyboard.press("Control+`");
  await d.see("终端 2");
  await d.page.waitForTimeout(1500);
}

// newSessionQuery is the route's query that has the new session page start in
// demo-docs, to make a worktree.
function newSessionQuery({ node, seed }) {
  return new URLSearchParams({ node, workspace: seed.workspaces["demo-docs"], worktree: "/tmp/demo-docs-wt" }).toString();
}

// scrollDown scrolls a phone's page down to what is below the modes, where
// the native client's clicks need it in sight.
async function scrollDown(d, { wide }) {
  if (wide) return;
  await d.page.mouse.move(200, 500);
  await d.page.mouse.wheel(0, 700);
  await d.still();
}

// addWorkspace opens the web client's add-workspace dialog; narrow, the
// sidebar with its button is behind a button.
async function addWorkspace(w, { wide }) {
  await w.home();
  if (!wide) await w.page.getByRole("button", { name: "Toggle Sidebar" }).click();
  await w.page.getByRole("button", { name: "添加工作区", exact: true }).first().click();
  await w.see("使用这个目录");
}

async function addWorkspaceNative(n, { wide }) {
  await n.home();
  if (!wide) await n.click("显示侧栏");
  // The machine's state has come once the list shows its sessions.
  await n.see("置顶的会话");
  await n.click("添加工作区");
  await n.see("使用这个目录");
}

// ideRoute is the address of the IDE window: its welcome page, or the project
// demo-app with a query; the native client's is a fragment.
function ideRoute({ node, seed }, project, native) {
  const path = project === undefined ? "/ide" : `/ide/${node}/${seed.workspaces["demo-app"].replace("workspaces/", "")}${project}`;
  return native ? `#${path}` : path;
}
