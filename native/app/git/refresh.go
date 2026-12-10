package git

// RefreshWorkspace fetches again the status of the workspace's own work tree,
// if it is watched: its files changed on disk other than through the window,
// as a command in a terminal changes them, a branch switch among them.
func (g *Git) RefreshWorkspace(node, workspace string) {
	g.sync()
	if t, ok := g.trees[Key{Node: node, Workspace: workspace}]; ok {
		t.Refresh()
	}
}
