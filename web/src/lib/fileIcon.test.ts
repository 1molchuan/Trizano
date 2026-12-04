import { describe, expect, it } from "vitest";

import { fileIcon, isMarkdown, langOf, setiIconOf } from "./fileIcon";

describe("fileIcon", () => {
  it("resolves Seti icons for extensionless names, extensions, and dark/light themes", () => {
    // Extensionless filenames and dotfiles.
    expect(setiIconOf("Makefile", "dark").id).toBe("_makefile");
    expect(setiIconOf("Dockerfile", "dark").id).toBe("_docker");
    expect(setiIconOf("LICENSE", "dark").id).toBe("_license");
    expect(setiIconOf(".gitignore", "dark").id).toBe("_git");
    expect(setiIconOf(".gitconfig", "dark").id).toBe("_git");
    expect(setiIconOf("unknown", "dark").id).toBe("_default");

    // Extensions and compound extensions.
    expect(setiIconOf("docs/v2-picker.PNG", "dark").id).toBe("_image");
    expect(setiIconOf("README.md", "dark").id).toBe("_info");
    expect(setiIconOf("notes.md", "dark").id).toBe("_markdown");
    expect(setiIconOf("buf.gen.yaml", "dark").id).toBe("_yml");
    expect(setiIconOf("server/node/node.go", "dark").id).toBe("_go2");
    expect(setiIconOf("web/src/app.test.ts", "dark").id).toBe("_typescript_1");
    expect(setiIconOf("web/src/app.tsx", "dark").id).toBe("_react");
    expect(setiIconOf("providers.json", "dark").id).toBe("_json");

    // Dark vs light theme share the glyph and differ in color.
    const darkTs = setiIconOf("review.ts", "dark");
    const lightTs = setiIconOf("review.ts", "light");
    expect(darkTs.id).toBe("_typescript");
    expect(lightTs.id).toBe("_typescript_light");
    expect(darkTs.glyph).toBe(lightTs.glyph);
    expect(darkTs.color).not.toBe(lightTs.color);
    expect(setiIconOf("unknown", "light").id).toBe("_default_light");

    // Stable cached component identity per resolved icon.
    expect(fileIcon("a.go")).toBe(fileIcon("b.go"));
    expect(fileIcon("a.go")).not.toBe(fileIcon("a.ts"));
  });

  it("marks Markdown by extension", () => {
    expect(isMarkdown("docs/a.markdown")).toBe(true);
    expect(isMarkdown("docs/md")).toBe(false);
  });
});

describe("langOf", () => {
  it("reads the language from the extension or the whole name", () => {
    expect(langOf("web/src/main.tsx")).toBe("tsx");
    expect(langOf("include/x.h")).toBe("c");
    expect(langOf("Dockerfile")).toBe("dockerfile");
    expect(langOf("a/Makefile")).toBe("makefile");
    expect(langOf("LICENSE")).toBeUndefined();
    expect(langOf(".gitignore")).toBe("ini");
    expect(langOf("repo/.git/config")).toBe("ini");
    expect(langOf("/home/u/.ssh/config")).toBe("ssh-config");
    expect(langOf("config")).toBeUndefined();
    expect(langOf(".git/COMMIT_EDITMSG")).toBe("git-commit");
    expect(langOf("web/.env.local")).toBe("dotenv");
  });
});
