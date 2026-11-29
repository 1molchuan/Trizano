// Subsequence matching with the node's scoring (server/node/files/fuzzy.go):
// characters that run on, start a word or lie after the last "/" score higher.

const CHAR = 1;
const CONSECUTIVE = 4;
const BOUNDARY = 3;
const FILE_NAME = 2;

export interface FuzzyMatch {
  score: number;
  /** Indexes into the text of the matched characters, ascending. */
  positions: number[];
}

const isLower = (c: string) => c !== c.toUpperCase() && c === c.toLowerCase();
const isUpper = (c: string) => c !== c.toLowerCase() && c === c.toUpperCase();

/** Whether query, ignoring case and spaces, is a subsequence of text, and how well it matches. */
export function fuzzyMatch(query: string, text: string): FuzzyMatch | null {
  const q = query.replace(/\s+/g, "").toLowerCase();
  const t = text.toLowerCase();
  // The match ending last starts where the characters lie latest, which keeps them in the file name when they can be.
  let i = q.length - 1;
  let start = t.length - 1;
  for (; start >= 0 && i >= 0; start--) if (t[start] === q[i]) i--;
  if (i >= 0) return null;

  const name = text.lastIndexOf("/") + 1;
  const positions: number[] = [];
  let score = 0;
  let prev = -2;
  for (let j = start + 1, k = 0; k < q.length; j++) {
    if (t[j] !== q[k]) continue;
    score += CHAR;
    if (j === prev + 1) score += CONSECUTIVE;
    if (j === 0 || "/-_. ".includes(text[j - 1]!) || (isLower(text[j - 1]!) && isUpper(text[j]!))) score += BOUNDARY;
    if (j >= name) score += FILE_NAME;
    positions.push(j);
    prev = j;
    k++;
  }
  return { score, positions };
}
