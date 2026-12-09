// Seeds what a person who used the app for months has, beside parity's seed:
// many small sessions in several workspaces, two long ones of a few hundred
// turns, and one whose messages carry three screenshots.
//
//   node bulk.mjs <state dir of run.sh> <small sessions> <turns of a long one>
import { mkdirSync, writeFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import http2 from "node:http2";
import net from "node:net";
import zlib from "node:zlib";

const [state, small, long] = [process.argv[2], Number(process.argv[3]), Number(process.argv[4])];
const client = http2.connect("http://node", { createConnection: () => net.connect(`${state}/node/run/node.sock`) });
const request = (path, body, type) =>
  new Promise((resolve, reject) => {
    const req = client.request({ ":method": "POST", ":path": path, "content-type": type });
    let status, data = "";
    req.on("response", (h) => (status = h[":status"]));
    req.setEncoding("utf8");
    req.on("data", (c) => (data += c));
    req.on("end", () => (status === 200 ? resolve(JSON.parse(data)) : reject(new Error(`${path}: ${status} ${data}`))));
    req.on("error", reject);
    req.end(body);
  });
const call = (method, body) => request(`/trizano.node.v1.${method}`, JSON.stringify(body), "application/json");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// A small deterministic random generator: every run makes the same data.
let seed = 12345;
const rnd = () => (seed = (seed * 1664525 + 1013904223) >>> 0) / 2 ** 32;
const pick = (a) => a[Math.floor(rnd() * a.length)];
const words = "重构 时间线 虚拟列表 缓存 内存 节点 会话 hub 事件流 回放窗口 游标 编辑器 补丁 diff 提交 分支 合并 冲突 测试 失败 修复 回归 日志 配置 部署 升级 版本 协议 签名 令牌 终端 文件 工作区 智能体 模型 思考 工具 输出 摘要 渲染 字体 图标 主题 布局 滚动 选中 复制 粘贴 搜索 过滤 排序 分组 归档 置顶".split(" ");
const sentence = () => Array.from({ length: 6 + Math.floor(rnd() * 14) }, () => pick(words)).join(rnd() < 0.5 ? "" : " ") + pick(["。", "。", "？", "！"]);
const para = (n) => Array.from({ length: n }, sentence).join("");
const codes = ["```go\nfunc (s *Store) Put(k string, v []byte) error {\n\ts.mu.Lock()\n\tdefer s.mu.Unlock()\n\ts.m[k] = v\n\treturn nil\n}\n```", "- 第一项\n- 第二项\n- 第三项", "| 列一 | 列二 |\n|---|---|\n| a | b |"];
// text is a message of a size a real one has: mostly a few lines, now and
// then a page; with none of the words the fake agent acts on.
const text = () => {
  const r = rnd();
  let t = para(r < 0.5 ? 1 : r < 0.85 ? 3 : 9);
  if (rnd() < 0.35) t += "\n\n" + pick(codes);
  return t.replace(/run|edit|ask|bg|agent|longtool|plan:/g, "x");
};

const date = "2026-01-01T00:00:00Z";
const git = (dir, ...args) => execFileSync("git", ["-c", "user.name=m", "-c", "user.email=m@example.invalid", ...args], { cwd: dir, env: { ...process.env, GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date } });
const workspaces = [];
for (const key of ["api-server", "mobile-app", "infra"]) {
  const dir = `${state}/repos/${key}`;
  mkdirSync(`${dir}/src`, { recursive: true });
  writeFileSync(`${dir}/README.md`, `# ${key}\n`);
  writeFileSync(`${dir}/src/main.go`, "package main\n\nfunc main() {}\n");
  git(dir, "init", "-q", "-b", "main");
  git(dir, "add", ".");
  git(dir, "commit", "-q", "-m", "init");
  workspaces.push((await call("WorkspaceService/CreateWorkspace", { path: dir })).workspace.name);
}

// until waits until the session has ended n turns; one poll of the list
// serves every waiter.
let list = [];
(async () => { for (;;) { list = (await call("SessionService/ListSessions", {})).sessions; await sleep(700); } })();
async function until(name, n) {
  for (;;) {
    const s = list.find((x) => x.name === name);
    if (s && Number(s.turnSeq) >= n && (s.state !== "SESSION_STATE_RUNNING" || s.attention)) return;
    await sleep(500);
  }
}
// make creates a session of n turns: the first starts it, the rest queue.
async function make(title, ws, n, tools, attachments = []) {
  const { session } = await call("SessionService/CreateSession", { workspace: ws, agent: "claude", title, text: text(), attachments });
  for (let i = 1; i < n; i++) {
    await call("SessionService/SendMessage", { session: session.name, text: tools && i % tools === 0 ? "longtool " + text() : text(), mode: "SEND_MODE_QUEUE" });
  }
  await until(session.name, n);
  return session.name;
}

// png is a PNG of a screenshot's look: w×h, flat panes with a few bars,
// which compresses as one does.
function png(w, h, hue) {
  const raw = Buffer.alloc((3 * w + 1) * h);
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const i = y * (3 * w + 1) + 1 + 3 * x;
      const pane = x < w / 6 ? 235 : y % 120 < 40 && x > w / 5 && x < (w * 4) / 5 ? 180 : 250;
      raw[i] = pane;
      raw[i + 1] = (pane + hue) & 255;
      raw[i + 2] = 240;
    }
  }
  const chunk = (type, data) => {
    const len = Buffer.alloc(4), crc = Buffer.alloc(4), td = Buffer.concat([Buffer.from(type), data]);
    len.writeUInt32BE(data.length);
    crc.writeUInt32BE(zlib.crc32(td));
    return Buffer.concat([len, td, crc]);
  };
  const head = Buffer.alloc(13);
  head.writeUInt32BE(w, 0);
  head.writeUInt32BE(h, 4);
  head.set([8, 2, 0, 0, 0], 8);
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk("IHDR", head), chunk("IDAT", zlib.deflateSync(raw)), chunk("IEND", Buffer.alloc(0))]);
}
const upload = async (name, data) => (await request(`/attachments?name=${name}`, data, "image/png")).id;
const shots = [await upload("shot-2880.png", png(2880, 1800, 0)), await upload("shot-1920.png", png(1920, 1080, 40)), await upload("shot-1456.png", png(1456, 816, 80))];

const longs = [make("长会话 1：时间线渲染", workspaces[0], long, 5), make("长会话 2：虚拟列表缓存", workspaces[1], long, 5)];
const pics = make("截图会话", workspaces[0], 2, 0, shots);
for (let b = 0; b < small; b += 8) {
  await Promise.all(Array.from({ length: Math.min(8, small - b) }, () => make(`${pick(words)}${pick(words)}：${para(1).slice(0, 16)}`, pick(workspaces), 2 + Math.floor(rnd() * 5), 3)));
}
await Promise.all([...longs, pics]);
console.log("bulk seeded");
client.close();
process.exit(0);
