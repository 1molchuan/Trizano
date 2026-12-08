package composer

import (
	"maps"

	"github.com/1molchuan/trizano/native/app/agentoptions"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Choice is the agent, model and options the model picker shows and picks
// (ModelChoice).
type Choice struct {
	Agent, Model string
	Options      map[string]string
}

func (c Choice) equal(o Choice) bool {
	return c.Agent == o.Agent && c.Model == o.Model && maps.Equal(c.Options, o.Options)
}

// choose is a model picked: of the same agent it keeps the options it
// still offers; another agent's starts from its defaults.
func choose(v Choice, a *nodev1.Agent, model string) Choice {
	if a.GetId() != v.Agent {
		return Choice{Agent: a.GetId(), Model: model, Options: map[string]string{}}
	}
	return Choice{Agent: a.GetId(), Model: model, Options: agentoptions.Prune(a, model, v.Options)}
}

// with is the choice with an option set.
func (c Choice) with(id, v string) Choice {
	opts := maps.Clone(c.Options)
	if opts == nil {
		opts = map[string]string{}
	}
	opts[id] = v
	c.Options = opts
	return c
}
