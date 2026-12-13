// The route of the memory budget, through MyGo's automation socket, with the
// program running in run.sh's container: at each station the process's
// anonymous memory (smaps_rollup's Pss_Anon) and, from the memory report the
// command palette writes, the Go heap's live objects. It prints them beside
// the budget and exits 1 when one is over.
//
//   node route.mjs <work> <program's pid> <budget.json>
import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { connect, sleep } from "./auto.mjs";

const [work, pid, budgetFile] = process.argv.slice(2);
const budget = JSON.parse(readFileSync(budgetFile, "utf8"));
const a = connect(`${work}/run/auto.sock`);
const diag = `${work}/data/top.onemolchuan.code.desktop/diagnostics`;
mkdirSync(diag, { recursive: true });
const idleMs = Number(process.env.IDLE_MS ?? 60000), hiddenMs = Number(process.env.HIDDEN_MS ?? 30000);
const sh = (...args) => execFileSync("docker", ["exec", "-e", "DISPLAY=:1", process.env.CONTAINER, ...args]);
const mb = (kb) => kb / 1024;

const palette = async (q) => { await a.key("CmdOrCtrl+K"); await a.type(q); await sleep(300); await a.key("Enter"); await sleep(1500); await a.idle(); };
// report has the program write a memory report and returns its live heap.
async function report() {
  const before = new Set(readdirSync(diag));
  await palette("导出内存报告");
  for (let i = 0; i < 20; i++) {
    const dir = readdirSync(diag).find((d) => !before.has(d));
    if (dir) {
      await sleep(500);
      return JSON.parse(readFileSync(`${diag}/${dir}/mem.json`, "utf8")).classes["heap/objects"] / 1048576;
    }
    await sleep(300);
  }
  throw new Error("no memory report");
}
const rows = [];
async function station(name) {
  const roll = readFileSync(`/proc/${pid}/smaps_rollup`, "utf8");
  const anon = mb(+roll.match(/^Pss_Anon:\s+(\d+)/m)[1]);
  const goLive = await report();
  const b = budget[name] ?? {};
  const over = (b.anon && anon > b.anon) || (b.goLive && goLive > b.goLive);
  rows.push({ station: name, anon, goLive, budget: b, over });
  console.log(`${name.padEnd(10)} anon ${anon.toFixed(0).padStart(4)} MB${b.anon ? ` / ${b.anon}` : ""}   Go live ${goLive.toFixed(0).padStart(3)} MB${b.goLive ? ` / ${b.goLive}` : ""}${over ? "   超出" : ""}`);
}

await sleep(15000);
// The window as large as the screen, once GTK has sized it.
sh("sh", "-c", 'xdotool search --name "^Trizano$" windowmove 0 0 windowsize 1920 1200');
await sleep(3000);
await station("home");

await palette("长会话 1");
for (let i = 0; i < 40; i++) {
  const more = await a.find("button", /^显示更早的/);
  if (!more) break;
  await a.press(more);
  await sleep(300);
}
for (let i = 0; i < 100; i++) await a.wheel(700, 600, -4000);
await sleep(1500);
await station("long");

await palette("截图会话");
const open = await a.find("button", "展开图片");
if (open) await a.press(open);
await sleep(2500);
await station("images");

for (const q of ["长会话 2", "Markdown 示例一", "数学公式", "项目知识"]) await palette(q);
await station("sessions");

for (const p of ["显示文件窗格", "显示Git窗格", "显示终端窗格"]) await palette(p);
await sleep(2000);
// The terminal keeps the keys: a click on the page's header takes them back.
await a.input({ type: "click", x: 700, y: 18 });
await sleep(500);
await station("panes");

await palette("新会话");
await sleep(idleMs);
await station("idle");

// Closing the window hides it; the report is written from the tray's
// program as from the window's.
sh("xdotool", "mousemove", "1901", "18", "click", "1");
await sleep(hiddenMs);
const roll = readFileSync(`/proc/${pid}/smaps_rollup`, "utf8");
const anon = mb(+roll.match(/^Pss_Anon:\s+(\d+)/m)[1]);
const b = budget.hidden ?? {};
rows.push({ station: "hidden", anon, budget: b, over: b.anon && anon > b.anon });
console.log(`${"hidden".padEnd(10)} anon ${anon.toFixed(0).padStart(4)} MB${b.anon ? ` / ${b.anon}` : ""}${rows.at(-1).over ? "   超出" : ""}`);
writeFileSync(`${work}/result.json`, JSON.stringify(rows, null, 1));
a.close();
process.exit(rows.some((r) => r.over) ? 1 : 0);
