package fixture

import (
	"context"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// searchText is what SearchItems looks in of an item: its words, a tool's
// title, whole output and command.
func searchText(it *nodev1.Item) string {
	switch b := it.GetBody().(type) {
	case *nodev1.Item_User:
		return b.User.GetText()
	case *nodev1.Item_Text:
		return b.Text.GetText()
	case *nodev1.Item_Reasoning:
		return b.Reasoning.GetText()
	case *nodev1.Item_Tool:
		return b.Tool.GetTitle() + " " + b.Tool.GetOutput() + " " + b.Tool.GetOutputTail() + " " + b.Tool.GetShell().GetCommand()
	case *nodev1.Item_Notice:
		return b.Notice.GetText()
	}
	return ""
}

// SearchItems finds the query in the whole of the items, those of the
// turns not loaded first.
func (s sessions) SearchItems(_ context.Context, req *nodev1.SearchItemsRequest) (*nodev1.SearchItemsResponse, error) {
	key := state.KeyOf(s.n.ID, req.GetSession())
	q := strings.ToLower(req.GetQuery())
	res := &nodev1.SearchItemsResponse{}
	for _, it := range append(slices.Clip(s.a.earlier[key]), s.a.m.Timeline(key).Items.Peek()...) {
		v, ok := s.a.whole[it.ID]
		if !ok {
			v = it.Value.Peek()
		}
		if !req.GetReasoning() && v.GetReasoning() != nil && v.GetParentToolId() == "" {
			continue
		}
		if strings.Contains(strings.ToLower(searchText(v)), q) {
			res.ItemIds = append(res.ItemIds, it.ID)
		}
	}
	return res, nil
}

// dropped are the items of the turn of item and those after it, and the
// turns they make.
func (s sessions) dropped(key state.SessionKey, item string) ([]*state.Item, int) {
	items := s.a.m.Timeline(key).Items.Peek()
	at := slices.IndexFunc(items, func(it *state.Item) bool { return it.ID == item })
	turns := map[string]bool{}
	for _, it := range items[at:] {
		turns[it.Value.Peek().GetTurn()] = true
	}
	return items[at:], len(turns)
}

// PreviewEdit drops the turn of the item and those after it, whose files
// changed may go back.
func (s sessions) PreviewEdit(_ context.Context, req *nodev1.PreviewEditRequest) (*nodev1.PreviewEditResponse, error) {
	key := state.KeyOf(s.n.ID, req.GetSession())
	info := s.a.m.Session(key).Info.Peek()
	drop, turns := s.dropped(key, req.GetItem())
	res := &nodev1.PreviewEditResponse{
		DroppedTurns: int32(turns), QueuedMessages: int32(len(info.GetQueuedMessages())), Running: info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING,
		Truncation: nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE, FilesAvailability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE,
	}
	for _, it := range drop {
		for _, c := range it.Value.Peek().GetTool().GetFileChanges().GetChanges() {
			if !slices.ContainsFunc(res.Files, func(f *nodev1.ReviewFile) bool { return f.GetPath() == c.GetPath() }) {
				res.Files = append(res.Files, &nodev1.ReviewFile{Path: c.GetPath(), Kind: c.GetKind(), Added: c.GetAdditions(), Removed: c.GetDeletions()})
			}
		}
	}
	return res, nil
}

// EditMessage drops the turn of the item and those after it, and sends
// the message edited, unless it was withdrawn.
func (s sessions) EditMessage(_ context.Context, req *nodev1.EditMessageRequest) (*nodev1.EditMessageResponse, error) {
	key := state.KeyOf(s.n.ID, req.GetSession())
	t := s.a.m.Timeline(key)
	drop, turns := s.dropped(key, req.GetItem())
	t.Items.Set(slices.Clone(t.Items.Peek()[:len(t.Items.Peek())-len(drop)]))
	se := s.a.m.Session(key)
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	info.QueuedMessages, info.State, info.UpdateTime = nil, nodev1.SessionState_SESSION_STATE_IDLE, timestamppb.Now()
	se.Info.Set(info)
	if req.GetText() != "" || len(req.GetAttachments()) > 0 {
		s.a.Send(key, req.GetText())
	}
	return &nodev1.EditMessageResponse{Session: s.a.m.Session(key).Info.Peek(), DroppedTurns: int32(turns)}, nil
}
