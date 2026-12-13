package snippets

import "github.com/1molchuan/trizano/native/app/settings"

// NewStoreFor is a store whose workspace has the snippets, as if read.
func NewStoreFor(set *settings.Settings, wsKey string, snips []Snippet) *Store {
	return &Store{set: set, spaces: map[string]*space{wsKey: {snips: snips, cancel: func() {}}}}
}
