// Signs the browser build in to a hub that serves it at /native/, in headless
// Chromium with a virtual passkey authenticator: pairs, has the owner approve,
// reloads into the app on the cookie, and signs in again with the passkey once
// the cookie is gone. Each step leaves a screenshot in <out>. Run by hand:
//
//   PLAYWRIGHT_CORE=<dir of playwright-core> [CHROMIUM=/usr/bin/chromium] \
//     node signin.mjs http://localhost:<port> <trizano-carbon> <hub data dir> <out>
//
// The page is drawn on a canvas, so the steps go by the keyboard, and the
// script follows them by the calls the page makes.
import { execFileSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import { createRequire } from "node:module";

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_CORE);
const [hub, carbon, data, out] = process.argv.slice(2);
mkdirSync(out, { recursive: true });

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM ?? "/usr/bin/chromium", args: ["--no-sandbox"] });
const context = await browser.newContext({ viewport: { width: 1200, height: 800 } });
const page = await context.newPage();
page.on("pageerror", (e) => console.log("pageerror:", String(e)));
const cdp = await context.newCDPSession(page);
await cdp.send("WebAuthn.enable");
await cdp.send("WebAuthn.addVirtualAuthenticator", {
  options: {
    protocol: "ctap2",
    transport: "internal",
    hasResidentKey: true,
    hasUserVerification: true,
    isUserVerified: true,
    automaticPresenceSimulation: true,
  },
});

// call waits for the page's call of a hub method, and returns its status; 30 s
// outlasts loading the WebAssembly, and AwaitPairing's 25 s.
const call = async (method) => (await page.waitForResponse((r) => r.url().endsWith(method), { timeout: 30_000 })).status();
// settle lets a frame or two draw what the last call changed.
const settle = () => page.waitForTimeout(800);
const shot = async (name) => {
  await settle();
  await page.screenshot({ path: `${out}/${name}.png` });
  console.log("step:", name);
};
const keys = async (...names) => {
  for (const k of names) await page.keyboard.press(k);
};
// load opens the page and returns the status of its first question to the hub.
const load = async (go) => {
  const me = call(".AuthService/Me");
  await go();
  return me;
};
// app waits for the app's event stream, which starts once the browser is in.
const app = () => call(".EventService/Watch");

if ((await load(() => page.goto(`${hub}/native/`))) !== 401) throw new Error("a new browser is signed in");
await shot("1-sign-in");

// Tab to 配对这台设备, the second button.
await keys("Tab", "Tab", "Enter");
await shot("2-naming");

// Tab past the device's name to 创建 passkey 并请求批准.
const finished = call(".AuthService/FinishPairing");
await keys("Tab", "Tab", "Enter");
if ((await finished) !== 200) throw new Error("the passkey did not pair");
await shot("3-code");

const code = execFileSync(carbon, ["pairings", "--data", data], { encoding: "utf8" }).match(/^(\d{6})\s.*\btrue\b/m)[1];
const entered = app();
execFileSync(carbon, ["approve", "--data", data, code]);
await entered;
await shot("4-paired");

const again = app();
if ((await load(() => page.reload())) !== 200) throw new Error("the cookie did not sign the reload in");
await again;
await shot("5-reloaded");

await context.clearCookies();
if ((await load(() => page.reload())) !== 401) throw new Error("signed in with the cookie gone");
await shot("6-signed-out");

// Tab to 用 passkey 登录, the first button.
const back = app();
await keys("Tab", "Enter");
await back;
await shot("7-passkey-login");

await browser.close();
