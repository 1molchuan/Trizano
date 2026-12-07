package node

import (
	"cmp"
	"context"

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
			var err error
			if ev, err = s.wholeItems(ev); err != nil {
				return err
			}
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

// wholeItems is ev with the brief tool items it upserts replaced by their
// whole form from the store, for a subscriber that does not take brief items.
// The event in the log, which other subscribers share, stays as it is.
func (s eventService) wholeItems(ev *nodev1.Event) (*nodev1.Event, error) {
	ic := ev.GetItems()
	var briefIDs []string
	for _, it := range ic.GetUpsert() {
		if session.IsBriefItem(it) {
			briefIDs = append(briefIDs, it.Id)
		}
	}
	if len(briefIDs) == 0 {
		return ev, nil
	}
	sessionID, _ := ids.ID("sessions", ic.Session)
	details, err := s.n.store.ItemDetails(sessionID, briefIDs)
	if err != nil {
		return nil, err
	}
	upserts := make([]*nodev1.Item, len(ic.Upsert))
	for i, it := range ic.Upsert {
		upserts[i] = cmp.Or(details[it.Id], it)
	}
	return &nodev1.Event{
		Seq: ev.Seq,
		Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{
			Session: ic.Session,
			Rev:     ic.Rev,
			Upsert:  upserts,
			Remove:  ic.Remove,
		}},
	}, nil
}
