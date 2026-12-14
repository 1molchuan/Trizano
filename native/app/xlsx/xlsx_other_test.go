//go:build !js

package xlsx_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/xlsx"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	"github.com/egoist/mygo/ui"
	"github.com/xuri/excelize/v2"
)

func workbook(t *testing.T, rows int) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.SetSheetName("Sheet1", "预算"))
	_, err := f.NewSheet("明细")
	must(err)
	_, err = f.NewSheet("隐藏")
	must(err)
	must(f.SetSheetVisible("隐藏", false))
	must(f.SetCellValue("明细", "A1", "另一张表"))
	stream, err := f.NewStreamWriter("预算")
	must(err)
	for r := 1; r <= rows; r++ {
		values := []any{fmt.Sprintf("项目%d", r), r * 10}
		if r == 1 {
			values = append(values, make([]any, xlsx.MaxColumns-len(values))...)
			values[xlsx.MaxColumns-1] = "最右列"
		}
		must(stream.SetRow(fmt.Sprintf("A%d", r), values))
	}
	must(stream.Flush())
	b, err := f.WriteToBuffer()
	must(err)
	return b.Bytes()
}

func TestReadWorkbook(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.NewSheet("隐藏")
	must(err)
	must(f.SetSheetVisible("隐藏", false))
	for _, v := range []struct {
		cell   string
		value  any
		format int
	}{{"A1", 1234.5, 4}, {"B1", 0.25, 9}, {"C1", 45292, 14}} {
		must(f.SetCellValue("Sheet1", v.cell, v.value))
		id, e := f.NewStyle(&excelize.Style{NumFmt: v.format, Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFFF00"}}})
		must(e)
		must(f.SetCellStyle("Sheet1", v.cell, v.cell, id))
	}
	must(f.SetCellValue("Sheet1", "D1", 42))
	must(f.SetCellFormula("Sheet1", "D1", "SUM(40,2)"))
	must(f.SetCellFormula("Sheet1", "E1", "SUM(1,2)"))
	must(f.MergeCell("Sheet1", "A2", "C2"))
	must(f.SetCellValue("Sheet1", "A2", "合并"))
	must(f.SetCellValue("Sheet1", "IW1", "超出上限"))
	b, err := f.WriteToBuffer()
	must(err)
	sheet, names, err := xlsx.Read(context.Background(), b.Bytes(), "")
	must(err)
	if len(names) != 1 || names[0] != "Sheet1" {
		t.Fatalf("sheets %v", names)
	}
	for col, want := range []string{"1,234.50", "25%", "01-01-24", "42", "=SUM(1,2)"} {
		if got := sheet.Rows[0][col].Text; got != want {
			t.Errorf("column %d = %q, want %q", col, got, want)
		}
	}
	cell := sheet.Rows[0][0]
	st := sheet.Styles[cell.Style]
	if !st.Bold || st.Fill != "FFFF00" || !cell.Right {
		t.Errorf("style %+v, cell %+v", st, cell)
	}
	if sheet.Rows[1][0].Span != 3 || !sheet.Rows[1][1].Covered {
		t.Errorf("merge %v", sheet.Rows[1])
	}
	if len(sheet.Widths) > xlsx.MaxColumns || strings.Contains(fmt.Sprint(sheet.Rows), "超出上限") {
		t.Fatal("column limit")
	}
}

type testActions struct {
	state.Actions
	hub *state.HubClients
}

func (a testActions) Hub() *state.HubClients { return a.hub }

type testHTTP struct{ data []byte }

func (h testHTTP) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: int64(len(h.data)), Body: io.NopCloser(bytes.NewReader(h.data)), Request: req}, nil
}

func preview(t *testing.T, data []byte) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		st := store.NewMemory()
		theme.UseIn(st, settings.New(st))
		act := fixture.NewInstant(state.New())
		hub := *act.Hub()
		hub.HTTP = testHTTP{data}
		xlsx.View(testActions{act, &hub}, xlsx.Options{Src: func() string { return "http://fixture/budget.xlsx" }, Version: func() int { return 0 }, Title: "budget.xlsx", FallbackLabel: "用本机默认程序打开", Fallback: func() {}})
	}, 800, 500)
	t.Cleanup(tt.Close)
	wait(t, tt, func() bool { return !tt.HasText("正在打开…") })
	return tt
}
func wait(t *testing.T, tt *ui.Tester, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !done() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if !done() {
		t.Fatalf("timed out, texts %v", tt.Texts())
	}
}
func cellPoint(t *testing.T, tt *ui.Tester, label string) ui.Point {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("missing %s: %v", label, tt.Texts())
	}
	return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func TestViewSwitchAndCopy(t *testing.T) {
	tt := preview(t, workbook(t, 10))
	if !tt.HasText("预算") || !tt.HasText("项目1") {
		t.Fatalf("texts %v", tt.Texts())
	}
	tt.Press(cellPoint(t, tt, "A1"), 0)
	tt.Release(cellPoint(t, tt, "A1"))
	tt.Press(cellPoint(t, tt, "B2"), ui.Shift)
	tt.Release(cellPoint(t, tt, "B2"))
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "项目1\t10\n项目2\t20" {
		t.Fatalf("copy %q", got)
	}
	tt.Scroll(ui.Point{X: 400, Y: 200}, 20000, 0)
	if !tt.HasText("最右列") {
		t.Fatalf("horizontal scroll: %v", tt.Texts())
	}
	if err := tt.Click("明细"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("预算") || !tt.HasText("明细") || tt.HasText("正在打开…") {
		t.Fatalf("sheet switch interrupted the preview: %v", tt.Texts())
	}
	wait(t, tt, func() bool { return tt.HasText("另一张表") })
	if tt.HasText("项目1") {
		t.Fatal("previous sheet still visible")
	}
}
func TestLargeSheetVirtualization(t *testing.T) {
	tt := preview(t, workbook(t, 50000))
	rows := 0
	for _, a := range tt.AccessAll() {
		if a.Name != "" && strings.HasPrefix(a.Name, "A") {
			rows++
		}
	}
	if rows > 100 || !tt.HasText("项目1") {
		t.Fatalf("built %d rows, texts %v", rows, tt.Texts())
	}
}
func TestBadInput(t *testing.T) {
	for _, v := range []struct {
		data []byte
		want string
	}{{[]byte{0xd0, 0xcf, 0x11, 0xe0}, "这是加密的或旧版 Excel 文件，无法预览"}, {[]byte("not zip"), "文件已损坏或不是 Excel 文件："}} {
		tt := preview(t, v.data)
		if !tt.HasText(v.want) || tt.HasText("重试") {
			t.Fatalf("texts %v", tt.Texts())
		}
		if _, ok := tt.Find("用本机默认程序打开"); !ok {
			t.Fatal("missing fallback")
		}
	}
}
func TestBrowserBuildLeavesExcelizeOut(t *testing.T) {
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/trizano-native")
	cmd.Dir = "../.."
	cmd.Env = append(cmd.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if strings.Contains(string(out), "xuri/excelize") {
		t.Fatal("browser links excelize")
	}
}
