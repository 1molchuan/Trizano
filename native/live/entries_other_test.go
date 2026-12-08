//go:build !js

package live

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/1molchuan/trizano/native/client"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// vault is the group of a hub that has one entry and a ticket, which keeps the
// roster's entries.
type vault struct {
	url string

	mu      sync.Mutex
	entries []*hubv1.Entry
}

func (v *vault) Group() (string, string, []*hubv1.Entry, int, bool, error) {
	return v.url, "", nil, 0, false, nil
}
func (v *vault) Ticket() (string, string, error)     { return "t", "devices/d1", nil }
func (v *vault) PublicKeySPKIDER() []byte            { return nil }
func (v *vault) SignASN1DER([]byte) ([]byte, error)  { return nil, nil }
func (v *vault) SetTicket(string) error              { return nil }
func (v *vault) PinKey(string, string) error         { return nil }
func (v *vault) SetCurrent(string) error             { return nil }
func (v *vault) SavePairing(_, _, _, _ string) error { return nil }

func (v *vault) SetEntries(entries []*hubv1.Entry) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.entries = entries
	return nil
}

func (v *vault) kept() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	var origins []string
	for _, e := range v.entries {
		origins = append(origins, e.GetOrigin())
	}
	return origins
}

// TestRosterKeepsGroupEntries: the entries the roster lists, at the hub's hello
// and as it changes, go to the vault the hub reaches its entries by.
func TestRosterKeepsGroupEntries(t *testing.T) {
	v := new(vault)
	h, tt, _, _ := startWith(t, func(url string, _ *http.Client) *client.Hub {
		v.url = url
		hub, err := client.Open(v)
		if err != nil {
			t.Fatal(err)
		}
		return hub
	})
	h.mu.Lock()
	h.entries = []*hubv1.Entry{{Origin: "https://a.example.com"}, {Origin: "https://b.example.com"}}
	h.mu.Unlock()
	h.send(&hubv1.Event{Kind: &hubv1.Event_Roster{Roster: &hubv1.RosterChanged{}}})
	until(t, tt, func() bool { return slices.Equal(v.kept(), []string{"https://a.example.com", "https://b.example.com"}) })
}
