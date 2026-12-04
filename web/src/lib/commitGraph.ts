// Incremental swimlane layout for a topologically ordered commit list
// (children before parents, e.g. git log --date-order). Pure and DOM-free so
// later pages continue seamlessly from the previous page's GraphState.

export interface GraphCommit {
  readonly sha: string;
  readonly parents: readonly string[];
}

export interface GraphState {
  /** Active lanes below the last laid-out row; each holds the parent sha it awaits, or null when free. */
  readonly lanes: readonly (string | null)[];
}

export interface GraphRow {
  readonly sha: string;
  /** Column of this commit's node, also its stable color slot. */
  readonly col: number;
  readonly color: number;
  /** Minimum column count needed to draw this row's node and edges. */
  readonly columns: number;
  /** Vertical lanes continuing from top to bottom without touching this commit. */
  readonly passThrough: readonly { readonly col: number; readonly color: number }[];
  /** Edges entering this commit's node from the top edge (fromCol === col is vertical). */
  readonly incoming: readonly { readonly fromCol: number; readonly color: number }[];
  /** Edges leaving this commit's node to the bottom edge (toCol === col is vertical). */
  readonly outgoing: readonly { readonly toCol: number; readonly color: number }[];
}

export interface GraphLayout {
  readonly rows: GraphRow[];
  readonly state: GraphState;
}

export const LANE_COLORS = [
  "#3b82f6",
  "#10b981",
  "#f59e0b",
  "#8b5cf6",
  "#ec4899",
  "#06b6d4",
  "#f97316",
  "#84cc16",
] as const;

export function laneColor(slot: number): string {
  return LANE_COLORS[slot % LANE_COLORS.length]!;
}

function allocSlot(lanes: (string | null)[]): number {
  const free = lanes.indexOf(null);
  return free !== -1 ? free : lanes.length;
}

/**
 * Lays out commits into fixed-slot swimlanes in one linear pass.
 *
 * - First parent reuses the commit's column so trunks stay straight.
 * - Additional parents of a merge reuse an existing waiting slot or open a new one.
 * - Multiple lanes awaiting the same commit converge into its first matching slot and free the rest.
 * - Colors are stably assigned by slot index.
 * - Passing the previous page's state produces the exact same rows and state as laying out all commits at once.
 */
export function layoutCommits(commits: readonly GraphCommit[], prev?: GraphState): GraphLayout {
  const lanes: (string | null)[] = prev ? [...prev.lanes] : [];
  const rows: GraphRow[] = [];

  for (const commit of commits) {
    const matching: number[] = [];
    const passThrough: { col: number; color: number }[] = [];
    for (let i = 0; i < lanes.length; i++) {
      const target = lanes[i];
      if (target === null) continue;
      if (target === commit.sha) matching.push(i);
      else passThrough.push({ col: i, color: i });
    }

    const col = matching.length > 0 ? matching[0]! : allocSlot(lanes);
    const incoming = matching.map((m) => ({ fromCol: m, color: m }));
    for (const m of matching) lanes[m] = null;

    const outgoing: { toCol: number; color: number }[] = [];
    if (commit.parents.length > 0) {
      lanes[col] = commit.parents[0]!;
      outgoing.push({ toCol: col, color: col });

      for (let p = 1; p < commit.parents.length; p++) {
        const parent = commit.parents[p]!;
        let slot = lanes.indexOf(parent);
        if (slot === -1) {
          slot = allocSlot(lanes);
          lanes[slot] = parent;
        }
        if (!outgoing.some((e) => e.toCol === slot)) {
          outgoing.push({ toCol: slot, color: slot });
        }
      }
    } else if (col < lanes.length) {
      lanes[col] = null;
    }

    let maxCol = col;
    for (const l of passThrough) if (l.col > maxCol) maxCol = l.col;
    for (const l of incoming) if (l.fromCol > maxCol) maxCol = l.fromCol;
    for (const l of outgoing) if (l.toCol > maxCol) maxCol = l.toCol;

    while (lanes.length > 0 && lanes[lanes.length - 1] === null) lanes.pop();

    rows.push({
      sha: commit.sha,
      col,
      color: col,
      columns: maxCol + 1,
      passThrough,
      incoming,
      outgoing,
    });
  }

  return { rows, state: { lanes } };
}
