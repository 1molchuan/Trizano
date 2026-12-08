package composer

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/store"
)

// stashKey is where web/src/lib/stash.ts keeps the prompts set aside, in
// the local area: every page of the browser shares them.
const stashKey = "trizano:prompt-stash:v1"

// maxStash is the prompts kept, the newest, as the web's MAX_STASH.
const maxStash = 30

// stashed is a prompt set aside.
type stashed struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	CreatedAt int64  `json:"createdAt"`
}

// stash is the prompts set aside, newest first, which follows what other
// pages write.
type stash struct {
	area  store.Area
	items *ui.Signal[[]stashed]
}

// stashes are the stash of each store.
var stashes = map[*store.Store]*stash{}

// useStash returns the stash of the device's store. Call it while a view
// is made.
func useStash() *stash {
	st := store.Use()
	if sh, ok := stashes[st]; ok {
		return sh
	}
	c := ui.Current()
	sh := &stash{area: st.Local, items: ui.NewSignalFunc(readStash(st.Local), nil)}
	st.Local.Watch(func(key string) {
		if key == stashKey || key == "" {
			c.Post(func() { sh.items.Set(readStash(sh.area)) })
		}
	})
	stashes[st] = sh
	return sh
}

// readStash is the stored prompts, those of the shape alone: the store is
// input from outside.
func readStash(area store.Area) []stashed {
	raw, _ := area.Get(stashKey)
	var all []json.RawMessage
	json.Unmarshal([]byte(raw), &all)
	var out []stashed
	for _, r := range all {
		var x struct {
			ID, Text  *string
			CreatedAt *float64
		}
		if json.Unmarshal(r, &x) == nil && x.ID != nil && x.Text != nil && x.CreatedAt != nil {
			out = append(out, stashed{*x.ID, *x.Text, int64(*x.CreatedAt)})
		}
	}
	return out
}

func (sh *stash) write(items []stashed) {
	items = items[:min(len(items), maxStash)]
	sh.items.Set(items)
	b, _ := json.Marshal(append([]stashed{}, items...))
	sh.area.Set(stashKey, string(b))
}

// add sets text aside, trimmed, and reports whether there was any.
func (sh *stash) add(text string) bool {
	if text = strings.TrimSpace(text); text == "" {
		return false
	}
	now := time.Now().UnixMilli()
	id := fmt.Sprintf("stash-%d-%s", now, strconv.FormatUint(rand.Uint64()|1<<60, 36)[:5])
	sh.write(append([]stashed{{id, text, now}}, sh.items.Peek()...))
	return true
}

func (sh *stash) remove(id string) {
	var rest []stashed
	for _, x := range sh.items.Peek() {
		if x.ID != id {
			rest = append(rest, x)
		}
	}
	sh.write(rest)
}

func (sh *stash) clear() { sh.write(nil) }
