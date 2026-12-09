// Shoots the scenes of scenes.mjs on the hub up.sh started: each scene in the
// web client and in the native one, wide and narrow, light and dark, the two
// side by side (the web on the left) in <out>/<scene>-<wide|narrow>-<light|dark>.png,
// and <out>/index.html showing them all. Names given shoot only those scenes.
//
//   PLAYWRIGHT_CORE=<dir> node shoot.mjs <work> <out> [scene ...]
//
// Both clients see the same clock, fixed at two hours after the seeding, so
// that "2 小时前" reads the same in both, every run.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import scenes from "./scenes.mjs";

const [work, out, ...only] = process.argv.slice(2);
const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_CORE);
const hub = `http://localhost:${readFileSync(`${work}/port`, "utf8").trim()}`;
const seed = JSON.parse(readFileSync(`${work}/seed.json`, "utf8"));
const now = new Date(Date.parse(seed.at) + 2 * 3600_000);
const sizes = { wide: { width: 1200, height: 800 }, narrow: { width: 390, height: 844 } };
// 15 s outlasts loading the native client's WebAssembly, the slowest step.
const timeout = Number(process.env.PARITY_TIMEOUT ?? 15_000);
mkdirSync(out, { recursive: true });

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM ?? "/usr/bin/chromium", args: ["--no-sandbox"] });
const signedIn = await browser.newContext({ storageState: `${work}/signin.json` });
const { nodes } = await (await signedIn.request.post(`${hub}/trizano.hub.v1.NodeService/ListNodes`, { data: {} })).json();
const node = nodes[0].name.replace("nodes/", "");
await signedIn.close();

// Both drivers have these: they act on the page as a user would, whatever
// draws it.
const both = (page, settle) => ({
  page,
  // type types text, breaking its lines with Shift+Enter.
  async type(text) {
    for (const [i, line] of text.split("\n").entries()) {
      if (i) await page.keyboard.press("Shift+Enter");
      await page.keyboard.type(line);
    }
    await settle();
  },
  // send sends a message to a seeded session through the hub, as another
  // device would, so that the page sees its turn run and end.
  async send(title, text) {
    const res = await page.request.post(`${hub}/nodes/${node}/trizano.node.v1.SessionService/SendMessage`, {
      data: { session: `sessions/${seed.sessions[title]}`, text },
    });
    if (!res.ok()) throw new Error(`send: ${res.status()} ${await res.text()}`);
  },
  // bindSide makes the side chat of a seeded session talk to another seeded
  // one, as if it had made it, in the tab's session storage.
  async bindSide(title, sideTitle) {
    const key = `trizano:sidechat:${node}/sessions/${seed.sessions[title]}`;
    await page.addInitScript(([k, v]) => sessionStorage.setItem(k, v), [key, `sessions/${seed.sessions[sideTitle]}`]);
  },
  // top scrolls the open session to its top, with the wheel over its middle.
  async top() {
    const { width, height } = page.viewportSize();
    // Wide, the middle of the pane beside the list, which neither client makes wider than 280.
    await page.mouse.move(width >= 600 ? (280 + width) / 2 : width / 2, height / 2);
    // Five turns of the wheel a long way up reach the top of what loaded.
    for (let i = 0; i < 5; i++) {
      await page.mouse.wheel(0, -10_000);
      await settle();
    }
  },
});

// web drives the web client by the page's elements.
const web = (page) => {
  // shown is the first element showing text (a string it contains, or a RegExp).
  const shown = (text) => page.getByText(text).filter({ visible: true }).first();
  // settle gives React the time to draw what a step changed.
  const settle = () => page.waitForTimeout(300);
  return {
    ...both(page, settle),
    home: () => page.goto(hub),
    // open opens a seeded session by its title.
    async open(title) {
      await page.goto(`${hub}/s/${node}/${seed.sessions[title]}`);
      await shown(title).waitFor();
    },
    see: (text) => shown(text).waitFor(),
    click: (text) => shown(text).click(),
    // terminal opens the page of the i-th terminal seeded.
    terminal: (i) => page.goto(`${hub}/t/${node}/${seed.terminals[i]}`),
    // still waits for the fonts, and for React to draw what the last step changed.
    async still() {
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(500);
    },
  };
};

// native drives the native client, which draws on a canvas, by the elements
// MyGo's automation reads (the tag parity, native/app/parity): it finds them
// by their labels and acts on them with the mouse and the keyboard.
const native = (page) => {
  const ask = async (method, params) => {
    const line = JSON.stringify({ id: 0, method, params });
    const answer = JSON.parse(await page.evaluate((l) => trizanoAutomation(l), line));
    if (answer.error) throw new Error(`${method}: ${answer.error.message}`);
    return answer.result;
  };
  const matches = (n, label) => (label instanceof RegExp ? label.test(n.label ?? "") : n.label === label);
  // find returns the first element whose label is label (a string) or
  // matches it (a RegExp), once there is one: in sight, or anywhere if far.
  // Of an element and one inside it that both match, as a list's row named
  // by its texts and a button in it, it is the one inside.
  const find = async (label, far) => {
    for (const end = Date.now() + timeout; Date.now() < end; await page.waitForTimeout(100)) {
      const { nodes } = await ask("tree");
      const found = nodes.filter((n) => matches(n, label) && (far || !n.states?.includes("offscreen")));
      const byID = new Map(nodes.map((n) => [n.id, n]));
      const outer = new Set();
      for (const n of found) for (let p = byID.get(n.parent); p; p = byID.get(p.parent)) outer.add(p);
      const n = found.find((n) => !outer.has(n));
      if (n) return n;
    }
    throw new Error(`no element ${label} in the native client`);
  };
  const center = ({ bounds: b }) => [b.x + b.width / 2, b.y + b.height / 2];
  // settle waits until the window drew what the last step changed. What asks
  // for a frame on and on, as the pulse of a session that runs, never lets it
  // go idle: then a moment is all there is to wait for.
  const settle = () => ask("idle", { timeout: 1500 }).catch(() => page.waitForTimeout(300));
  const self = {
    ...both(page, settle),
    // ask sends a request of the automation protocol, as tree or act, and
    // returns its result.
    ask,
    async home() {
      await page.goto(`${hub}/native/`);
      await page.waitForFunction(() => typeof trizanoAutomation === "function", null, { timeout });
    },
    // open opens a seeded session by its title, at its route as the web's
    // open does: a phone's list is behind a button.
    async open(title) {
      const route = `${hub}/native/#/s/${node}/${seed.sessions[title]}`;
      if (page.url().startsWith(`${hub}/native/`)) {
        await page.evaluate((r) => (location.href = r), route);
      } else {
        await page.goto(route);
        await page.waitForFunction(() => typeof trizanoAutomation === "function", null, { timeout });
      }
      await find("消息");
      await settle();
    },
    async terminal(i) {
      await page.goto(`${hub}/native/#/t/${node}/${seed.terminals[i]}`);
      await page.waitForFunction(() => typeof trizanoAutomation === "function", null, { timeout });
      await settle();
    },
    // see waits for an element, in sight or not, as Playwright's visible.
    see: (label) => find(label, true),
    async click(label) {
      await page.mouse.click(...center(await find(label)));
      await settle();
    },
    // still lets the page show the frame the window drew.
    async still() {
      await settle();
      await page.waitForTimeout(300);
    },
  };
  return self;
};

// shoot shoots one side of a scene and returns the PNG.
async function shoot(scene, side, size, scheme) {
  const context = await browser.newContext({
    viewport: sizes[size],
    colorScheme: scheme,
    storageState: scene.signedOut ? undefined : `${work}/signin.json`,
    // Granted, the web client does not offer to turn on notifications; a scene
    // that is ungranted leaves it "default", when it does.
    ...(scene.ungranted ? {} : { permissions: ["notifications"] }),
    // A touch screen alone: pointer: coarse and hover: none, which both
    // clients follow.
    ...(scene.touch ? { hasTouch: true } : {}),
  });
  const page = await context.newPage();
  await page.clock.setFixedTime(now);
  page.setDefaultTimeout(timeout);
  const driver = side === "web" ? web(page) : native(page);
  // A scene may answer the part of the page to shoot, as the editor's scenes
  // do: the web's editor, and the native one made as large.
  const clip = await scene[side](driver, { size, wide: size === "wide", clip: scene.clip, hub, node, seed });
  if (side === "web") scene.clip = clip;
  // The pointer leaves what it hovers, and the scroll bars it shows, for a
  // corner both clients leave empty.
  await page.mouse.move(sizes[size].width - 1, 0);
  await driver.still();
  const png = await page.screenshot({ animations: "disabled", caret: "hide", clip: clip ?? undefined });
  await context.close();
  // A scene that makes what waits at the hub, as a request to pair, has it made
  // once for both sides and refused after the second.
  if (scene.cleanup && side === "native") {
    const owner = await browser.newContext({ storageState: `${work}/signin.json` });
    await scene.cleanup(owner.request, hub);
    await owner.close();
  }
  return png;
}

// The two shots side by side, under their names, on a page as small as can
// be, which grows to them.
const pair = await browser.newPage({ viewport: { width: 1, height: 1 } });
async function stitch(file, left, right) {
  const img = (png, name) =>
    `<figure><figcaption>${name}</figcaption><img src="data:image/png;base64,${png.toString("base64")}"></figure>`;
  await pair.setContent(
    "<style>body{margin:0;display:inline-flex;gap:16px;padding:8px;background:#888;font:14px sans-serif}" +
      "figure{margin:0}figcaption{padding:0 0 4px}img{display:block}</style>" +
      img(left, "网页") +
      img(right, "原生"),
  );
  await pair.screenshot({ path: `${out}/${file}`, fullPage: true });
}

const variants = Object.keys(sizes).flatMap((size) => ["light", "dark"].map((scheme) => ({ size, scheme })));
// A scene that is wideOnly, as the editor's, which phones do not show, is
// shot wide alone.
const variantsOf = (scene) => variants.filter((v) => !scene.wideOnly || v.size === "wide");
const file = (scene, { size, scheme }) => `${scene.name}-${size}-${scheme}.png`;
// A scene that needs two machines (needsSecondNode) runs only on a hub that up.sh
// started with PARITY_SECOND_NODE, which leaves the mark second-node; and on
// that hub, only those do, as the others show one machine.
const second = existsSync(`${work}/second-node`);
const chosen = only.length ? scenes.filter((s) => only.includes(s.name)) : scenes.filter((s) => Boolean(s.needsSecondNode) === second);
const started = Date.now();
// A scene that fails says so and leaves the others to run: the run fails at
// its end, with the scenes to look at.
const failed = [];
for (const scene of chosen) {
  const t = Date.now();
  for (const v of variantsOf(scene)) {
    try {
      const left = await shoot(scene, "web", v.size, v.scheme);
      await stitch(file(scene, v), left, await shoot(scene, "native", v.size, v.scheme));
    } catch (err) {
      failed.push(`${scene.name} ${v.size} ${v.scheme}`);
      console.log(`${scene.name} ${v.size} ${v.scheme}: FAILED: ${String(err.message).split("\n")[0]}`);
    }
  }
  console.log(`${scene.name}: ${((Date.now() - t) / 1000).toFixed(1)} s`);
}
console.log(`all: ${((Date.now() - started) / 1000).toFixed(1)} s`);

writeFileSync(
  `${out}/index.html`,
  '<!doctype html><meta charset="utf-8"><title>对拍</title>' +
    "<style>body{font:14px sans-serif;margin:16px}img{max-width:100%;border:1px solid #ccc}</style>" +
    scenes
      .map((s) => `<h2>${s.name}：${s.title}</h2>` + variantsOf(s).map((v) => `<p>${file(s, v)}</p><img src="${file(s, v)}">`).join(""))
      .join(""),
);
await browser.close();
if (failed.length) {
  console.log(`failed: ${failed.join(", ")}`);
  process.exit(1);
}
