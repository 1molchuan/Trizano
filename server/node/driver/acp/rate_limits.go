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
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
		return nil, fmt.Errorf("%s usage 失败（%v）：%s", d.agent.Command, err, strings.TrimSpace(string(ee.Stderr)))
	}
	if err != nil {
		return nil, fmt.Errorf("%s usage 失败：%w", d.agent.Command, err)
	}
	limits, err := parseAntigravityUsage(out, time.Now())
	if err != nil {
		return nil, err
	}
	if email := readAntigravityIdentity(ctx); email != "" {
		limits.AccountKey = email
		limits.AccountLabel = email
	}
	return limits, nil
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
					// Set on the 5h bucket while the weekly limit is hit;
					// such a bucket has no reset_time.
					Disabled bool `json:"disabled"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

func parseAntigravityUsage(raw []byte, now time.Time) (*nodev1.AgentRateLimits, error) {
	var u agyUsageOutput
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil, fmt.Errorf("解析 agy usage 输出失败：%w", err)
	}
	if u.Status != "SUCCESS" {
		return nil, fmt.Errorf("agy usage 返回状态 %q", u.Status)
	}
	var windows []*nodev1.RateLimitWindow
	for _, g := range u.Command.Data.Groups {
		for _, b := range g.Buckets {
			if b.Disabled {
				continue
			}
			var mins int32
			switch b.Window {
			case "5h":
				mins = 300
			case "weekly":
				mins = 10080
			default:
				return nil, fmt.Errorf("agy usage 返回了未知的额度窗口 %q", b.Window)
			}
			t, err := time.Parse(time.RFC3339Nano, b.ResetTime)
			if err != nil {
				return nil, fmt.Errorf("agy usage 的 reset_time %q 无法解析：%w", b.ResetTime, err)
			}
			// agy reports the Unix epoch for a window that has not started.
			var reset *timestamppb.Timestamp
			if t.Unix() > 0 {
				reset = timestamppb.New(t)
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
