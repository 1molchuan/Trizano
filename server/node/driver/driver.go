// Package driver defines how a node talks to an agent CLI. Each driver speaks
// one agent protocol and reports what the agent does as normalized items.
package driver

import (
	"context"
	"errors"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// Driver starts conversations with one kind of agent.
type Driver interface {
	// Agent describes the CLI as installed: id, title, version, or why it is
	// unavailable. Cheap; runs on every refresh.
	Agent(ctx context.Context) *nodev1.Agent
	// Probe asks the CLI what it offers without starting a turn: models with
	// their options, modes, agent options, defaults, supports_plan, warning.
	// It may take seconds; the manager caches the result per CLI version.
	Probe(ctx context.Context) (*nodev1.Agent, error)
	// Start launches the agent process. A non-empty spec.Resume continues the
	// conversation the agent knows by that handle.
	Start(ctx context.Context, spec Spec) (Conn, error)
	// Interactive is the command line of the agent's own interactive CLI,
	// which a terminal runs to show its native interface.
	Interactive() []string
}

// Settings is what a conversation runs with.
type Settings struct {
	Model   string
	Mode    string
	Plan    bool
	Options map[string]string // option id → value; absent = the option's default
}

type Spec struct {
	Cwd      string
	Resume   string
	Settings Settings
}

// ErrRestart tells that the agent takes the settings only in a new process.
var ErrRestart = errors.New("the agent must restart to apply these settings")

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
	// Apply makes the conversation run with s. The channel yields once: nil
	// when the agent took s, ErrRestart, or why the agent refused.
	Apply(s Settings) <-chan error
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

// Catalog reports what the agent offers, as a conversation tells it
// (ACP) or refines it (Claude's initialize). Nil fields are unchanged. The
// default values of options already known stay as probed, since a
// conversation reports the values it runs with.
type Catalog struct {
	Models  []*nodev1.AgentModel
	Modes   []*nodev1.AgentMode
	Options []*nodev1.AgentOption
}

// Selection reports what the conversation runs with now, as the agent says.
// Empty strings, a nil Plan and absent keys are unchanged.
type Selection struct {
	Model         string
	ResolvedModel string
	Mode          string
	Plan          *bool
	Options       map[string]string
}

// Context reports how full the conversation's context window is.
type Context struct{ UsedTokens, WindowTokens int64 }

type Usage struct {
	InputTokens, OutputTokens int64
	CostUSD                   float64
}

// TurnEnded closes the turn Send started. Err is nil when it completed.
type TurnEnded struct {
	Err   error
	Usage Usage
}

func (Upsert) event()    {}
func (Delta) event()     {}
func (Handle) event()    {}
func (Catalog) event()   {}
func (Selection) event() {}
func (Context) event()   {}
func (TurnEnded) event() {}
