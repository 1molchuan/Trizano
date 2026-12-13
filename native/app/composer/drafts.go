package composer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/store"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Draft is what was written to a conversation and not sent yet, as
// web/src/state/drafts.ts keeps it: the composer's text, its attachments,
// the answers of a question the agent asks, and the message being edited.
type Draft struct {
	Text        string
	Attachments []*Attachment
	Prompt      *PromptDraft
	Edit        *EditDraft
}

// Attachment is a file attached to a draft: uploading while Uploaded is
// nil. Image is the picture of an image attached in this window, shown
// until and after its upload; restored ones have none.
type Attachment struct {
	Key, Name, MimeType string
	Size                int64
	Image               *ui.Bitmap
	Uploaded            *Uploaded
}

// Uploaded is an attachment the node stored, as POST /attachments answers.
type Uploaded struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
}

// PromptDraft is the answers of a prompt with several questions while they
// are written: the question shown, the labels picked of each, and the free
// answers of those not shown (the shown one's is the composer's text).
type PromptDraft struct {
	Item      string     `json:"item"`
	Index     int        `json:"index"`
	Chosen    [][]string `json:"chosen"`
	Own       []string   `json:"own"`
	Collapsed bool       `json:"collapsed"`
}

// EditDraft is a message being edited in the composer, with the draft it
// took the place of.
type EditDraft struct {
	Item             string
	TurnIndex        int
	SavedText        string
	SavedAttachments []*Attachment
}

// Drafts are the drafts of the conversations, by their scope (node/
// sessions/id, as timelineKey has it): in memory while the program runs,
// and in an area of the store, where a window that is loaded again finds
// them.
type Drafts struct {
	area store.Area
	held map[string]*ui.Signal[Draft]
	// restored numbers the attachments taken from messages.
	restored int
	// texts are the scopes whose text another scope keeps (Link).
	texts map[string]string
}

// drafts are the drafts of each store, in its Session area.
var drafts = map[*store.Store]*Drafts{}

// UseDrafts returns the drafts of the device's store. Call it while a
// view is made.
func UseDrafts() *Drafts {
	st := store.Use()
	d, ok := drafts[st]
	if !ok {
		d = NewDrafts(st.Session)
		drafts[st] = d
	}
	return d
}

// NewDrafts keeps drafts in area.
func NewDrafts(area store.Area) *Drafts {
	return &Drafts{area: area, held: map[string]*ui.Signal[Draft]{}, texts: map[string]string{}}
}

// Link makes the text of scope's draft the one textScope keeps, as the new
// session page does: its text outlives a change of machine, its attachments,
// uploaded to one machine, stay with it.
func (d *Drafts) Link(scope, textScope string) { d.texts[scope] = textScope }

// Reader follows the draft of scope, with the text of the scope it is linked
// to. Call it while a view is made.
func (d *Drafts) Reader(scope string) ui.Reader[Draft] {
	text, linked := d.texts[scope]
	if !linked {
		return d.Signal(scope)
	}
	return ui.NewMemoFunc(func() Draft {
		dr := d.Signal(scope).Get()
		dr.Text = d.Signal(text).Get().Text
		return dr
	}, nil)
}

// scopeOf is the scope of a session's draft.
func scopeOf(node, session string) string { return node + "/sessions/" + session }

func draftKey(scope string) string { return "trizano:draft:" + scope }

// Signal is the draft of scope, read from the store the first time.
func (d *Drafts) Signal(scope string) *ui.Signal[Draft] {
	sig, ok := d.held[scope]
	if !ok {
		var dr Draft
		if raw, found := d.area.Get(draftKey(scope)); found {
			dr = draftShape(raw)
		}
		sig = ui.NewSignalFunc(dr, nil)
		d.held[scope] = sig
	}
	return sig
}

// Of is the draft of scope.
func (d *Drafts) Of(scope string) Draft {
	dr := d.Signal(scope).Peek()
	if text, linked := d.texts[scope]; linked {
		dr.Text = d.Signal(text).Peek().Text
	}
	return dr
}

// Update changes the draft of scope, and stores it: the attachments that
// are uploaded, and nothing of a draft left empty.
func (d *Drafts) Update(scope string, f func(Draft) Draft) {
	text, linked := d.texts[scope]
	if !linked {
		d.write(scope, f(d.Of(scope)))
		return
	}
	next := f(d.Of(scope))
	t := d.Signal(text).Peek()
	t.Text = next.Text
	d.write(text, t)
	next.Text = ""
	d.write(scope, next)
}

// write sets and stores the draft of scope.
func (d *Drafts) write(scope string, next Draft) {
	d.Signal(scope).Set(next)
	if next.Text == "" && len(next.Attachments) == 0 && next.Prompt == nil && next.Edit == nil {
		d.area.Remove(draftKey(scope))
		return
	}
	stored := draftJSON{Text: next.Text, Attachments: storedAttachments(next.Attachments), Prompt: next.Prompt}
	if e := next.Edit; e != nil {
		stored.Edit = &editJSON{Item: e.Item, TurnIndex: e.TurnIndex, SavedText: e.SavedText, SavedAttachments: storedAttachments(e.SavedAttachments)}
	}
	// As JSON.stringify writes it: no HTML escapes, no newline after.
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(stored); err != nil {
		panic(err)
	}
	d.area.Set(draftKey(scope), strings.TrimSuffix(b.String(), "\n"))
}

// EnterEdit opens a user message in the composer; one opened while editing
// another keeps the draft saved when editing began.
func (d *Drafts) EnterEdit(scope, item string, turnIndex int, msg *nodev1.UserMessage) {
	d.Update(scope, func(dr Draft) Draft {
		saved := &EditDraft{Item: item, TurnIndex: turnIndex, SavedText: dr.Text, SavedAttachments: dr.Attachments}
		if dr.Edit != nil {
			saved.SavedText, saved.SavedAttachments = dr.Edit.SavedText, dr.Edit.SavedAttachments
		}
		return Draft{Text: msg.GetText(), Attachments: d.restore(msg.GetAttachments()), Prompt: dr.Prompt, Edit: saved}
	})
}

// ExitEdit leaves editing, back to the draft saved when it began.
func (d *Drafts) ExitEdit(scope string) {
	d.Update(scope, func(dr Draft) Draft {
		if dr.Edit == nil {
			return dr
		}
		return Draft{Text: dr.Edit.SavedText, Attachments: dr.Edit.SavedAttachments, Prompt: dr.Prompt}
	})
}

// PrependWithdrawn puts the message of a turn withdrawn before what the
// composer holds.
func (d *Drafts) PrependWithdrawn(scope string, msg *nodev1.UserMessage) {
	d.Update(scope, func(dr Draft) Draft {
		dr.Text = joinLines(msg.GetText(), dr.Text)
		dr.Attachments = append(d.restore(msg.GetAttachments()), dr.Attachments...)
		return dr
	})
}

// restore makes draft attachments of a message's, uploaded.
func (d *Drafts) restore(atts []*nodev1.Attachment) []*Attachment {
	var out []*Attachment
	for _, a := range atts {
		d.restored++
		up := &Uploaded{ID: a.GetId(), Name: a.GetName(), MimeType: a.GetMimeType(), Size: a.GetSize()}
		out = append(out, &Attachment{Key: fmt.Sprintf("restored-%d", d.restored), Name: up.Name, MimeType: up.MimeType, Size: up.Size, Uploaded: up})
	}
	return out
}

// joinLines is first then rest, a line apart, either alone when the other
// is empty.
func joinLines(first, rest string) string {
	switch {
	case first == "":
		return rest
	case rest == "":
		return first
	}
	return first + "\n" + rest
}

// unsentText is what stays in the composer once sent went: nothing when it
// still holds just that, what was typed after it while it was on its way,
// and all of it when it was edited meanwhile, as then nothing tells what
// went.
func unsentText(now, sent string) string {
	if now == sent {
		return ""
	}
	if rest, ok := strings.CutPrefix(now, sent); ok {
		return strings.TrimLeftFunc(rest, isJSSpace)
	}
	return now
}

// The drafts as the web stores them.
type (
	draftJSON struct {
		Text        string           `json:"text"`
		Attachments []attachmentJSON `json:"attachments"`
		Prompt      *PromptDraft     `json:"prompt,omitempty"`
		Edit        *editJSON        `json:"edit,omitempty"`
	}
	attachmentJSON struct {
		Key      string    `json:"key"`
		Name     string    `json:"name"`
		MimeType string    `json:"mimeType"`
		Size     int64     `json:"size"`
		Uploaded *Uploaded `json:"uploaded"`
	}
	editJSON struct {
		Item             string           `json:"item"`
		TurnIndex        int              `json:"turnIndex"`
		SavedText        string           `json:"savedText"`
		SavedAttachments []attachmentJSON `json:"savedAttachments"`
	}
)

func storedAttachments(list []*Attachment) []attachmentJSON {
	out := []attachmentJSON{}
	for _, a := range list {
		if a.Uploaded != nil {
			out = append(out, attachmentJSON{a.Key, a.Name, a.MimeType, a.Size, a.Uploaded})
		}
	}
	return out
}

// draftShape is a stored draft as draftShape reads it, the empty draft for
// one of another shape: the store is input from outside. Uploads that had
// not finished are gone.
func draftShape(raw string) Draft {
	var stored struct {
		Text        *string
		Attachments []json.RawMessage
		Prompt      json.RawMessage
		Edit        json.RawMessage
	}
	if json.Unmarshal([]byte(raw), &stored) != nil || stored.Text == nil {
		return Draft{}
	}
	dr := Draft{Text: *stored.Text, Attachments: attachmentsOf(stored.Attachments)}
	var p PromptDraft
	if len(stored.Prompt) > 0 && json.Unmarshal(stored.Prompt, &p) == nil && p.Item != "" {
		dr.Prompt = &p
	}
	var e struct {
		Item             *string
		TurnIndex        *int
		SavedText        *string
		SavedAttachments []json.RawMessage
	}
	if len(stored.Edit) > 0 && json.Unmarshal(stored.Edit, &e) == nil && e.Item != nil && e.TurnIndex != nil && e.SavedText != nil {
		dr.Edit = &EditDraft{Item: *e.Item, TurnIndex: *e.TurnIndex, SavedText: *e.SavedText, SavedAttachments: attachmentsOf(e.SavedAttachments)}
	}
	return dr
}

// attachmentsOf is the stored attachments that were uploaded.
func attachmentsOf(raws []json.RawMessage) []*Attachment {
	var out []*Attachment
	for _, raw := range raws {
		var a struct {
			Key      *string
			Uploaded *Uploaded
		}
		if json.Unmarshal(raw, &a) == nil && a.Key != nil && a.Uploaded != nil && a.Uploaded.ID != "" {
			out = append(out, &Attachment{Key: *a.Key, Name: a.Uploaded.Name, MimeType: a.Uploaded.MimeType, Size: a.Uploaded.Size, Uploaded: a.Uploaded})
		}
	}
	return out
}
