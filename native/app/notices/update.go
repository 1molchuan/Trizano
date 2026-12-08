package notices

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// PendingUpdate is what an online node running another build than the
// entry's waits for, or "" for nothing: the entry replaces the daemon as soon
// as no turn runs there.
func PendingUpdate(node *hubv1.Node) string {
	if node.GetState() != hubv1.NodeState_NODE_STATE_ONLINE || node.GetPendingBuild() == "" {
		return ""
	}
	return "节点有新版本（" + node.GetPendingBuild() + "），当前对话结束后自动更新"
}

// The mark: rounded-sm bg-warning/8 px-1 text-[10px] leading-4.
var pending = s.Of(s.Radius(theme.RadiusSM), s.Padding(0, 4), s.NoShrink(true), s.Background(theme.WarningBadge), s.TextColor(theme.WarningForeground),
	s.FontSize(10), s.FixedLineHeight(16))

// PendingUpdateBadge is "待更新", told in full on hover, while the node waits
// for another build; nothing shows otherwise.
func PendingUpdateBadge(node *state.Node) ui.Element {
	note := func() string { return PendingUpdate(node.Info.Get()) }
	return ui.Box().Style(pending).Hidden(func() bool { return note() == "" }).Tooltip(note).Label("待更新").Children(func() { ui.Text("待更新") })
}
