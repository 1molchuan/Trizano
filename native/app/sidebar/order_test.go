package sidebar

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestHoverHoldsOrderUntilLeave(t *testing.T) {
	b := open(t, false, nil)
	b.hover("修复时间线滚动")
	row := b.session("mac-mini", "s2")
	info := proto.CloneOf(row.Info.Peek())
	info.UpdateTime = timestamppb.New(b.c.Now())
	row.Info.Set(info)
	b.tt.Frame()
	if b.y("原生界面原型") >= b.y("修复时间线滚动") {
		t.Fatal("activity reordered the hovered list")
	}
	b.tt.MoveTo(ui.Point{X: 900, Y: 400})
	b.tt.Frame()
	if b.y("原生界面原型") <= b.y("修复时间线滚动") {
		t.Fatal("pointer leave did not release the order")
	}
}

func TestWorkspaceCleanupAndUndo(t *testing.T) {
	b := open(t, false, nil)
	row := b.session("mac-mini", "s1")
	info := proto.CloneOf(row.Info.Peek())
	info.UpdateTime = timestamppb.New(b.c.Now().Add(-8 * 24 * time.Hour))
	row.Info.Set(info)
	b.tt.Frame()
	b.rightClick("trizano")
	b.click("归档 7 天没动静的会话…")
	b.click("归档 1 个会话")
	b.wantNo("原生界面原型")
	b.click("撤销")
	b.want("原生界面原型")
}
