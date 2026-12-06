const PREFIX = "[trizano:guard]";
const READONLY_TOOLS = new Set(["read", "grep", "find", "ls"]);
const WRITE_TOOLS = new Set(["edit", "write"]);

export default function (pi) {
  const mode = process.env.TRIZANO_PI_MODE;
  if (mode !== "ask" && mode !== "read-only") return;
  pi.on("tool_call", async (event, ctx) => {
    const name = event.toolName;
    if (READONLY_TOOLS.has(name)) return;
    if (mode === "read-only" && WRITE_TOOLS.has(name)) {
      return { block: true, reason: "Read-only mode" };
    }
    const payload = JSON.stringify({
      toolCallId: event.toolCallId,
      toolName: name,
      input: event.input,
    });
    const ok = await ctx.ui.confirm(PREFIX, payload);
    if (!ok) {
      return {
        block: true,
        reason: mode === "read-only" ? "Blocked in read-only mode" : "Denied by user",
      };
    }
  });
}
