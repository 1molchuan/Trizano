package node

import (
	"context"
	"log/slog"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/session"
)

// The Connect handler of EventService. It only streams the node's event log.

type eventService struct{ n *Node }

func (s eventService) Watch(ctx context.Context, req *nodev1.WatchRequest, stream nodev1connect.EventServiceWatchServerStream) error {
	sub := s.n.events.Subscribe(req.Since, req.Boot)
	defer sub.Close()
	helloSeq := sub.Head
	if sub.Resumed {
		helloSeq = req.Since
	}
	hello := &nodev1.Event{Seq: helloSeq, Kind: &nodev1.Event_Hello{Hello: &nodev1.Hello{Resumed: sub.Resumed, Boot: s.n.events.Boot()}}}
	if err := stream.Send(&nodev1.WatchResponse{Event: hello}); err != nil {
		return err
	}
	send := func(ev *nodev1.Event) error {
		if !req.BriefTools {
			ev = s.hydrateEvent(ev)
		}
		return stream.Send(&nodev1.WatchResponse{Event: ev})
	}
	for _, ev := range sub.Backlog {
		if err := send(ev); err != nil {
			return err
		}
	}
	sub.Backlog = nil
	for {
		select {
		case ev := <-sub.C():
			if err := send(ev); err != nil {
				return err
			}
		case <-sub.Done():
			return connect.NewError(connect.CodeUnavailable, sub.Err().Error())
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// hydrateEvent replaces brief tool items in an ItemsChanged event with their
// full rows from item_details for legacy subscribers that did not set
// brief_tools, without mutating the shared event in the log.
func (s eventService) hydrateEvent(ev *nodev1.Event) *nodev1.Event {
	ic := ev.GetItems()
	if ic == nil {
		return ev
	}
	var briefIDs []string
	for _, it := range ic.Upsert {
		if session.IsBriefItem(it) {
			briefIDs = append(briefIDs, it.Id)
		}
	}
	if len(briefIDs) == 0 {
		return ev
	}
	sessionID, ok := ids.ID("sessions", ic.Session)
	if !ok {
		return ev
	}
	details, err := s.n.store.ItemDetails(sessionID, briefIDs)
	if err != nil {
		slog.Error("hydrate event items", "session", sessionID, "err", err)
		return ev
	}
	if len(details) == 0 {
		return ev
	}
	upserts := make([]*nodev1.Item, len(ic.Upsert))
	for i, it := range ic.Upsert {
		if full, ok := details[it.Id]; ok {
			upserts[i] = full
		} else {
			upserts[i] = it
		}
	}
	return &nodev1.Event{
		Seq: ev.Seq,
		Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{
			Session: ic.Session,
			Rev:     ic.Rev,
			Upsert:  upserts,
			Remove:  ic.Remove,
		}},
	}
}
