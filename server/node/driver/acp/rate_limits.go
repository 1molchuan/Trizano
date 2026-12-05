package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

type antigravityDriver struct{ *Driver }

func (d *antigravityDriver) ReadRateLimits(ctx context.Context) (*nodev1.AgentRateLimits, error) {
	cmd := exec.CommandContext(ctx, d.agent.Command, "usage", "--json")
	cmd.Env = append(os.Environ(), d.agent.Env...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if msg := strings.TrimSpace(string(ee.Stderr)); msg != "" {
				return nil, fmt.Errorf("%s usage: %w: %s", d.agent.Command, err, msg)
			}
		}
		return nil, fmt.Errorf("%s usage: %w", d.agent.Command, err)
	}
	return parseAntigravityUsage(out, time.Now())
}

type agyUsageOutput struct {
	Status  string `json:"status"`
	Command struct {
		Data struct {
			Groups []struct {
				Name    string `json:"name"`
				Buckets []struct {
					ID                string  `json:"id"`
					Window            string  `json:"window"`
					RemainingFraction float64 `json:"remaining_fraction"`
					ResetTime         string  `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

func parseAntigravityUsage(raw []byte, now time.Time) (*nodev1.AgentRateLimits, error) {
	var u agyUsageOutput
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil, fmt.Errorf("parse agy usage: %w", err)
	}
	if u.Status != "SUCCESS" {
		return nil, fmt.Errorf("agy usage status %q", u.Status)
	}
	var windows []*nodev1.RateLimitWindow
	for _, g := range u.Command.Data.Groups {
		for _, b := range g.Buckets {
			var mins int32
			switch b.Window {
			case "5h":
				mins = 300
			case "weekly":
				mins = 10080
			default:
				return nil, fmt.Errorf("agy usage: unknown window %q", b.Window)
			}
			var reset *timestamppb.Timestamp
			if b.ResetTime != "" {
				t, err := time.Parse(time.RFC3339Nano, b.ResetTime)
				if err != nil {
					return nil, fmt.Errorf("agy usage: parse reset_time %q: %w", b.ResetTime, err)
				}
				if t.Unix() > 0 {
					reset = timestamppb.New(t)
				}
			}
			windows = append(windows, &nodev1.RateLimitWindow{
				Id:            b.ID,
				Name:          g.Name,
				WindowMinutes: mins,
				UsedPercent:   (1 - b.RemainingFraction) * 100,
				ResetTime:     reset,
			})
		}
	}
	return &nodev1.AgentRateLimits{
		Agent:      "antigravity",
		Status:     nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK,
		Windows:    windows,
		UpdateTime: timestamppb.New(now),
	}, nil
}
