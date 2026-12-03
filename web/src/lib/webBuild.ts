import { toast } from "~/state/toast";

let told = false;

/**
 * After the hub restarts, tells a page left open that the hub now serves
 * another build, which the code on the page may no longer match. The
 * desktop app serves its own copy of the web client, so its page always matches.
 */
export async function checkWebBuild() {
  // The built bundle this page runs; a page from the Vite dev server has none.
  const entry = document.querySelector('script[type="module"][src^="/assets/"]')?.getAttribute("src");
  if (!entry || told) return;
  const html = await (await fetch("/", { cache: "no-store" })).text();
  if (html.includes(entry)) return;
  told = true;
  toast("Trizano 已更新", "刷新页面以使用新版本", {
    duration: 0,
    actions: [{ label: "刷新", run: () => location.reload() }],
  });
}
