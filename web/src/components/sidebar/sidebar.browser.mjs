// Run from web with node --test and PLAYWRIGHT_CORE set as in the parity bench.
import assert from "node:assert/strict";
import { resolve } from "node:path";
import { createRequire } from "node:module";
import { after, before, test } from "node:test";
import { createServer } from "vite";

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_CORE);
let browser;
let server;

// Mount the real sidebar and router with an in-memory node and session service.
const fixture = `
import React from "react";
import { createRoot } from "react-dom/client";
import { createRootRoute, createRouter, RouterProvider } from "@tanstack/react-router";
import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { NodeSchema, NodeState } from "@trizano/proto/hub/v1/node";
import { WorkspaceSchema } from "@trizano/proto/node/v1/workspace";
import { SessionSchema, SessionState } from "@trizano/proto/node/v1/session";
import { SidebarProvider } from "~/components/ui/sidebar";
import { HintHost } from "~/components/ui/hint";
import { SidebarList } from "~/components/sidebar/SidebarList";
import { SidebarFooter } from "~/components/sidebar/SidebarFooter";
import { useAppStore } from "~/state/store";
import { putSession } from "~/state/sync";
import { nodeApi } from "~/rpc/client";
import { setSetting } from "~/lib/settings";
import "~/index.css";

setSetting("sidebarGroup", "workspace");
const ws = create(WorkspaceSchema, {name: "workspaces/w", title: "项目甲", createTime: timestampFromMs(0)});
const sessions = {};
for (const [title, age] of [["甲会话", 1], ["乙会话", 2], ["丙会话", 9], ["丁会话", 10]]) {
  const name = "sessions/" + age;
  const time = timestampFromMs(Date.now() - age * 86400000);
  sessions[name] = create(SessionSchema, {name, title, workspace: ws.name, agent: "claude", state: SessionState.IDLE, createTime: time, updateTime: time});
}
const node = create(NodeSchema, {name: "nodes/a", title: "本机", state: NodeState.ONLINE});
useAppStore.setState({nodeOrder: ["a"], nodes: {a: {node, workspaces: {[ws.name]: ws}, sessions, agents: [], terminals: {}, tasks: {}, browserTabs: {}, rateLimits: {}}}});
window.activate = () => putSession("a", {...sessions["sessions/2"], title: "乙会话更新", updateTime: timestampFromMs(Date.now())});
nodeApi("a").sessions.updateSession = async ({name, archived}) => ({
  session: {...sessions[name], archiveTime: archived ? timestampFromMs(Date.now()) : undefined}
});
const routeTree = createRootRoute({component: () =>
  <HintHost><SidebarProvider><div className="flex h-screen w-64 flex-col">
    <SidebarList /><SidebarFooter />
  </div></SidebarProvider></HintHost>
});
createRoot(document.body).render(<RouterProvider router={createRouter({routeTree})} />);
`;

before(async () => {
  const entry = resolve("src/sidebar-fixture.tsx");
  server = await createServer({
    server: { host: "127.0.0.1", port: 47982, strictPort: false, hmr: false },
    plugins: [{
      name: "sidebar-fixture",
      resolveId(id) { if (id === "/sidebar-fixture.jsx") return entry; },
      load(id) { if (id === entry) return fixture; },
    }],
  });
  await server.listen();
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM || "/usr/bin/chromium" });
});

after(async () => {
  await browser.close();
  await server.close();
});

async function open(t) {
  const page = await browser.newPage();
  t.after(() => page.close());
  page.setDefaultTimeout(12000);
  page.on("pageerror", (error) => console.error(error));
  const url = server.resolvedUrls.local[0];
  await page.route("**/nodes/**", (route) => route.abort());
  await page.route("**/trizano.hub.**", (route) => route.abort());
  await page.route(url, (route) => route.fulfill({ contentType: "text/html", body: '<body><script type="module" src="/sidebar-fixture.jsx"></script></body>' }));
  await page.goto(url);
  await page.getByText("甲会话", { exact: true }).waitFor();
  return page;
}

test("activity holds the hovered list until the mouse leaves", async (t) => {
  const page = await open(t);
  const first = page.getByText("甲会话", { exact: true });
  await first.hover();
  await page.evaluate(() => window.activate());
  const updated = page.getByText("乙会话更新", { exact: true });
  await updated.waitFor();
  assert.ok((await first.boundingBox()).y < (await updated.boundingBox()).y);
  await page.mouse.move(800, 200);
  await page.waitForFunction(() => document.body.innerText.indexOf("乙会话更新") < document.body.innerText.indexOf("甲会话"));
});

test("workspace context menu archives inactive sessions and undoes the batch", async (t) => {
  const page = await open(t);
  await page.getByText("项目甲", { exact: true }).click({ button: "right" });
  await page.getByText("归档 7 天没动静的会话…").click();
  await page.getByRole("button", { name: "归档 2 个会话" }).click();
  const undo = page.getByRole("button", { name: "撤销", exact: true });
  await undo.waitFor();
  const old = page.getByText(/^[丙丁]会话$/);
  assert.equal(await old.count(), 0);
  await undo.click();
  await old.nth(1).waitFor();
});
