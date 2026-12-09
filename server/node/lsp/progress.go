// Ported from github.com/Licoy/huncrow internal/lsp/progress.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"crypto/sha256"
	"encoding/json"
	"slices"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// maxWorkProgress bounds the work a server reports at once, as huncrow.
	maxWorkProgress = 16
	// progressReportRate is how often reports of work under way go out, as
	// huncrow has it: the start and end of work go out at once.
	progressReportRate = 200 * time.Millisecond
)

type workProgress struct {
	token      any
	title      string
	message    string
	percentage *int
}

func (p workProgress) status() *nodev1.LanguageServerProgress {
	out := &nodev1.LanguageServerProgress{Title: p.title, Message: p.message}
	if p.percentage != nil {
		percentage := int32(*p.percentage)
		out.Percentage = &percentage
	}
	return out
}

type progressUpdate struct {
	token      any
	Kind       string  `json:"kind"`
	Title      *string `json:"title"`
	Message    *string `json:"message"`
	Percentage *int    `json:"percentage"`
}

func (u progressUpdate) apply(p workProgress) workProgress {
	if u.Message != nil {
		p.message = truncateServerText(*u.Message)
	}
	if u.Percentage != nil && *u.Percentage >= 0 && *u.Percentage <= 100 {
		percentage := *u.Percentage
		p.percentage = &percentage
	}
	return p
}

func (p workProgress) equal(o workProgress) bool {
	return p.title == o.title && p.message == o.message &&
		(p.percentage == nil) == (o.percentage == nil) && (p.percentage == nil || *p.percentage == *o.percentage)
}

type languageStatusToken struct{}

func workDoneToken(raw json.RawMessage) any {
	if len(raw) != 0 && raw[0] == '"' {
		var token string
		if json.Unmarshal(raw, &token) == nil {
			// Keep the entire token's identity without retaining an unbounded string.
			return sha256.Sum256([]byte(token))
		}
	} else {
		var token *int64
		if json.Unmarshal(raw, &token) == nil && token != nil {
			return *token
		}
	}
	return nil
}

func (m *Manager) workDoneProgress(r *run, raw json.RawMessage) error {
	var params struct {
		Token json.RawMessage `json:"token"`
		Value progressUpdate  `json:"value"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return err
	}
	if params.Value.token = workDoneToken(params.Token); params.Value.token != nil {
		m.updateProgress(r, params.Value)
	}
	return nil
}

func (m *Manager) updateProgress(r *run, update progressUpdate) {
	i := slices.IndexFunc(r.progress, func(p workProgress) bool { return p.token == update.token })
	switch update.Kind {
	case "begin":
		if update.Title == nil {
			return
		}
		item := update.apply(workProgress{token: update.token, title: truncateServerText(*update.Title)})
		switch {
		case i >= 0:
			// A repeated begin (jdtls sends language/status Starting many
			// times) updates the same item and is coalesced like a report.
			if !r.progress[i].equal(item) {
				r.progress[i] = item
				m.scheduleProgress(r)
			}
			return
		case len(r.progress) == maxWorkProgress:
			r.progress = append(slices.Delete(r.progress, 0, 1), item)
		default:
			r.progress = append(r.progress, item)
		}
	case "report":
		if i >= 0 {
			if item := update.apply(r.progress[i]); !item.equal(r.progress[i]) {
				r.progress[i] = item
				m.scheduleProgress(r)
			}
		}
		return
	case "end":
		if i < 0 {
			return
		}
		r.progress = slices.Delete(r.progress, i, i+1)
	default:
		return
	}
	m.publishProgress(r)
}

func (m *Manager) scheduleProgress(r *run) {
	if r.progressTimer != nil {
		return
	}
	delay := r.lastProgress.Add(progressReportRate).Sub(m.clock.Now())
	if delay <= 0 {
		m.publishProgress(r)
		return
	}
	r.progressTimer = m.clock.AfterFunc(delay, func() {
		m.post(func() {
			if r.srv.run == r && r.progressTimer != nil {
				m.publishProgress(r)
			}
		})
	})
}

func (m *Manager) publishProgress(r *run) {
	stopTimer(&r.progressTimer)
	r.lastProgress = m.clock.Now()
	m.publishStatus(r.srv)
}

// languageStatus reads jdtls's own status notifications as progress.
func (m *Manager) languageStatus(r *run, raw json.RawMessage) error {
	var params struct {
		Type    string  `json:"type"`
		Message *string `json:"message"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return err
	}
	token := languageStatusToken{}
	switch params.Type {
	case "Starting":
		m.updateProgress(r, progressUpdate{token: token, Kind: "begin", Title: params.Message})
	case "Started", "ServiceReady":
		m.updateProgress(r, progressUpdate{token: token, Kind: "end"})
	case "Error":
		m.updateProgress(r, progressUpdate{token: token, Kind: "end"})
		if params.Message != nil {
			m.serverMessage(r, true, *params.Message)
		}
	case "ProjectStatus":
		if params.Message != nil && (*params.Message == "WARNING" || *params.Message == "ERROR") {
			m.serverMessage(r, false, *params.Message)
		}
	}
	return nil
}
