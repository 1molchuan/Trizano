import type { UploadedAttachment } from "~/lib/uploads";

export interface WebAnnotationRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface WebAnnotationElement {
  tag: string;
  text: string;
  selector: string;
  component: string;
  source: string;
}

export interface WebAnnotation {
  id: string;
  tabName: string;
  url: string;
  viewportWidth: number;
  viewportHeight: number;
  dpr: number;
  bounds: WebAnnotationRect;
  /** Set for point-click element annotations; omitted for region drag annotations. */
  element?: WebAnnotationElement;
  ancestorSelector: string;
  items: WebAnnotationElement[];
  comment: string;
  attachment?: UploadedAttachment;
  includeScreenshot: boolean;
}

function formatDpr(dpr: number): string {
  const rounded = Math.round((dpr > 0 ? dpr : 1) * 100) / 100;
  return `${rounded}x`;
}

function meaningfulAncestor(selector: string): string {
  const s = selector.trim();
  const lower = s.toLowerCase();
  if (lower === "body" || lower === "html") return "";
  return s;
}

/**
 * Formats pending web annotations into the structured prompt block sent to
 * agents, paired with any screenshots that remain enabled.
 */
export function formatWebAnnotationsForPrompt(
  annotations: WebAnnotation[],
  userText: string,
): { text: string; attachments: UploadedAttachment[] } {
  const trimmed = userText.trim();
  if (annotations.length === 0) {
    return { text: trimmed, attachments: [] };
  }

  const attachments: UploadedAttachment[] = [];
  const sections: string[] = [];
  let lastHeader = "";
  let currentEntries: string[] = [];

  const flushSection = () => {
    if (!lastHeader) return;
    sections.push(`${lastHeader}\n\n${currentEntries.join("\n\n")}`);
    currentEntries = [];
  };

  annotations.forEach((ann, idx) => {
    const header = `[网页批注] ${ann.url} (${ann.viewportWidth}×${ann.viewportHeight}@${formatDpr(ann.dpr)})`;
    if (header !== lastHeader) {
      flushSection();
      lastHeader = header;
    }

    let imgSuffix = "";
    if (ann.includeScreenshot && ann.attachment) {
      attachments.push(ann.attachment);
      imgSuffix = `（见附图 #${attachments.length}）`;
    }

    const lines: string[] = [];
    if (ann.element) {
      const el = ann.element;
      const textPart = el.text ? ` "${el.text}"` : "";
      lines.push(`#${idx + 1} <${el.tag}>${textPart}${imgSuffix}`);
      if (el.source) {
        lines.push(`- 源码：${el.source}${el.component ? ` (${el.component})` : ""}`);
      } else if (el.component) {
        lines.push(`- 组件：${el.component}`);
      }
      if (el.selector) {
        lines.push(`- 选择器：${el.selector}`);
      }
    } else {
      const w = Math.round(ann.bounds.width);
      const h = Math.round(ann.bounds.height);
      lines.push(`#${idx + 1} [框选区域 ${w}×${h}]${imgSuffix}`);
      const itemSummary = ann.items
        .map((item) => (item.text ? `${item.tag} "${item.text}"` : item.tag))
        .join("、");
      const ancestor = meaningfulAncestor(ann.ancestorSelector);
      if (ancestor && itemSummary) {
        lines.push(`- 命中：${ancestor}（${itemSummary}）`);
      } else if (ancestor) {
        lines.push(`- 命中：${ancestor}`);
      } else if (itemSummary) {
        lines.push(`- 命中：${itemSummary}`);
      }
    }

    const comment = ann.comment.trim();
    if (comment) {
      lines.push(`- 意见：${comment}`);
    }
    currentEntries.push(lines.join("\n"));
  });
  flushSection();

  const body = sections.join("\n\n");
  return {
    text: trimmed ? `${body}\n\n${trimmed}` : body,
    attachments,
  };
}
