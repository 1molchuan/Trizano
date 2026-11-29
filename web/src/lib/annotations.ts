export interface TextAnnotation {
  id: string;
  itemId: string;
  quote: string;
  note: string;
}

/** Short single-line excerpt for numbered annotation chips. */
export function annotationExcerpt(quote: string, maxChars = 42): string {
  const flat = quote.replace(/\s+/g, " ").trim();
  if (flat.length <= maxChars) return flat;
  return `${flat.slice(0, maxChars - 1)}…`;
}

/**
 * Formats attached quotes/annotations cleanly ahead of the user's message so
 * agents see exact excerpts and per-quote instructions.
 */
export function formatAnnotationsForPrompt(annotations: TextAnnotation[], userText: string): string {
  const trimmed = userText.trim();
  if (annotations.length === 0) return trimmed;
  const blocks = annotations.map((a, idx) => {
    const quoted = a.quote
      .trim()
      .split("\n")
      .map((line) => `> ${line}`)
      .join("\n");
    const header = annotations.length > 1 ? `[引用 #${idx + 1}]` : "[引用]";
    const note = a.note.trim();
    return note ? `${header}\n${quoted}\n批注：${note}` : `${header}\n${quoted}`;
  });
  const body = blocks.join("\n\n");
  return trimmed ? `${body}\n\n${trimmed}` : body;
}
