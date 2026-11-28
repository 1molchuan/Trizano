// Package ids makes random resource ids.
package ids

import (
	"crypto/rand"
	"encoding/base32"
	"strings"
)

var encoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// New returns 16 random lowercase base32 characters (80 bits).
func New() string {
	var b [10]byte
	rand.Read(b[:])
	return encoding.EncodeToString(b[:])
}

// Name joins a collection and an id into a resource name, e.g. "sessions/abc".
func Name(collection, id string) string { return collection + "/" + id }

// ID returns the id of a resource name in collection, or false when name is
// not of that collection.
func ID(collection, name string) (string, bool) {
	id, ok := strings.CutPrefix(name, collection+"/")
	return id, ok && id != "" && !strings.Contains(id, "/")
}
