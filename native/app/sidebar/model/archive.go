package model

import (
	"fmt"
	"strings"
	"time"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// ArchivePlan orders descendants before their parent, even across machines.
type ArchivePlan struct {
	Targets []Placed
	// Idle discussion rooms also archive local participants on the node.
	// Restore those explicitly left out of this operation.
	Restore          map[state.SessionKey][]Placed
	Running, Waiting int
}

func (plan ArchivePlan) Skipped() string {
	var parts []string
	if plan.Running > 0 {
		parts = append(parts, fmt.Sprintf("%d 个仍在运行的子会话", plan.Running))
	}
	if plan.Waiting > 0 {
		parts = append(parts, fmt.Sprintf("%d 个待处理的子会话", plan.Waiting))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "、") + "没有归档"
}

type ArchiveMode int

const (
	ArchiveTree    ArchiveMode = iota // Follow every delegation, even across archived intermediates.
	ArchiveOnly                       // The context menu can leave all descendants in place.
	ArchiveCleanup                    // Detached trees have their own checkboxes.
)

func PlanArchive(nodes []NodeData, roots []Placed, mode ArchiveMode) ArchivePlan {
	children := map[state.SessionKey][]Placed{}
	for _, n := range nodes {
		for _, p := range n.Sessions {
			if parent, ok := parentKey(p); ok {
				children[parent] = append(children[parent], p)
			}
		}
	}
	plan := ArchivePlan{Restore: map[state.SessionKey][]Placed{}}
	visited := map[state.SessionKey]bool{}
	var visit func(Placed, bool)
	visit = func(p Placed, include bool) {
		key := p.S.Key
		if visited[key] {
			return
		}
		visited[key] = true
		room := include && p.Info.GetDiscussion() != nil && p.Info.GetState() != nodev1.SessionState_SESSION_STATE_RUNNING
		for _, child := range children[key] {
			detached := mode == ArchiveCleanup && (child.Info.GetPinned() || !Listed(child.Info))
			walk := mode != ArchiveOnly && !detached
			take := walk && Listed(child.Info)
			if take && child.Info.GetAttention() {
				plan.Waiting++
				take = false
			} else if take && child.Info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
				plan.Running++
				take = false
			}
			if room && !take && Listed(child.Info) && child.S.Key.Node == key.Node {
				plan.Restore[key] = append(plan.Restore[key], child)
			}
			if walk {
				visit(child, take)
			}
		}
		if include {
			plan.Targets = append(plan.Targets, p)
		}
	}
	for _, root := range roots {
		visit(root, Listed(root.Info))
	}
	return plan
}

func HasChildren(nodes []NodeData, key state.SessionKey) bool {
	for _, p := range AllSessions(nodes) {
		if parent, ok := parentKey(p); ok && parent == key {
			return true
		}
	}
	return false
}

// InactiveRoots uses a rolling week, including the exact cutoff.
func InactiveRoots(nodes []NodeData, node, workspace string, now time.Time) []Placed {
	cutoff := now.Add(-7 * 24 * time.Hour)
	index := BuildDelegationIndex(nodes, settings.SortCreated)
	var roots []Placed
	for _, p := range AllSessions(nodes) {
		info := p.Info
		if p.S.Key.Node == node && info.GetWorkspace() == workspace && !index.Nested[p.S.Key] &&
			!info.GetPinned() && !info.GetAttention() && info.GetState() != nodev1.SessionState_SESSION_STATE_RUNNING &&
			!info.GetUpdateTime().AsTime().After(cutoff) {
			roots = append(roots, p)
		}
	}
	return SortPlaced(roots, settings.SortActivity)
}
