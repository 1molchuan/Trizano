import type { JSONContent } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";

import { parseDelegationSegments } from "~/lib/delegationTokens";

/** The editor node a delegation or session link becomes; it holds the link's markdown as is. */
export const TOKEN_NODE = "delegationToken";

const rawOf = (child: PMNode): string => (child.isText ? child.text! : (child.attrs.raw as string));

/** The composer document for raw text: a paragraph per line, its delegation and session links as token nodes. */
export function rawToDoc(text: string): JSONContent {
  return {
    type: "doc",
    content: text.split("\n").map((line) => ({
      type: "paragraph",
      content: parseDelegationSegments(line).map((seg) =>
        seg.kind === "text" ? { type: "text", text: seg.text } : { type: TOKEN_NODE, attrs: { raw: seg.raw } },
      ),
    })),
  };
}

/** The raw text of doc, and where its position pos falls in that text. */
export function docToRaw(doc: PMNode, pos: number): { text: string; caret: number } {
  let text = "";
  let caret = 0;
  doc.forEach((para, offset, i) => {
    if (i > 0) text += "\n";
    let at = offset + 1;
    if (pos >= at) caret = text.length;
    para.forEach((child) => {
      const raw = rawOf(child);
      if (pos > at) caret = text.length + (child.isText ? Math.min(pos - at, raw.length) : raw.length);
      text += raw;
      at += child.nodeSize;
    });
  });
  return { text, caret };
}

/** The document position for an offset of doc's raw text; one inside a link lands after its token. */
export function rawToPos(doc: PMNode, caret: number): number {
  let rest = caret;
  let offset = 0;
  for (let i = 0; i < doc.childCount; i++) {
    const para = doc.child(i);
    let pos = offset + 1;
    for (let j = 0; j < para.childCount; j++) {
      const child = para.child(j);
      const len = rawOf(child).length;
      if (rest <= len) return child.isText ? pos + rest : pos + (rest > 0 ? 1 : 0);
      rest -= len;
      pos += child.nodeSize;
    }
    if (rest === 0) return pos;
    rest -= 1; // the newline between paragraphs
    offset += para.nodeSize;
  }
  return doc.content.size - 1;
}
