package lsp

import (
	"context"
	"encoding/json"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// SignatureHelp asks for the signatures of the call a position is in.
func (m *Manager) SignatureHelp(ctx context.Context, req *nodev1.SignatureHelpRequest) (*nodev1.SignatureHelpResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.signatures {
			return "", nil, unanswerable(q, "参数提示")
		}
		pos, err := q.at(req.Position)
		// Invoked, typed a trigger character, or the text or caret moved
		// while signatures show.
		about := map[string]any{"triggerKind": 1, "isRetrigger": req.Retrigger}
		switch {
		case req.TriggerCharacter != "":
			about["triggerKind"], about["triggerCharacter"] = 2, req.TriggerCharacter
		case req.Retrigger:
			about["triggerKind"] = 3
		}
		return "textDocument/signatureHelp", map[string]any{"textDocument": textDocument(q.d), "position": pos, "context": about}, err
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	res, err := decodeSignatures(raw, q.view)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	return res, nil
}

type wireSignature struct {
	Label         string          `json:"label"`
	Documentation json.RawMessage `json:"documentation"`
	Parameters    []struct {
		Label         json.RawMessage `json:"label"`
		Documentation json.RawMessage `json:"documentation"`
	} `json:"parameters"`
	ActiveParameter *int `json:"activeParameter"`
}

// decodeSignatures reads a signatureHelp answer: a signature's active
// parameter is its own, else the answer's, else the first; one past its
// parameters is none.
func decodeSignatures(raw json.RawMessage, v view) (*nodev1.SignatureHelpResponse, error) {
	var help *struct {
		Signatures      []wireSignature `json:"signatures"`
		ActiveSignature int             `json:"activeSignature"`
		ActiveParameter *int            `json:"activeParameter"`
	}
	if err := json.Unmarshal(raw, &help); err != nil || help == nil {
		return &nodev1.SignatureHelpResponse{}, err
	}
	res := &nodev1.SignatureHelpResponse{}
	if help.ActiveSignature >= 0 && help.ActiveSignature < len(help.Signatures) {
		res.ActiveSignature = int32(help.ActiveSignature)
	}
	for _, w := range help.Signatures {
		sig := &nodev1.SignatureInformation{Label: w.Label, ActiveParameter: -1}
		var err error
		if present(w.Documentation) {
			if sig.Documentation, sig.Markdown, err = decodeContent(w.Documentation, false); err != nil {
				return nil, err
			}
		}
		at := 0
		for _, p := range w.Parameters {
			start, end, err := paramSpan(w.Label, p.Label, at, v)
			if err != nil {
				return nil, err
			}
			param := &nodev1.SignatureParameter{Start: int32(start), End: int32(end)}
			if present(p.Documentation) {
				if param.Documentation, param.Markdown, err = decodeContent(p.Documentation, false); err != nil {
					return nil, err
				}
			}
			sig.Parameters = append(sig.Parameters, param)
			at = max(at, end)
		}
		active := 0
		switch {
		case w.ActiveParameter != nil:
			active = *w.ActiveParameter
		case help.ActiveParameter != nil:
			active = *help.ActiveParameter
		}
		if active >= 0 && active < len(sig.Parameters) {
			sig.ActiveParameter = int32(active)
		}
		res.Signatures = append(res.Signatures, sig)
	}
	return res, nil
}

// paramSpan is where a parameter's label is in its signature's, in the
// client's units: given as offsets in the server's, or as its text, found
// from byte at on; nowhere when the label lacks it. at and the span are
// bytes for the client's UTF-8, else its units.
func paramSpan(label string, raw json.RawMessage, at int, v view) (int, int, error) {
	clientAt := func(off int) int { return OffsetToPosition(label, off, v.client).Character }
	if len(raw) > 0 && raw[0] == '[' {
		var offs [2]int
		if err := json.Unmarshal(raw, &offs); err != nil {
			return 0, 0, err
		}
		start := PositionToOffset(label, Position{Character: offs[0]}, v.server)
		end := PositionToOffset(label, Position{Character: offs[1]}, v.server)
		return clientAt(start), clientAt(max(start, end)), nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return 0, 0, err
	}
	from := PositionToOffset(label, Position{Character: at}, v.client)
	i := strings.Index(label[from:], text)
	if i < 0 || text == "" {
		return 0, 0, nil
	}
	return clientAt(from + i), clientAt(from + i + len(text)), nil
}
