package codex

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/node/driver/proc"
	"github.com/1molchuan/trizano/server/node/driver/rpc"
)

// probed is what app-server tells about its catalog, the user's config and
// login, without a thread.
type probed struct {
	models  []model
	config  config
	account accountResponse
	collab  collaborationModeListResponse
	skills  []skill // the user's, as no repository holds the probe
}

func (d *Driver) Probe(ctx context.Context) (*nodev1.Agent, error) {
	agent := d.Agent(ctx)
	r, err := d.probe(ctx)
	if err != nil {
		return nil, err
	}
	proto.Merge(agent, catalog(r))
	return agent, nil
}

func (d *Driver) probe(ctx context.Context) (*probed, error) {
	var r probed
	err := d.withAppServer(ctx, func(peer *rpc.Peer, dir string) error {
		for cursor := (*string)(nil); ; {
			var page modelListResponse
			if err := callInto(ctx, peer, "model/list", modelListParams{IncludeHidden: true, Cursor: cursor}, &page); err != nil {
				return err
			}
			r.models = append(r.models, page.Data...)
			if cursor = page.NextCursor; cursor == nil {
				break
			}
		}
		var cfg configReadResponse
		if err := callInto(ctx, peer, "config/read", configReadParams{}, &cfg); err != nil {
			return err
		}
		r.config = cfg.Config
		if err := callInto(ctx, peer, "account/read", struct{}{}, &r.account); err != nil {
			return err
		}
		// Optional endpoints on older or restricted app-server builds.
		_ = callInto(ctx, peer, "collaborationMode/list", struct{}{}, &r.collab)
		var policy configRequirementsResponse
		if err := callInto(ctx, peer, "configRequirements/read", struct{}{}, &policy); err == nil {
			r.config.Features.constrain(policy)
		}
		r.skills, _ = listSkills(ctx, peer, dir)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (d *Driver) withAppServer(ctx context.Context, fn func(peer *rpc.Peer, dir string) error) error {
	dir, err := os.MkdirTemp("", "trizano-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	p, err := proc.Start(dir, d.Bin, "app-server")
	if err != nil {
		return err
	}
	defer p.Close()
	peer := rpc.New(p, p.Exited(), "")
	go p.ReadLines(func(line []byte) error { return peer.Dispatch(line, refuser{peer}) })

	if err := initialize(ctx, peer); err != nil {
		return err
	}
	return fn(peer, dir)
}

func initialize(ctx context.Context, peer *rpc.Peer) error {
	if _, err := peer.CallContext(ctx, "initialize", initializeParams{
		ClientInfo:   clientInfo{Name: "trizano", Title: "Trizano", Version: version.Version},
		Capabilities: capabilities{ExperimentalAPI: true, OptOutNotificationMethods: []string{"turn/diff/updated"}},
	}); err != nil {
		return fmt.Errorf("codex initialize: %w", err)
	}
	return peer.Notify("initialized", nil)
}

func callInto(ctx context.Context, peer *rpc.Peer, method string, params, out any) error {
	raw, err := peer.CallContext(ctx, method, params)
	if err != nil {
		return fmt.Errorf("codex %s: %w", method, err)
	}
	return json.Unmarshal(raw, out)
}

// refuser ignores what app-server reports and declines what it asks.
type refuser struct{ peer *rpc.Peer }

func (r refuser) Notification(string, json.RawMessage) error { return nil }

func (r refuser) Request(id json.RawMessage, method string, _ json.RawMessage) error {
	return r.peer.ReplyError(id, rpc.MethodNotFound, "Trizano does not handle "+method)
}

var effortTitles = map[string]string{
	"none":       "None",
	"minimal":    "Minimal",
	"low":        "Low",
	"medium":     "Medium",
	"high":       "High",
	"xhigh":      "Extra high",
	"max":        "Max",
	"ultra":      "Ultra",
	"persistent": "Persistent",
}

// catalog maps what app-server told to the agent's models and defaults, as
// t3code's mapCodexModelCapabilities does. The modes are Agent's.
func catalog(r *probed) *nodev1.Agent {
	agent := &nodev1.Agent{Commands: commands(r.skills)}
	for _, m := range r.models {
		mid := modelID(m)
		if m.IsDefault && agent.DefaultModel == "" {
			agent.DefaultModel = mid
		}
	}
	if r.config.Model != nil {
		agent.DefaultModel = *r.config.Model
	}
	for _, m := range r.models {
		agent.Models = append(agent.Models, catalogModel(m, r.config, modelID(m) == agent.DefaultModel))
	}
	for _, m := range r.collab.Data {
		agent.SupportsPlan = agent.SupportsPlan || m.Mode == "plan"
	}
	if r.account.RequiresOpenaiAuth && (len(r.account.Account) == 0 || string(r.account.Account) == "null") {
		agent.Warning = "Codex 未登录：在终端运行 codex login"
	}
	return agent
}

func modelID(m model) string {
	if m.Model != "" {
		return m.Model
	}
	return m.ID
}

// catalogModel maps a model. config.toml's effort is the default model's,
// which Codex runs with it; its service tier is every model's.
func catalogModel(m model, cfg config, isDefault bool) *nodev1.AgentModel {
	out := &nodev1.AgentModel{Id: modelID(m), Title: m.DisplayName, Description: m.Description, Hidden: m.Hidden}
	if m.Upgrade != nil {
		out.Upgrade = *m.Upgrade
	}
	if len(m.SupportedReasoningEfforts) > 0 {
		effort := &nodev1.AgentOption{
			Id: optEffort, Title: "思考力度", Role: nodev1.OptionRole_OPTION_ROLE_REASONING, DefaultValue: m.DefaultReasoningEffort,
		}
		for _, e := range m.SupportedReasoningEfforts {
			effort.Choices = append(effort.Choices, &nodev1.OptionChoice{
				Id:          e.ReasoningEffort,
				Title:       cmp.Or(effortTitles[e.ReasoningEffort], e.ReasoningEffort),
				Description: e.Description,
			})
		}
		if isDefault && cfg.ModelReasoningEffort != nil && hasChoice(effort, *cfg.ModelReasoningEffort) {
			effort.DefaultValue = *cfg.ModelReasoningEffort
		}
		out.Options = append(out.Options, effort)
	}
	if tier := speedOption(m, cfg); tier != nil {
		out.Options = append(out.Options, tier)
	}
	return out
}

// Older servers enforce both speed modes through one managed Fast gate.
func (f *speedFeatures) constrain(policy configRequirementsResponse) {
	required := policy.Requirements.Features
	if required.Fast != nil && !*required.Fast {
		f.Fast = required.Fast
		if !policy.SupportsIndependentSpeedModes {
			f.Ultrafast = required.Fast
		}
	}
	if required.Ultrafast != nil && !*required.Ultrafast {
		f.Ultrafast = required.Ultrafast
	}
}

func (f speedFeatures) allows(id string) bool {
	switch id {
	case "ultrafast":
		return f.Ultrafast == nil || *f.Ultrafast
	case "flex":
		return true
	default:
		return f.Fast == nil || *f.Fast
	}
}

// Codex filters outgoing requests against the selected provider's serviceTiers.
// Only fall back to the deprecated speed list when the field is absent.
func speedOption(m model, cfg config) *nodev1.AgentOption {
	tier := &nodev1.AgentOption{
		Id: optServiceTier, Title: "速度", Role: nodev1.OptionRole_OPTION_ROLE_SPEED, DefaultValue: standardTier,
		Choices: []*nodev1.OptionChoice{{Id: standardTier, Title: "Standard"}},
	}
	add := func(id, title, description string) {
		id = canonicalTier(id)
		if id == "" || hasChoice(tier, id) || !cfg.Features.allows(id) {
			return
		}
		if title == "" {
			switch id {
			case "priority":
				title = "Fast"
			case "ultrafast":
				title = "Ultrafast"
			default:
				title = id
			}
		}
		tier.Choices = append(tier.Choices, &nodev1.OptionChoice{Id: id, Title: title, Description: description})
	}
	for _, t := range m.ServiceTiers {
		add(t.ID, t.Name, t.Description)
	}
	if m.ServiceTiers == nil {
		for _, id := range m.AdditionalSpeedTiers {
			add(id, "", "")
		}
	}
	if len(tier.Choices) == 1 {
		return nil
	}
	for _, id := range []*string{m.DefaultServiceTier, cfg.ServiceTier} {
		if id != nil && hasChoice(tier, canonicalTier(*id)) {
			tier.DefaultValue = canonicalTier(*id)
		}
	}
	return tier
}

func hasChoice(opt *nodev1.AgentOption, id string) bool {
	for _, c := range opt.Choices {
		if c.Id == id {
			return true
		}
	}
	return false
}
