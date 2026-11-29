package claude

import (
	"encoding/json"
	"errors"
	"maps"

	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

var (
	// The host shows each task's progress and a stop control for it.
	initializeRequest = map[string]any{
		"subtype": "initialize", "hooks": nil, "promptSuggestions": false,
		"agentProgressSummaries": true, "perTaskStopAffordance": true,
	}
	getSettingsRequest = map[string]any{"subtype": "get_settings"}
)

// initialize asks what the CLI offers and, once it answered, sets it up as
// the settings say before Send's messages reach it.
func (c *conn) initialize() error {
	var init *initializeResponse
	return errors.Join(
		c.control(initializeRequest, func(r *controlResponse) {
			if r.Subtype == "error" {
				c.report(r)
				return
			}
			init = new(initializeResponse)
			json.Unmarshal(r.Response, init)
		}),
		c.control(getSettingsRequest, func(r *controlResponse) {
			if init != nil {
				c.started(init, r)
			}
			c.release()
		}),
	)
}

// started reports the catalog and commands the CLI offers, corrects what it
// was not launched with (a wrapper script may force bypassPermissions, and
// ultracode has no flag), and asks how full a resumed conversation is.
func (c *conn) started(init *initializeResponse, settings *controlResponse) {
	if settings.Subtype == "success" {
		var s settingsResponse
		json.Unmarshal(settings.Response, &s)
		agent := catalog(init, &s)
		c.emit(driver.Catalog{Models: agent.Models, Modes: agent.Modes})
	}
	c.emit(driver.Commands{List: slashCommands(init.Commands)})
	s := c.current()
	if mode := permissionMode(s); init.CurrentPermissionMode != mode {
		c.control(map[string]any{"subtype": "set_permission_mode", "mode": mode}, c.report)
	}
	if s.Options[optUltracode] == "true" {
		c.control(flagSettings(s), c.report)
	}
	c.checkFast(init.FastModeState, init.FastModeDisabledReason)
	c.askContext()
}

func (c *conn) current() driver.Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settings
}

func (c *conn) Apply(next driver.Settings) <-chan error {
	done := make(chan error, 1)
	go func() { done <- c.apply(next) }()
	return done
}

// apply changes the model, then effort, fast mode and ultracode, then the
// mode, and stops at the first the CLI refuses.
func (c *conn) apply(next driver.Settings) error {
	prev := c.current()
	if thinkingOff(prev) != thinkingOff(next) {
		return driver.ErrRestart
	}
	if next.Model != prev.Model {
		err := c.call(map[string]any{"subtype": "set_model", "model": next.Model}, func(resp json.RawMessage) {
			var r struct {
				Model string `json:"model"`
			}
			json.Unmarshal(resp, &r)
			c.emit(driver.Selection{Model: next.Model, ResolvedModel: r.Model})
			c.askContext() // the window may differ
		})
		if err != nil {
			return err
		}
	}
	if flags := flagOptions(next); !maps.Equal(flagOptions(prev), flags) {
		err := c.call(flagSettings(next), func(json.RawMessage) {
			c.emit(driver.Selection{Options: flags})
		})
		if err != nil {
			return err
		}
	}
	if mode := permissionMode(next); mode != permissionMode(prev) {
		err := c.call(map[string]any{"subtype": "set_permission_mode", "mode": mode}, func(resp json.RawMessage) {
			var r struct {
				Mode string `json:"mode"`
			}
			json.Unmarshal(resp, &r)
			c.permissionModeIs(r.Mode, "")
		})
		if err != nil {
			return err
		}
	}
	c.mu.Lock()
	c.settings = next
	c.mu.Unlock()
	return nil
}

// thinkingOff tells whether s turns thinking off, which only a new process
// takes. A model without the option thinks as one with it on.
func thinkingOff(s driver.Settings) bool { return s.Options[optThinking] == "false" }

// flagOptions are the options apply_flag_settings sets, as s has them.
func flagOptions(s driver.Settings) map[string]string {
	out := make(map[string]string)
	for _, id := range []string{optEffort, optFast, optUltracode} {
		if v, ok := s.Options[id]; ok {
			out[id] = v
		}
	}
	return out
}

// flagSettings sets all three keys at once: effort alone would turn
// ultracode off. A null effort is the model's default.
func flagSettings(s driver.Settings) map[string]any {
	var effort any
	if e := s.Options[optEffort]; e != "" && e != "default" {
		effort = e
	}
	return map[string]any{"subtype": "apply_flag_settings", "settings": map[string]any{
		"effortLevel": effort,
		"fastMode":    s.Options[optFast] == "true",
		"ultracode":   s.Options[optUltracode] == "true",
	}}
}
