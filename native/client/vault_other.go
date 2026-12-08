//go:build !js

package client

import hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"

// Vault is where a device keeps what it needs to reach a hub: the hub's
// address and the identity key pinned to it, the other entries of its group
// and the one tried first, the ticket and the device's key. The desktop app
// keeps them in its hubs.json and device_key.pem, the plain client in its own
// file (FileVault).
//
// Only the vault writes what it holds: the hub reads it at every request, so
// a change made behind its back, as another window's, applies at once. Its
// signatures use only types the desktop app's own package can also name, so
// that package can implement it without importing this one. Keys are base64
// (standard) SPKI DER, as hubs.json holds them; "" is a key not pinned yet.
type Vault interface {
	// Group reads the hub's group: the address of the entry that pairing
	// reached and the key pinned to it, the other entries (Origin and
	// PublicKey are what the hub uses of them), the index, in that entry
	// followed by the others, of the one to try first, and whether the hub is
	// remote: one the app runs itself on this machine proves nothing with Hello.
	Group() (url, key string, others []*hubv1.Entry, current int, remote bool, err error)
	// Ticket reads the ticket and the name of the device it was issued to,
	// which signs in again when the hub no longer takes the ticket.
	Ticket() (ticket, device string, err error)
	// PublicKeySPKIDER is the device key's public half; SignASN1DER signs the
	// SHA-256 of message with it, in ASN.1 DER.
	PublicKeySPKIDER() []byte
	SignASN1DER(message []byte) ([]byte, error)

	// SetTicket keeps the ticket the hub renewed, or the one a new sign-in made.
	SetTicket(ticket string) error
	// PinKey pins the identity key the entry at origin proved.
	PinKey(origin, key string) error
	// SetCurrent keeps the entry at origin as the one to try first.
	SetCurrent(origin string) error
	// SetEntries replaces the other entries of the group with the roster's.
	SetEntries(entries []*hubv1.Entry) error
	// SavePairing keeps what pairing with the hub at url left: the key it
	// proved, and the ticket and device name it signed this device in with.
	SavePairing(url, key, ticket, device string) error
}
