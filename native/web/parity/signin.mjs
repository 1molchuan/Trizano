// Signs a browser in to the hub up.sh started: pairs a virtual passkey on the
// web page, has trizano-carbon approve the pairing, and keeps the cookie as
// Playwright's storage state in <work>/signin.json, which the web client and
// the native one at /native/, of the same origin, both take.
//
//   PLAYWRIGHT_CORE=<dir> node signin.mjs <work>
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";

const work = process.argv[2];
const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_CORE);
const hub = `http://localhost:${readFileSync(`${work}/port`, "utf8").trim()}`;

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM ?? "/usr/bin/chromium", args: ["--no-sandbox"] });
const context = await browser.newContext();
const page = await context.newPage();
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

await page.goto(hub);
await page.getByRole("button", { name: "配对这台设备" }).click();
const paired = page.waitForResponse((r) => r.url().endsWith(".AuthService/FinishPairing"));
await page.getByRole("button", { name: "创建 passkey 并请求批准" }).click();
if ((await paired).status() !== 200) throw new Error("the passkey did not pair");
// The page tells the command that approves it.
const code = (await page.locator("code", { hasText: "trizano-carbon approve" }).textContent()).match(/\d{6}/)[0];
const watching = page.waitForResponse((r) => r.url().endsWith(".EventService/Watch"));
execFileSync(`${work}/bin/trizano-carbon`, ["approve", "--data", `${work}/state/data`, code]);
await watching;
await context.storageState({ path: `${work}/signin.json` });
await browser.close();
