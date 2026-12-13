package store

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// Vault is one hub of hubs.json, with the device key, as the native client
// keeps what it needs to reach a hub (client.Vault in the native module,
// whose method set this one has; this module does not import it). The
// standalone endpoint is the hub with StandaloneHubID.
type Vault struct {
	*DeviceKey
	hubs  *HubStore
	hubID string
}

// NewVault is the vault of the hub with hubID, signing with key.
func NewVault(hubs *HubStore, key *DeviceKey, hubID string) *Vault {
	return &Vault{DeviceKey: key, hubs: hubs, hubID: hubID}
}

func (v *Vault) route() (Route, error) {
	if v.hubID == StandaloneHubID {
		v.hubs.mu.RLock()
		defer v.hubs.mu.RUnlock()
		return v.hubs.standaloneRoute(), nil
	}
	r, ok := v.hubs.HubRoute(v.hubID)
	if !ok {
		return Route{}, errors.New("指定的 Hub 不存在")
	}
	return r, nil
}

// Group reads the route: the entry at the URL and its pinned key, the others
// with theirs (Origin and PublicKey only), the index of the current entry,
// and whether the hub is a remote one.
func (v *Vault) Group() (url, key string, others []*hubv1.Entry, current int, remote bool, err error) {
	r, err := v.route()
	if err != nil {
		return "", "", nil, 0, false, err
	}
	for _, e := range r.Entries[1:] {
		pub, err := base64.StdEncoding.DecodeString(e.Key)
		if err != nil {
			return "", "", nil, 0, false, fmt.Errorf("入口 %s 的钉扎密钥：%w", e.Origin, err)
		}
		others = append(others, &hubv1.Entry{Origin: e.Origin, PublicKey: pub})
	}
	return r.Entries[0].Origin, r.Entries[0].Key, others, r.Current, r.IsRemote(), nil
}

// Ticket reads the token and the name of the device it was issued to.
func (v *Vault) Ticket() (ticket, device string, err error) { return v.hubs.HubAuth(v.hubID) }

func (v *Vault) SetTicket(ticket string) error {
	return v.hubs.SetHubAuth(v.hubID, ticket, "")
}

func (v *Vault) PinKey(origin, key string) error { return v.hubs.PinKey(v.hubID, origin, key) }

func (v *Vault) SetCurrent(origin string) error { return v.hubs.SetCurrent(v.hubID, origin) }

// SetEntries keeps the roster's entries as DeviceService.ListEntries lists them.
// The standalone endpoint has only itself to reach, whatever it lists.
func (v *Vault) SetEntries(entries []*hubv1.Entry) error {
	if v.hubID == StandaloneHubID {
		return nil
	}
	refs := make([]EntryRef, len(entries))
	for i, e := range entries {
		refs[i] = EntryRef{
			ID:     strings.TrimPrefix(e.Name, "entries/"),
			Title:  e.Title,
			Origin: e.Origin,
			Key:    base64.StdEncoding.EncodeToString(e.PublicKey),
		}
	}
	return v.hubs.SetEntries(v.hubID, refs)
}

// SavePairing pins the key of the hub at url and keeps the ticket and device
// name; the standalone endpoint, which is not pinned, keeps only those.
func (v *Vault) SavePairing(url, key, ticket, device string) error {
	if v.hubID != StandaloneHubID {
		if err := v.hubs.PinKey(v.hubID, url, key); err != nil {
			return err
		}
	}
	return v.hubs.SetHubAuth(v.hubID, ticket, device)
}
