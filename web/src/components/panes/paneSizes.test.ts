import { describe, expect, it } from "vitest";

import { CHAT_MIN, COLUMN_MIN, DOCK_MIN, IDE_CHAT_WIDTH, columnRoom, columnWidths, docks, dragColumn } from "./paneSizes";

const column = (width: number) => ({ id: 0, panes: [], active: "files" as const, width });

describe("docks", () => {
  it("docks one column from DOCK_MIN on, as on a 1280px laptop with the sidebar open", () => {
    expect(docks(1, DOCK_MIN - 1)).toBe(false);
    expect(docks(1, DOCK_MIN)).toBe(true);
    expect(docks(1, 1280 - 256 - 44)).toBe(true);
  });

  it("docks two columns only where each gets COLUMN_MIN beside the chat's CHAT_MIN", () => {
    const least = CHAT_MIN + 2 * (COLUMN_MIN + 1);
    expect(docks(2, least - 1)).toBe(false);
    expect(docks(2, least)).toBe(true);
  });
});

describe("columnWidths", () => {
  it("narrows from the left to leave the chat its room", () => {
    const main = 1400;
    const widths = columnWidths([column(600), column(600)], main);
    expect(widths.reduce((a, b) => a + b, 0)).toBe(columnRoom(2, main));
    expect(widths).toEqual([438, 600]);
  });

  it("gives the files column main minus IDE_CHAT_WIDTH in IDE mode instead of 45%", () => {
    const main = 1440;
    const widths = columnWidths([column(0)], main, true);
    expect(widths).toEqual([main - IDE_CHAT_WIDTH - 1]);
  });

  it("splits the IDE pane width across two columns while keeping chat narrow", () => {
    const main = 1440;
    const widths = columnWidths([column(0), column(0)], main, true);
    expect(widths).toEqual([519, 519]);
    expect(main - widths[0]! - widths[1]! - 2).toBe(IDE_CHAT_WIDTH);

    // On a tighter viewport, both columns keep at least COLUMN_MIN and chat keeps CHAT_MIN.
    const tight = CHAT_MIN + 2 * (COLUMN_MIN + 1);
    expect(columnWidths([column(0), column(0)], tight, true)).toEqual([COLUMN_MIN, COLUMN_MIN]);
  });
});

describe("dragColumn", () => {
  it("widens the second column from the first once the chat is at its least", () => {
    const room = columnRoom(2, 1400); // 1038
    const widths = [538, 500]; // the room is used up
    const next = dragColumn(widths, 1, -100, room);
    expect(next).toEqual([438, 600]);
  });

  it("takes the chat's spare room before the columns to the left", () => {
    const next = dragColumn([300, 300], 1, -100, 1000);
    expect(next).toEqual([300, 400]);
    expect(dragColumn([400, 400], 1, -500, 1000)).toEqual([COLUMN_MIN, 400 + 200 + 80]);
  });

  it("stops widening when every column to the left is at its least", () => {
    expect(dragColumn([COLUMN_MIN, 500], 1, -200, COLUMN_MIN + 500)).toEqual([COLUMN_MIN, 500]);
  });

  it("widens the first column only into the chat's room", () => {
    expect(dragColumn([400, 400], 0, -300, 1000)).toEqual([600, 400]);
  });

  it("narrows down to COLUMN_MIN and gives the room back", () => {
    expect(dragColumn([400, 400], 1, 500, 1000)).toEqual([400, COLUMN_MIN]);
  });
});
