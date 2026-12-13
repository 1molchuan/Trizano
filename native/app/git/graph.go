package git

import "slices"

// GraphCommit is a commit of the list to lay out: its sha and its parents'.
type GraphCommit struct {
	SHA     string
	Parents []string
}

// GraphState is what carries a layout over to the next page of commits.
type GraphState struct {
	// Lanes are the active lanes below the last laid-out row; each holds the
	// parent sha it awaits, or is "" (the web's null) when free.
	Lanes []string
}

// Lane is a vertical line of a row, by column and color slot.
type Lane struct{ Col, Color int }

// GraphRow is the layout of one commit.
type GraphRow struct {
	SHA string
	// Col is the column of this commit's node, also its stable color slot.
	Col   int
	Color int
	// Columns is the minimum column count needed to draw this row's node and edges.
	Columns int
	// PassThrough are the vertical lanes continuing from top to bottom without touching this commit.
	PassThrough []Lane
	// Incoming are the edges entering this commit's node from the top edge
	// (FromCol == Col is vertical).
	Incoming []Edge
	// Outgoing are the edges leaving this commit's node to the bottom edge
	// (ToCol == Col is vertical).
	Outgoing []Edge
}

// Edge is a line from a column of a row's top or bottom edge to its node; its
// color is that of the column it starts or ends in.
type Edge struct{ Col, Color int }

// GraphLayout is the rows of a page of commits and the state after them.
type GraphLayout struct {
	Rows  []GraphRow
	State GraphState
}

// LaneColors are the colors the lanes take by slot, as the page draws them.
var LaneColors = [...]string{"#3b82f6", "#10b981", "#f59e0b", "#8b5cf6", "#ec4899", "#06b6d4", "#f97316", "#84cc16"}

// LaneColor is the color of a color slot.
func LaneColor(slot int) string { return LaneColors[slot%len(LaneColors)] }

// allocSlot is the first free lane, else a new one at the end.
func allocSlot(lanes []string) int {
	if free := slices.Index(lanes, ""); free != -1 {
		return free
	}
	return len(lanes)
}

// LayoutCommits lays out commits, which come topologically ordered (children
// before parents, as git log --date-order gives them), into fixed-slot
// swimlanes in one linear pass.
//
//   - The first parent reuses the commit's column so trunks stay straight.
//   - Additional parents of a merge reuse an existing waiting slot or open a new one.
//   - Multiple lanes awaiting the same commit converge into its first matching slot and free the rest.
//   - Colors are stably assigned by slot index.
//   - Passing the previous page's state produces the exact same rows and state as laying out all commits at once.
func LayoutCommits(commits []GraphCommit, prev *GraphState) GraphLayout {
	var lanes []string
	if prev != nil {
		lanes = slices.Clone(prev.Lanes)
	}
	rows := make([]GraphRow, 0, len(commits))

	for _, commit := range commits {
		var matching []int
		var passThrough []Lane
		for i, target := range lanes {
			switch target {
			case "":
			case commit.SHA:
				matching = append(matching, i)
			default:
				passThrough = append(passThrough, Lane{i, i})
			}
		}

		var col int
		if len(matching) > 0 {
			col = matching[0]
		} else {
			col = allocSlot(lanes)
		}
		var incoming []Edge
		for _, m := range matching {
			incoming = append(incoming, Edge{m, m})
			lanes[m] = ""
		}

		var outgoing []Edge
		if len(commit.Parents) > 0 {
			// A new column is a free slot or the end of the lanes.
			if col == len(lanes) {
				lanes = append(lanes, "")
			}
			lanes[col] = commit.Parents[0]
			outgoing = append(outgoing, Edge{col, col})

			for _, parent := range commit.Parents[1:] {
				slot := slices.Index(lanes, parent)
				if slot == -1 {
					slot = allocSlot(lanes)
					if slot == len(lanes) {
						lanes = append(lanes, "")
					}
					lanes[slot] = parent
				}
				if !slices.ContainsFunc(outgoing, func(e Edge) bool { return e.Col == slot }) {
					outgoing = append(outgoing, Edge{slot, slot})
				}
			}
		} else if col < len(lanes) {
			lanes[col] = ""
		}

		maxCol := col
		for _, l := range passThrough {
			maxCol = max(maxCol, l.Col)
		}
		for _, e := range incoming {
			maxCol = max(maxCol, e.Col)
		}
		for _, e := range outgoing {
			maxCol = max(maxCol, e.Col)
		}

		for len(lanes) > 0 && lanes[len(lanes)-1] == "" {
			lanes = lanes[:len(lanes)-1]
		}

		rows = append(rows, GraphRow{
			SHA: commit.SHA, Col: col, Color: col, Columns: maxCol + 1,
			PassThrough: passThrough, Incoming: incoming, Outgoing: outgoing,
		})
	}
	return GraphLayout{Rows: rows, State: GraphState{Lanes: lanes}}
}
