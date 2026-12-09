// Pairs the program in run.sh's container with the hub run.sh started: types
// the hub's address on the connect screen, asks to pair, and approves the
// code with the hub's admin command.
//
//   node pair.mjs <work>
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { connect, sleep } from "./auto.mjs";

const work = process.argv[2];
const port = readFileSync(`${work}/port`, "utf8").trim();
const a = connect(`${work}/run/auto.sock`);
await sleep(4000);
const remote = await a.find("group", "连接已有 Hub");
if (remote) await a.click(remote);
await sleep(800);
const url = await a.find("textField", "目标 Hub / 网站链接");
await a.req("act", { id: url.id, action: "setValue", text: `http://127.0.0.1:${port}` });
await a.idle();
await a.click(await a.find("button", "连接"));
await sleep(2500);
await a.click(await a.find("button", "将当前设备配对到此 Hub"));
let code;
for (let i = 0; i < 40 && !code; i++) {
  await sleep(500);
  code = (await a.find("text", /^trizano-carbon approve \d{6}$/))?.label.slice(-6);
}
if (!code) throw new Error("no pairing code");
execFileSync(`${work}/bin/trizano-carbon`, ["approve", "--data", `${work}/state/data`, code], { stdio: "inherit" });
for (let i = 0; i < 40 && !(await a.find("button", "收起侧边栏")); i++) await sleep(500);
a.close();
