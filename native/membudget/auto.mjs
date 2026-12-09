// A client of MyGo's automation socket (plugins/automation): req(method,
// params), and helpers that find the window's elements by their label.
import net from "node:net";
import { createInterface } from "node:readline";

export function connect(path) {
  const sock = net.connect(path);
  const pending = new Map();
  let next = 1;
  createInterface({ input: sock }).on("line", (l) => {
    const m = JSON.parse(l);
    const p = pending.get(m.id);
    pending.delete(m.id);
    m.error ? p.reject(new Error(`${m.error.code}: ${m.error.message}`)) : p.resolve(m.result);
  });
  const req = (method, params = {}) =>
    new Promise((resolve, reject) => {
      const id = next++;
      pending.set(id, { resolve, reject });
      sock.write(JSON.stringify({ id, method, params }) + "\n");
    });
  const idle = () => req("idle", { timeout: 3000 }).catch(() => {});
  const tree = async () => (await req("tree")).nodes;
  const find = async (role, label) => (await tree()).find((n) => n.role === role && (label instanceof RegExp ? label.test(n.label ?? "") : n.label === label));
  const input = async (...events) => { await req("input", { events }); await idle(); };
  const center = (n) => ({ x: n.bounds.x + n.bounds.width / 2, y: n.bounds.y + n.bounds.height / 2 });
  return {
    req, idle, tree, find, input,
    click: (n) => input({ type: "click", ...center(n) }),
    press: async (n) => { await req("act", { id: n.id, action: "press" }); await idle(); },
    type: (text) => input({ type: "text", text }),
    key: (key) => input({ type: "key", key }),
    wheel: (x, y, dy) => input({ type: "wheel", x, y, dx: 0, dy, precise: true }),
    close: () => sock.end(),
  };
}

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
