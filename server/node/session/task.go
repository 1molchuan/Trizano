package session

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/store"
)

// taskID is the agent's own id of a task named "sessions/{s}/tasks/{t}".
func taskID(name string) string {
	_, id, _ := strings.Cut(name, "/tasks/")
	return id
}

// taskUpdated takes a task the driver reports whole, named by its id alone.
func (s *Session) taskUpdated(t *nodev1.Task) {
	s.lastProgress = s.mgr.now()
	t.Name = s.data.Name + "/tasks/" + t.Name
	s.putTask(t)
}

// putTask keeps the task, persists it and publishes it.
func (s *Session) putTask(t *nodev1.Task) {
	s.tasks[taskID(t.Name)] = t
	if err := s.mgr.store.PutTask(s.id, t); err != nil {
		slog.Error("persist task", "task", t.Name, "err", err)
	}
	if t.EndTime != nil {
		s.pruneTasks()
	}
	s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Task{Task: &nodev1.TaskChanged{Task: proto.Clone(t).(*nodev1.Task)}}})
}

// pruneTasks forgets the ended tasks past the latest store.KeptTasks, as
// the store does.
func (s *Session) pruneTasks() {
	var ended []*nodev1.Task
	for _, t := range s.tasks {
		if t.EndTime != nil {
			ended = append(ended, t)
		}
	}
	if len(ended) <= store.KeptTasks {
		return
	}
	slices.SortFunc(ended, func(a, b *nodev1.Task) int { return b.EndTime.AsTime().Compare(a.EndTime.AsTime()) })
	for _, t := range ended[store.KeptTasks:] {
		delete(s.tasks, taskID(t.Name))
	}
}

// endTasks stops the tasks still running: they ended with the agent process.
func (s *Session) endTasks() {
	now := timestamppb.Now()
	for _, t := range s.tasks {
		if t.State == nodev1.TaskState_TASK_STATE_RUNNING {
			t.State, t.EndTime = nodev1.TaskState_TASK_STATE_STOPPED, now
			s.putTask(t)
		}
	}
}

// taskList returns the session's tasks that did not end before since.
func (s *Session) taskList(since time.Time) []*nodev1.Task {
	var out []*nodev1.Task
	s.look(context.Background(), func() error {
		for _, t := range s.tasks {
			if t.EndTime == nil || !t.EndTime.AsTime().Before(since) {
				out = append(out, proto.Clone(t).(*nodev1.Task))
			}
		}
		return nil
	})
	return out
}

// StopTask asks the agent to stop the task and waits until it agreed.
func (s *Session) StopTask(ctx context.Context, id string) error {
	var stopped <-chan error
	err := s.do(ctx, func() error {
		tasks, err := s.taskConn(id, "这个智能体不能停止任务")
		if err != nil {
			return err
		}
		stopped = tasks.StopTask(id)
		return nil
	})
	if err != nil {
		return err
	}
	refused, err := await(ctx, stopped, "智能体没有回应停止请求")
	if err != nil {
		return err
	}
	return refused
}

// TaskOutput returns the end of the task's output, as the agent keeps it.
func (s *Session) TaskOutput(ctx context.Context, id string) (string, error) {
	var output <-chan driver.TaskOutput
	err := s.do(ctx, func() error {
		tasks, err := s.taskConn(id, "这个智能体不能读取任务输出")
		if err != nil {
			return err
		}
		output = tasks.TaskOutput(id)
		return nil
	})
	if err != nil {
		return "", err
	}
	out, err := await(ctx, output, "智能体没有给出任务输出")
	if err != nil {
		return "", err
	}
	return out.Text, out.Err
}

// taskConn returns the running agent process to ask about the task;
// unable tells why when its agent cannot be asked.
func (s *Session) taskConn(id, unable string) (driver.Tasks, error) {
	if _, ok := s.tasks[id]; !ok {
		return nil, connect.Errorf(connect.CodeNotFound, "%s/tasks/%s not found", s.data.Name, id)
	}
	if s.conn == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "智能体进程没在运行")
	}
	tasks, ok := s.conn.(driver.Tasks)
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, unable)
	}
	return tasks, nil
}

// activeTasks is how long an ended task stays among the active ones: a
// day, so that what ran before a night away is still there, while the list
// grows with a day's work rather than with the node's history.
const activeTasks = 24 * time.Hour

// ListTasks returns the tasks of the session with the name, or of every
// session when it is empty, oldest first; when active, only those that did
// not end before activeTasks ago.
func (m *Manager) ListTasks(session string, active bool) []*nodev1.Task {
	var since time.Time
	if active {
		since = m.now().Add(-activeTasks)
	}
	var out []*nodev1.Task
	for _, s := range m.all() {
		if session == "" || s.id == idOf(session) {
			out = append(out, s.taskList(since)...)
		}
	}
	slices.SortFunc(out, func(a, b *nodev1.Task) int {
		return cmp.Or(a.CreateTime.AsTime().Compare(b.CreateTime.AsTime()), strings.Compare(a.Name, b.Name))
	})
	return out
}
