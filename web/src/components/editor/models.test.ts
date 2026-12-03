import { describe, expect, it, vi } from "vitest";

const writeFile = vi.fn();
vi.mock("~/rpc/client", () => ({ nodeApi: () => ({ files: { writeFile } }) }));

import { ModelPool, type TextModelLike } from "./models";

/** Minimal fake model tracking undoable alternativeVersionId just like Monaco's ITextModel. */
class FakeModel implements TextModelLike {
  private stack: { value: string; altVersion: number }[];
  private index = 0;
  private nextAltVersion = 1;
  private listeners = new Set<() => void>();
  disposed = false;

  constructor(initial: string) {
    this.stack = [{ value: initial, altVersion: this.nextAltVersion }];
  }

  getValue(): string {
    return this.stack[this.index]!.value;
  }

  setValue(value: string): void {
    this.stack = [{ value, altVersion: ++this.nextAltVersion }];
    this.index = 0;
    this.notify();
  }

  edit(value: string): void {
    this.stack = this.stack.slice(0, this.index + 1);
    this.stack.push({ value, altVersion: ++this.nextAltVersion });
    this.index = this.stack.length - 1;
    this.notify();
  }

  undo(): void {
    if (this.index === 0) return;
    this.index--;
    this.notify();
  }

  getAlternativeVersionId(): number {
    return this.stack[this.index]!.altVersion;
  }

  onDidChangeContent(listener: () => void) {
    this.listeners.add(listener);
    return {
      dispose: () => {
        this.listeners.delete(listener);
      },
    };
  }

  dispose(): void {
    this.disposed = true;
    this.listeners.clear();
  }

  private notify() {
    for (const listener of this.listeners) listener();
  }
}

describe("ModelPool dirty tracking", () => {
  it("marks dirty on edit, clean after undoing back, and clean after saving", async () => {
    writeFile.mockReset().mockResolvedValue({ sha256: "sha-2" });
    const pool = new ModelPool<FakeModel>();
    const model = new FakeModel("hello\n");

    pool.register({
      nodeId: "node-1",
      workspace: "workspaces/w1",
      wsKey: "node-1:workspaces/w1",
      path: "src/app.ts",
      model,
      sha256: "sha-1",
    });

    expect(pool.isDirty("node-1:workspaces/w1", "src/app.ts")).toBe(false);
    expect(pool.dirtyPaths("node-1:workspaces/w1")).toEqual([]);

    // Editing marks the model dirty.
    model.edit("hello world\n");
    expect(pool.isDirty("node-1:workspaces/w1", "src/app.ts")).toBe(true);
    expect(pool.dirtyPaths("node-1:workspaces/w1")).toEqual(["src/app.ts"]);

    // Undoing back to the saved version clears dirty.
    model.undo();
    expect(pool.isDirty("node-1:workspaces/w1", "src/app.ts")).toBe(false);
    expect(pool.dirtyPaths("node-1:workspaces/w1")).toEqual([]);

    // Editing again and saving writes to the node and clears dirty.
    model.edit("hello saved\n");
    expect(pool.isDirty("node-1:workspaces/w1", "src/app.ts")).toBe(true);

    await pool.save("node-1:workspaces/w1", "src/app.ts");
    expect(writeFile).toHaveBeenCalledWith({
      workspace: "workspaces/w1",
      path: "src/app.ts",
      text: "hello saved\n",
      expectedSha256: "sha-1",
      force: false,
    });
    expect(pool.isDirty("node-1:workspaces/w1", "src/app.ts")).toBe(false);
    expect(pool.dirtyPaths("node-1:workspaces/w1")).toEqual([]);
  });
});
