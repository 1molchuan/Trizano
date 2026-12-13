package hub_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
	"github.com/1molchuan/trizano/server/node"
	nodestore "github.com/1molchuan/trizano/server/node/store"
)

// TestTasksThroughHub lists, reads and stops the tasks the fake claude CLI
// reports: a dev server left running in the background and a subagent that
// completed.
func TestTasksThroughHub(t *testing.T) {
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/" + th.local))
	name := createSession(t, th, th.local, "bg with an agent")
	waitFor(t, th.events, "the turn's end", turnEnded(name))
	waitFor(t, th.events, "idle session", sessionIdle(name))

	listed, err := sessions.ListTasks(th.ctx, &nodev1.ListTasksRequest{Session: name})
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]*nodev1.Task)
	for _, task := range listed.Tasks {
		byName[task.Name] = task
	}
	bg, agent := byName[name+"/tasks/b1"], byName[name+"/tasks/a1"]
	if len(listed.Tasks) != 2 || bg.GetKind() != nodev1.TaskKind_TASK_KIND_SHELL || bg.GetState() != nodev1.TaskState_TASK_STATE_RUNNING ||
		!bg.GetBackground() || bg.GetTitle() != "Run the dev server in the background" {
		t.Fatalf("tasks %v", listed.Tasks)
	}
	if agent.GetKind() != nodev1.TaskKind_TASK_KIND_AGENT || agent.GetState() != nodev1.TaskState_TASK_STATE_COMPLETED ||
		!strings.HasPrefix(agent.GetSummary(), "Found 3 call sites") || agent.GetEndTime() == nil {
		t.Errorf("subagent task %v", agent)
	}
	all, err := sessions.ListTasks(th.ctx, &nodev1.ListTasksRequest{})
	if err != nil || len(all.Tasks) != 2 {
		t.Errorf("every session's tasks %v, %v", all, err)
	}

	output, err := sessions.GetTaskOutput(th.ctx, &nodev1.GetTaskOutputRequest{Name: bg.Name})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.Text, "\x1b[32mready\x1b[0m on http://localhost:5173") {
		t.Errorf("output %q", output.Text)
	}

	if _, err := sessions.StopTask(th.ctx, &nodev1.StopTaskRequest{Name: bg.Name}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "the dev server stopped", func(ev *hubv1.Event) bool {
		task := ev.GetNodeEvent().GetEvent().GetTask().GetTask()
		return task.GetName() == bg.Name && task.GetState() == nodev1.TaskState_TASK_STATE_STOPPED && task.GetEndTime() != nil
	})
	listed, err = sessions.ListTasks(th.ctx, &nodev1.ListTasksRequest{Session: name})
	if err != nil || slices.ContainsFunc(listed.Tasks, func(task *nodev1.Task) bool { return task.State == nodev1.TaskState_TASK_STATE_RUNNING }) {
		t.Errorf("tasks after stopping %v, %v", listed, err)
	}

	if _, err := sessions.StopTask(th.ctx, &nodev1.StopTaskRequest{Name: name}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("stop a session name: %v", err)
	}
	if _, err := sessions.GetTaskOutput(th.ctx, &nodev1.GetTaskOutputRequest{Name: name + "/tasks/nope"}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("output of an unknown task: %v", err)
	}
}

// TestActiveTasksThroughHub lists a node's active tasks through the hub: the
// subagent that completed two days ago, as the node's store says while the
// hub and the node are down, is left out of them, and not of every task.
func TestActiveTasksThroughHub(t *testing.T) {
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	name := createSession(t, th, th.local, "bg with an agent")
	waitFor(t, th.events, "the turn's end", turnEnded(name))
	waitFor(t, th.events, "idle session", sessionIdle(name))

	th.stop()
	layout := node.Layout{Root: th.cfg.Local.Root}
	stopDaemon(t, layout)
	st, err := nodestore.Open(layout.DB())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := st.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range stored {
		if s.Task.Name == name+"/tasks/a1" {
			s.Task.EndTime = timestamppb.New(time.Now().Add(-48 * time.Hour))
			if err := st.PutTask(s.SessionID, s.Task); err != nil {
				t.Fatal(err)
			}
		}
	}
	st.Close()

	th = th.restart(t)
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/" + th.local))
	active, err := sessions.ListTasks(th.ctx, &nodev1.ListTasksRequest{ActiveOnly: true})
	if err != nil || len(active.Tasks) != 1 || active.Tasks[0].Name != name+"/tasks/b1" {
		t.Errorf("active tasks %v, %v", active, err)
	}
	all, err := sessions.ListTasks(th.ctx, &nodev1.ListTasksRequest{})
	if err != nil || len(all.Tasks) != 2 {
		t.Errorf("every task %v, %v", all, err)
	}
}
