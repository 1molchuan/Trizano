import { getSchema, Node } from "@tiptap/core";
import Document from "@tiptap/extension-document";
import Paragraph from "@tiptap/extension-paragraph";
import Text from "@tiptap/extension-text";
import { describe, expect, it } from "vitest";

import { docToRaw, rawToDoc, rawToPos, TOKEN_NODE } from "./composerDoc";

const Token = Node.create({ name: TOKEN_NODE, group: "inline", inline: true, atom: true, addAttributes: () => ({ raw: { default: "" } }) });
const schema = getSchema([Document, Paragraph, Text, Token]);

const link = "[#Claude Code](trizano-delegate://n1/claude)";
const raw = `请让 ${link} 看看\n\n[@旧会话](trizano-session://n1/sessions/a)`;
const doc = schema.nodeFromJSON(rawToDoc(raw));

describe("composerDoc", () => {
  it("turns raw text into lines and tokens and back unchanged", () => {
    expect(doc.childCount).toBe(3);
    expect(doc.child(0).child(1).type.name).toBe(TOKEN_NODE);
    expect(docToRaw(doc, 1).text).toBe(raw);
  });

  it("maps raw offsets to positions and back, an offset inside a link to its end", () => {
    const afterLink = 3 + link.length;
    for (const offset of [0, 3, afterLink, afterLink + 3, afterLink + 4, raw.length]) {
      expect(docToRaw(doc, rawToPos(doc, offset)).caret).toBe(offset);
    }
    expect(docToRaw(doc, rawToPos(doc, 5)).caret).toBe(afterLink);
  });
});
