import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { NodeSchema } from "@molchuan/proto/hub/v1/node";
import { TerminalSchema, TerminalState } from "@molchuan/proto/node/v1/terminal";
import { ProjectScriptSchema, WorkspaceSchema } from "@molchuan/proto/node/v1/workspace";

import { usePanes } from "~/state/panes";
import { useAppStore } from "~/state/store";

import { runScript } from "./scripts";

const createTerminal = vi.hoisted(() => vi.fn());
vi.mock("~/rpc/client", () => ({ nodeApi: () => ({ terminals: { createTerminal } }) }));

const workspace = create(WorkspaceSchema, { name: "workspaces/w" });
const script = create(ProjectScriptSchema, { id: "dev", name: "开发" });
const terminal = (name: string, state: TerminalState, script = "dev") =>
  create(TerminalSchema, { name, workspace: "workspaces/w", script, state });

function withTerminals(...terminals: ReturnType<typeof terminal>[]) {
  useAppStore.setState({
    nodes: {
      n1: {
        node: create(NodeSchema, { name: "nodes/n1" }),
        agents: [],
        workspaces: {},
        sessions: {},
        terminals: Object.fromEntries(terminals.map((t) => [t.name, t])),
        browserTabs: {},
        tasks: {},
        settings: undefined,
      },
    },
  });
}

describe("runScript", () => {
  // The panes are saved on a timer, to a localStorage these tests do without.
  beforeEach(() => void vi.useFakeTimers());

  it("shows the script's running terminal", async () => {
    withTerminals(
      terminal("terminals/a", TerminalState.EXITED),
      terminal("terminals/b", TerminalState.RUNNING),
      terminal("terminals/c", TerminalState.RUNNING, "test"),
    );
    await runScript("n1", "n1/sessions/s", workspace, script);
    expect(createTerminal).not.toHaveBeenCalled();
    expect(usePanes.getState().terminals["n1/workspaces/w"]).toBe("terminals/b");
    expect(usePanes.getState().layouts["n1/sessions/s"]!.columns[0]!.panes).toEqual(["terminal"]);
  });

  it("starts the script in a new terminal when none runs it", async () => {
    withTerminals(terminal("terminals/a", TerminalState.EXITED));
    createTerminal.mockResolvedValue({ terminal: terminal("terminals/d", TerminalState.RUNNING) });
    await runScript("n1", "n1/sessions/s", workspace, script);
    expect(createTerminal).toHaveBeenCalledWith({ workspace: "workspaces/w", script: "dev" });
    expect(usePanes.getState().terminals["n1/workspaces/w"]).toBe("terminals/d");
  });
});
