import { CodeXmlIcon, FileIcon, FileImageIcon, FilePenLineIcon } from "lucide-react";
import { describe, expect, it } from "vitest";

import { fileIcon, isMarkdown, langOf } from "./fileIcon";

describe("fileIcon", () => {
  it("tells images, Markdown, code and the rest apart", () => {
    expect(fileIcon("docs/v2-picker.PNG")).toBe(FileImageIcon);
    expect(fileIcon("README.md")).toBe(FilePenLineIcon);
    expect(fileIcon("buf.gen.yaml")).toBe(CodeXmlIcon);
    expect(fileIcon("server/node/node.go")).toBe(CodeXmlIcon);
    expect(fileIcon("Makefile")).toBe(FileIcon);
    expect(fileIcon("demand.txt")).toBe(FileIcon);
    expect(fileIcon(".gitignore")).toBe(FileIcon);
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
