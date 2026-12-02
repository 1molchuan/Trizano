import { describe, expect, it } from "vitest";

import { isWithin, pathCrumbs } from "./paths";

describe("isWithin", () => {
  it("takes the directory itself and what lies inside it", () => {
    expect(isWithin("/home/me", "/home/me")).toBe(true);
    expect(isWithin("/home/me/app", "/home/me")).toBe(true);
    expect(isWithin("/home/me/app", "/")).toBe(true);
    expect(isWithin("C:/Users", "C:/")).toBe(true);
  });

  it("does not take a sibling that only starts with the same letters", () => {
    expect(isWithin("/home/meadow", "/home/me")).toBe(false);
    expect(isWithin("/home", "/home/me")).toBe(false);
    expect(isWithin("D:/Users", "C:/")).toBe(false);
  });
});

describe("pathCrumbs", () => {
  it("leads from the root on Unix", () => {
    expect(pathCrumbs("/", false)).toEqual([{ label: "/", path: "/" }]);
    expect(pathCrumbs("/home/me", false)).toEqual([
      { label: "/", path: "/" },
      { label: "home", path: "/home" },
      { label: "me", path: "/home/me" },
    ]);
  });

  it("leads from the drives through the drive's root on Windows", () => {
    expect(pathCrumbs("/", true)).toEqual([{ label: "此电脑", path: "/" }]);
    expect(pathCrumbs("C:/", true)).toEqual([
      { label: "此电脑", path: "/" },
      { label: "C:", path: "C:/" },
    ]);
    expect(pathCrumbs("C:/Users/me", true)).toEqual([
      { label: "此电脑", path: "/" },
      { label: "C:", path: "C:/" },
      { label: "Users", path: "C:/Users" },
      { label: "me", path: "C:/Users/me" },
    ]);
  });

  it("takes a network share as a drive", () => {
    expect(pathCrumbs("//nas/projects/app", true)).toEqual([
      { label: "此电脑", path: "/" },
      { label: "//nas/projects", path: "//nas/projects/" },
      { label: "app", path: "//nas/projects/app" },
    ]);
  });
});
