import { describe, expect, it } from "vitest";

import { agentsTarget, ideLink, idePlace, ideSearch, lastAgentsPage, rememberAgentsPage } from "./route";

describe("idePlace", () => {
  it("reads the node, the workspace and the panel's session from /ide/$node/$workspace?session=", () => {
    expect(idePlace({ node: "mac", workspace: "w1" }, ideSearch({ session: "s1" }))).toEqual({
      nodeId: "mac",
      workspace: "workspaces/w1",
      session: "sessions/s1",
    });
  });

  it("has no session without the parameter, or with one that is not a string", () => {
    expect(idePlace({ node: "mac", workspace: "w1" }, ideSearch({})).session).toBeUndefined();
    expect(ideSearch({ session: 3 })).toEqual({});
  });

  it("is what ideLink leads to", () => {
    const link = ideLink("mac", "workspaces/w1", "sessions/s1");
    expect(idePlace(link.params, link.search)).toEqual({ nodeId: "mac", workspace: "workspaces/w1", session: "sessions/s1" });
    expect(ideLink("mac", "workspaces/w1").search).toEqual({});
  });
});

describe("agentsTarget", () => {
  const place = { nodeId: "mac", workspace: "workspaces/w1" };

  it("goes to the conversation the agent panel shows", () => {
    expect(agentsTarget({ ...place, session: "sessions/s2" }, "/s/mac/s1")).toBe("/s/mac/s2");
  });

  it("goes back to the page the window was entered from when the panel shows no conversation", () => {
    expect(agentsTarget({ ...place, session: undefined }, "/s/mac/s1")).toBe("/s/mac/s1");
    expect(agentsTarget(undefined, "/machines")).toBe("/machines");
  });

  it("remembers the Agents window's pages as the one entered from, not the IDE window's own", () => {
    rememberAgentsPage("/s/mac/s1");
    rememberAgentsPage("/ide/mac/w1?session=s1");
    rememberAgentsPage("/ide");
    expect(lastAgentsPage()).toBe("/s/mac/s1");
  });

  it("goes home when the window was opened directly", () => {
    expect(agentsTarget(undefined, undefined)).toBe("/");
    expect(agentsTarget({ ...place, session: undefined }, undefined)).toBe("/");
  });
});
