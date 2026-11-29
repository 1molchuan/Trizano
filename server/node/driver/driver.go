// Package driver defines how a node talks to an agent CLI. Each driver speaks
// one agent protocol and reports what the agent does as normalized items.
package driver

import (
	"context"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// Driver starts conversations with one kind of agent.
type Driver interface {
	// Agent describes the agent as installed on this node.
	Agent(ctx context.Context) *nodev1.Agent
	// Start launches the agent process. A non-empty spec.Resume continues the
	// conversation the agent knows by that handle.
	Start(ctx context.Context, spec Spec) (Conn, error)
	// Interactive is the command line of the agent's own interactive CLI,
	// which a terminal runs to show its native interface.
	Interactive() []string
}

type Spec struct {
	Cwd    string
	Model  string
	Mode   string
	Resume string
}

// Conn is a running agent process. Its methods are called from one goroutine.
type Conn interface {
	// Events delivers what the agent does. It is closed once the process has
	// exited; Err then tells why.
	Events() <-chan Event
	Err() error
	// Send starts a turn with the user's message.
	Send(text string) error
	Interrupt() error
	// Answer settles a pending prompt item the driver emitted.
	Answer(prompt *nodev1.Item, option string, text string) error
	SetModel(model string) error
	SetMode(mode string) error
	// Close stops the process.
	Close() error
}

// Event is one of the types below.
type Event interface{ event() }

// Upsert adds the item to the timeline or replaces the item with its id.
type Upsert struct{ Item *nodev1.Item }

// Delta appends text to an item, see the item types for which field.
type Delta struct {
	Item string
	Text string
}

// Handle is the agent's own id for the conversation, used to resume it.
type Handle struct{ Value string }

// TurnEnded closes the turn Send started. Err is nil when it completed.
type TurnEnded struct{ Err error }

// Options reports what the agent offers for this conversation and what is
// selected. Agents that negotiate these per conversation (ACP) send it once
// the conversation exists and whenever it changes.
type Options struct {
	Models []*nodev1.AgentModel
	Modes  []*nodev1.AgentMode
	Model  string
	Mode   string
}

func (Upsert) event()    {}
func (Delta) event()     {}
func (Handle) event()    {}
func (TurnEnded) event() {}
func (Options) event()   {}
