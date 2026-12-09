//go:build !js

package app

import (
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/diag"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/state"
)

// reportOpen tells the memory report what the window has open: its route, the
// model's sessions and the timelines that are loaded, with their size as the
// wire has it, and the editor's open files.
func reportOpen(m *state.App, n *nav.Nav) {
	diag.Source("route", func() any { return n.Current().String() })
	diag.Source("model", func() any {
		var sessions, infoBytes int
		var loaded []map[string]any
		for _, node := range m.Nodes.Peek() {
			for _, se := range node.Sessions.Peek() {
				sessions++
				infoBytes += proto.Size(se.Info.Peek())
				t := m.Opened(se.Key)
				if t == nil || !t.Loaded.Peek() {
					continue
				}
				var wire, text int
				items := t.Items.Peek()
				for _, it := range items {
					wire += proto.Size(it.Value.Peek())
					text += len(it.Text.Peek())
				}
				loaded = append(loaded, map[string]any{"session": se.Key.Node + "/" + se.Key.Session, "items": len(items), "wireBytes": wire, "textBytes": text})
			}
		}
		return map[string]any{"nodes": len(m.Nodes.Peek()), "sessions": sessions, "sessionInfoWireBytes": infoBytes, "loadedTimelines": len(loaded), "timelines": loaded}
	})
	diag.Source("editorModels", func() any { return editor.For(m).Len() })
	diag.Source("handlers", func() any { return map[string]int{"keys": keys.Handlers(), "overlay": overlay.Layers()} })
}
