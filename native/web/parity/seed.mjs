// Seeds the hub up.sh started, through its node's owner socket (which needs no
// sign-in): two workspaces, each a git repository, and a session for each
// thing the fake agents do (server/hub/testdata/fakeclaude: a message
// containing "run" asks to approve a command, "edit" writes a file, "ask"
// asks questions, ...), with a long one, a long title, an archived and a
// pinned one; and two terminals.
//
//   node seed.mjs <state dir of up.sh>
//
// The sessions are made one after the other, each once the one before has
// settled, so that the lists sort them the same every time.
import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import http2 from "node:http2";
import net from "node:net";

const state = process.argv[2];
const client = http2.connect("http://node", { createConnection: () => net.connect(`${state}/node/run/node.sock`) });

// call makes a Connect call to the node's service, with JSON.
const call = (method, body) =>
  new Promise((resolve, reject) => {
    const req = client.request({ ":method": "POST", ":path": `/trizano.node.v1.${method}`, "content-type": "application/json" });
    let status;
    let data = "";
    req.on("response", (h) => (status = h[":status"]));
    req.setEncoding("utf8");
    req.on("data", (c) => (data += c));
    req.on("end", () => (status === 200 ? resolve(JSON.parse(data)) : reject(new Error(`${method}: ${status} ${data}`))));
    req.on("error", reject);
    req.end(JSON.stringify(body));
  });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// settled waits until a session's turn number turn ended or waits on the
// user, and nothing changed in it for half a second, as a background agent's
// late report would.
async function settled(name, turn) {
  let last;
  for (;;) {
    const { sessions } = await call("SessionService/ListSessions", {});
    const s = sessions.find((x) => x.name === name);
    const done = Number(s.turnSeq) >= turn && (s.state !== "SESSION_STATE_RUNNING" || s.attention);
    if (done && last === s.rev) return;
    last = done ? s.rev : undefined;
    await sleep(500);
  }
}

// A fixed date, so that the repositories' commits are the same every run.
const date = "2026-01-01T00:00:00Z";
const git = (dir, ...args) =>
  execFileSync("git", ["-c", "user.name=parity", "-c", "user.email=parity@example.invalid", ...args], {
    cwd: dir,
    env: { ...process.env, GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date },
  });
// The editor's scenes open demo-app's src/main.go as it is, src/server.go
// changed after the sessions (three changes to review), src/feature.go added
// then, and scratch/conflict.txt, which git ignores, so that what a scene
// writes there leaves the review as it is.
const serverGo = (changed) =>
  [
    "package server",
    "",
    changed ? 'import (\n\t"log"\n\t"net/http"\n)' : 'import "net/http"',
    "",
    "// Server serves the hub.",
    "type Server struct {",
    "\taddr string",
    "}",
    "",
    "// New makes a server.",
    "func New(addr string) *Server {",
    "\treturn &Server{addr: addr}",
    "}",
    "",
    changed ? "// Run serves until it fails, and logs why." : "// Run serves until it fails.",
    "func (s *Server) Run() error {",
    changed ? '\terr := http.ListenAndServe(s.addr, nil)\n\tlog.Printf("server stopped: %v", err)\n\treturn err' : "\treturn http.ListenAndServe(s.addr, nil)",
    "}",
    ...(changed ? [] : ["", "// Addr is where it listens.", "func (s *Server) Addr() string { return s.addr }"]),
    "",
  ].join("\n");
const mainGo =
  'package main\n\nimport (\n\t"fmt"\n\t"os"\n)\n\n// greeting is what the program says first.\nconst greeting = "你好，Trizano"\n\n' +
  '// main prints the greeting and the arguments.\nfunc main() {\n\tfmt.Println(greeting)\n\tfor i, arg := range os.Args[1:] {\n' +
  '\t\tfmt.Printf("%d: %s\\n", i, arg)\n\t}\n}\n';
// The files the language scenes open, which the native client's fixture holds too.
const langSamples = new URL("../../fixture/langsamples/", import.meta.url);
const langFiles = Object.fromEntries(
  JSON.parse(readFileSync(new URL("index.json", langSamples), "utf8")).map((f) => [f.path, readFileSync(new URL(f.file, langSamples), "utf8")]),
);
const workspaces = {};
for (const [key, files] of Object.entries({
  "demo-app": {
    "README.md": "# demo-app\n\n一个示例项目。\n",
    "notes.md": "# 笔记\n\n- 第一条\n",
    ".gitignore": "scratch/\n",
    "src/main.go": mainGo,
    "src/server.go": serverGo(false),
    ...langFiles,
    // What the files pane shows by kind: an image, and a log too long to read whole.
    "assets/logo.png": Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAKAAAAB4CAIAAAD6wG44AAABOklEQVR4nO3RsQ2AAAwEsQQxFvuLsWhZAIqTXURK883tXPfOHDPv+91r/+f9c3YIEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4DiB4wSOEzhO4LgH0MAEVgZ+ax0AAAAASUVORK5CYII=", "base64"),
    "docs/report.docx": Buffer.from("UEsDBBQAAAAIAOR9iF3MVIwQ4AAAAJwBAAATAAAAW0NvbnRlbnRfVHlwZXNdLnhtbH2Qy07DMBBFf8XyFsUTukAIJekCyhJYlA+w7Eli4Zc8bil/z6QtXaDC0r6PM7rd+hC82GMhl2Ivb1UrBUaTrItTL9+3z829XA/d9isjCbZG6uVca34AIDNj0KRSxsjKmErQlZ9lgqzNh54QVm17BybFirE2demQQ/eEo975KjYH/j5hC3qS4vFkXFi91Dl7Z3RlHfbR/qI0Z4Li5NFDs8t0wwYJVwmL8jfgnHvlHYqzKN50qS86sAs+U7Fgk9kFTqr/a67cmcbRGbzkl7ZckkEiHjh4dVGCdvHnfjjOPXwDUEsDBBQAAAAIAOR9iF02V97cogAAABgBAAALAAAAX3JlbHMvLnJlbHONzzsOwjAMBuCrRN6pCwNCqGkXhNQVlQNEiZtGNA8l4XV7MjBQxMBo+/dnuekedmY3isl4x2Fd1cDISa+M0xzOw3G1g65tTjSLXBJpMiGxsuIShynnsEdMciIrUuUDuTIZfbQilzJqDEJehCbc1PUW46cBS5P1ikPs1RrY8Az0j+3H0Ug6eHm15PKPE1+JIouoKXO4+6hQvdtVYQHbBhcvti9QSwMEFAAAAAgA5H2IXVV8g6Q7AQAA3gEAABEAAAB3b3JkL2RvY3VtZW50LnhtbG1Ru07DMBT9lcg7dQpVCVGTbmxISICY08RNIsUP2bcNMFUIqQPMvCYQTCxsCFEeH0OUwF9gJyotEsu5PvdcHR9f9/oHNLPGRKqUMw+1WzayCAt5lLLYQ3u7mysO6vu93I14OKKEgaXnmXJzDyUAwsVYhQmhgWpxQZjWhlzSADSVMc65jITkIVFK29EMr9p2F9MgZchYDnh0aKowIGvYrssAG1RHVu6Og8xDHRvpDv7Vwa/uX4r30/J8Wt7eGQEauUbx1xP8r4+r8vJRDxezp+rhorx5/Z6eVdcnxfOkmL1Z+zql1Vh9To7/dVMkhOZqEe+YWPr57faG3UX6nOhz11lzEG4GtgKpu8CF7nd0dE1kGiewoAMOwOmCZ2S4pCYkiIj00LrtGDrkHJZoPIKazlcyj4bn+8SLv/J/AFBLAQIUAxQAAAAIAOR9iF3MVIwQ4AAAAJwBAAATAAAAAAAAAAAAAACAAQAAAABbQ29udGVudF9UeXBlc10ueG1sUEsBAhQDFAAAAAgA5H2IXTZX3tyiAAAAGAEAAAsAAAAAAAAAAAAAAIABEQEAAF9yZWxzLy5yZWxzUEsBAhQDFAAAAAgA5H2IXVV8g6Q7AQAA3gEAABEAAAAAAAAAAAAAAIAB3AEAAHdvcmQvZG9jdW1lbnQueG1sUEsFBgAAAAADAAMAuQAAAEYDAAAAAA==", "base64"),
    "docs/spec.pdf": Buffer.from("JVBERi0xLjQKMSAwIG9iago8PCAvVHlwZSAvQ2F0YWxvZyAvUGFnZXMgMiAwIFIgPj4KZW5kb2JqCjIgMCBvYmoKPDwgL1R5cGUgL1BhZ2VzIC9LaWRzIFszIDAgUl0gL0NvdW50IDEgPj4KZW5kb2JqCjMgMCBvYmoKPDwgL1R5cGUgL1BhZ2UgL1BhcmVudCAyIDAgUiAvTWVkaWFCb3ggWzAgMCAzMDAgMjAwXSAvQ29udGVudHMgNCAwIFIgL1Jlc291cmNlcyA8PCAvRm9udCA8PCAvRjEgNSAwIFIgPj4gPj4gPj4KZW5kb2JqCjQgMCBvYmoKPDwgL0xlbmd0aCAzOSA+PgpzdHJlYW0KQlQgL0YxIDI0IFRmIDQwIDEwMCBUZCAoZGVtbyBwZGYpIFRqIEVUCmVuZHN0cmVhbQplbmRvYmoKNSAwIG9iago8PCAvVHlwZSAvRm9udCAvU3VidHlwZSAvVHlwZTEgL0Jhc2VGb250IC9IZWx2ZXRpY2EgPj4KZW5kb2JqCnhyZWYKMCA2CjAwMDAwMDAwMDAgNjU1MzUgZiAKMDAwMDAwMDAwOSAwMDAwMCBuIAowMDAwMDAwMDU4IDAwMDAwIG4gCjAwMDAwMDAxMTUgMDAwMDAgbiAKMDAwMDAwMDI0MSAwMDAwMCBuIAowMDAwMDAwMzMwIDAwMDAwIG4gCnRyYWlsZXIKPDwgL1NpemUgNiAvUm9vdCAxIDAgUiA+PgpzdGFydHhyZWYKNDAwCiUlRU9GCg==", "base64"),
    "logs/big.log": "2026-12-08T10:00:00Z info a line of the log, again and again\n".repeat(20000),
  },
  "demo-docs": { "README.md": "# demo-docs\n\n示例文档。\n" },
})) {
  const dir = `${state}/repos/${key}`;
  for (const [f, text] of Object.entries(files)) {
    mkdirSync(dirname(`${dir}/${f}`), { recursive: true });
    writeFileSync(`${dir}/${f}`, text);
  }
  git(dir, "init", "-q", "-b", "main");
  git(dir, "add", ".");
  git(dir, "commit", "-q", "-m", "init");
  workspaces[key] = (await call("WorkspaceService/CreateWorkspace", { path: dir })).workspace.name;
}

// The turns of the long session. None may hold a word the fake agent acts on
// (run, edit, ask, bg, agent, longtool, plan:), as "running" or "task" do.
const long = [
  "第一轮：介绍一下这个项目的目录结构。",
  "## 第二轮\n\n列一下要做的事：\n\n1. 整理配置\n2. 补文档\n3. 清理旧代码\n\n每一项大概要多久？",
  "第三轮：给我一段示例代码。\n\n```go\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n```\n\n这段代码输出什么？",
  "第四轮：**加粗**、*斜体*、`行内代码` 和 [链接](https://example.com) 在这里都显示正常吗？",
  "第五轮：这是一段比较长的话，用来看看长段落在时间线里怎么换行。它没有什么实际内容，只是一句接一句地写下去，直到超过一行的宽度，再超过两行的宽度，好让窄屏和宽屏下的折行都能看得出来。",
  "第六轮：\n\n| 名称 | 说明 |\n|---|---|\n| hub | 入口 |\n| node | 节点 |\n\n表格对齐吗？",
  "第七轮：引用一段话。\n\n> 好的代码像好的文章，读起来不费力。\n\n你同意吗？",
  "第八轮：最后总结一下前面说的内容。",
];

// The sessions, oldest first; the lists show the newest first, pinned ones
// on top.
const sessions = [
  { title: "已归档的会话", ws: "demo-docs", text: "hello", archived: true },
  { title: "长会话：多轮对话", ws: "demo-app", turns: long },
  {
    title: "这是一个标题特别特别长的会话，用来检查侧边栏和标题栏在空间不够时怎么截断，窄屏下会不会把右边的内容挤出去",
    ws: "demo-docs",
    text: "hello",
  },
  { title: "Codex 会话", ws: "demo-docs", agent: "codex", text: "你好，介绍一下这个仓库" },
  { title: "后台任务", ws: "demo-app", text: "bg server" },
  { title: "后台子智能体", ws: "demo-app", text: "bg-agent" },
  { title: "子智能体", ws: "demo-app", text: "agent explore" },
  { title: "长输出", ws: "demo-app", text: "longtool" },
  { title: "改文件", ws: "demo-app", text: "edit notes" },
  { title: "提问", ws: "demo-app", text: "ask me" },
  { title: "计划待确认", ws: "demo-app", text: "plan: 先读代码，再动手" },
  { title: "待批准", ws: "demo-app", text: "run the build" },
  // Waits for an approval, so the messages sent to it stay queued.
  {
    title: "排队的会话",
    ws: "demo-app",
    text: "run the tests",
    queue: ["跑完测试后请 [#Claude Code](trizano-delegate://local-self/claude) 审一遍改动", "再补一段说明文档"],
  },
  // Every kind of element of Markdown, which the replies echo, in the parts
  // of the page cmd/shot -markdown draws.
  ...readFileSync(new URL("../../cmd/shot/markdown.md", import.meta.url), "utf8")
    .split("\n<!-- part -->\n")
    .map((text, i) => ({ title: `Markdown 示例${"一二三"[i]}`, ws: "demo-app", text: text.trim() })),
  // Math: inline, display, one too wide for a phone, and one that is wrong.
  {
    title: "数学公式",
    ws: "demo-app",
    text: [
      "行内公式 $E = mc^2$ 和 $\\sum_{i=1}^n \\frac{1}{i^2}$，还有 $x_i \\in \\mathbb{R}$。",
      "$$\n\\int_0^\\infty e^{-x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2}\n$$",
      "$$\n\\begin{pmatrix} a & b \\\\ c & d \\end{pmatrix} \\begin{pmatrix} x \\\\ y \\end{pmatrix} = \\begin{pmatrix} ax + by \\\\ cx + dy \\end{pmatrix}\n$$",
      "$$\na_1 + a_2 + a_3 + a_4 + a_5 + a_6 + a_7 + a_8 + a_9 + a_{10} + a_{11} + a_{12} + a_{13} + a_{14} + a_{15}\n$$",
      "写错的公式保留源码：$\\frac{1}{$ 和 $\\undefinedcommand$。",
    ].join("\n\n"),
  },
  { title: "置顶的会话", ws: "demo-docs", text: "hello", pinned: true },
  // A parent and the child it delegated, which the sidebar folds under it.
  { title: "委派的父会话", ws: "demo-docs", text: "hello" },
  { title: "委派的子会话", ws: "demo-docs", text: "hello", parent: "委派的父会话" },
  // The one the notice scenes make finish a turn, idle as they find it.
  { title: "通知用的会话", ws: "demo-docs", text: "hello" },
  // The one whose panes show demo-app's knowledge, with a note and a plan
  // pinned.
  { title: "项目知识", ws: "demo-app", text: "hello" },
  // A discussion room of the two fake agents that has run its rounds: its
  // timeline holds the progress, the entries and the tree. Its title leaves
  // out the word the new session page's switch is clicked by.
  {
    title: "要不要换原生列表",
    ws: "demo-app",
    agent: "discussion",
    text: "要不要把时间线换成原生列表？",
    discussion: {
      preset: "committee",
      maxRounds: 2,
      chairParticipantId: "p1",
      participants: [
        { id: "p1", name: "Claude Code", agent: "claude", role: "member" },
        { id: "p2", name: "Codex", agent: "codex", role: "member" },
      ],
    },
  },
];

const seeded = {};
for (const s of sessions) {
  const [first, ...more] = s.turns ?? [s.text];
  const { session } = await call("SessionService/CreateSession", {
    workspace: workspaces[s.ws],
    agent: s.agent ?? "claude",
    title: s.title,
    text: first,
    discussion: s.discussion,
    parent: s.parent && { session: `sessions/${seeded[s.parent]}` },
  });
  await settled(session.name, 1);
  for (const text of s.queue ?? []) {
    await call("SessionService/SendMessage", { session: session.name, text, mode: "SEND_MODE_QUEUE" });
  }
  for (const [i, text] of more.entries()) {
    await call("SessionService/SendMessage", { session: session.name, text });
    await settled(session.name, i + 2);
  }
  if (s.archived || s.pinned) {
    await call("SessionService/UpdateSession", { name: session.name, archived: s.archived, pinned: s.pinned });
  }
  seeded[s.title] = session.name.replace("sessions/", "");
  console.log("seeded:", s.title);
}
// After the sessions' turns, whose starts move the review's baseline while
// nothing awaits review: the edit session's change holds it, so these await
// review too.
{
  const dir = `${state}/repos/demo-app`;
  mkdirSync(`${dir}/scratch`, { recursive: true });
  writeFileSync(`${dir}/src/server.go`, serverGo(true));
  writeFileSync(`${dir}/src/feature.go`, "package server\n\n// Feature is a feature behind a flag.\ntype Feature struct {\n\tName    string\n\tEnabled bool\n}\n");
  writeFileSync(`${dir}/scratch/conflict.txt`, "第一行\n第二行\n");
}
// Two terminals docked beside the sessions of demo-docs, which the terminal
// scenes show: each runs a command printing the same lines, CJK and the
// icons of prompts among them, once its shell prompts.
const terminals = [];
for (let i = 0; i < 2; i++) {
  const { terminal } = await call("TerminalService/CreateTerminal", {
    workspace: workspaces["demo-docs"],
    docked: true,
    command: "clear; printf '\\033[1;32m对拍终端\\033[0m \\uf015 \\ue0b0 abc\\nsrc/app.go:12 abc\\n'",
  });
  terminals.push(terminal.name.replace("terminals/", ""));
}
await sleep(2000);
// demo-app's knowledge: notes, todos (one done, one waiting on another),
// two plans, and a note and a plan pinned to the knowledge's session.
const know = (method, body) => call(`KnowledgeService/${method}`, body);
const app = workspaces["demo-app"];
const native = (
  await know("CreatePlan", {
    workspace: app,
    title: "原生界面迁移",
    body: "把网页的界面逐块搬到 MyGo 原生绘制，按网页 1:1。\n\n## Steps\n- [x] 原型验证\n- [x] 外壳与侧栏\n- [ ] 时间线\n- [ ] 输入框\n- [ ] 面板",
  })
).plan.name;
await know("CreatePlan", { workspace: app, title: "发版清单", body: "## Steps\n- [x] 改版本号\n- [x] 打标签\n- [x] 写更新说明" });
const note = (body, extra = {}) => know("CreateNote", { workspace: app, body, source: "NOTE_SOURCE_MANUAL", ...extra });
await note("发版前跑一遍 make test");
await note("WebKit 的 :has() 很慢\n大列表里避免使用。", {
  source: "NOTE_SOURCE_SELECTION",
  originSession: `sessions/${seeded["项目知识"]}`,
});
const locks = (await note("# Windows 锁文件方案\n进程退出前释放文件锁，否则升级时替换会失败。\n\n用作业对象管理子进程。")).note.name;
await know("UpdateNote", { name: locks, plan: native });
const todo = async (text, plan = "") => (await know("CreateTodo", { workspace: app, text, plan })).todo.name;
const first = await todo("补齐知识面板的对拍场景", native);
await know("UpdateTodo", { name: await todo("接上新建会话的钩子", native), dependsOn: { names: [first] } });
await todo("更新 wiki 截图");
await know("UpdateTodo", { name: await todo("修复侧栏滚动抖动"), done: true });
await call("SessionService/UpdateSession", { name: `sessions/${seeded["项目知识"]}`, knowledgePins: { names: [locks, native] } });

// at is when the seeding ended, after every session's last change.
writeFileSync(`${state}/../seed.json`, JSON.stringify({ at: new Date().toISOString(), sessions: seeded, workspaces, terminals }, null, 2));
client.close();
