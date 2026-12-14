//go:build !js

package sample

import "github.com/xuri/excelize/v2"

// Workbook generates the files-pane fixture without storing binary data.
func Workbook() []byte {
	f := excelize.NewFile()
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(f.SetSheetName("Sheet1", "预算"))
	must(f.SetSheetRow("预算", "A1", &[]any{"项目", "金额"}))
	must(f.SetSheetRow("预算", "A2", &[]any{"研发预算", 12000}))
	data, err := f.WriteToBuffer()
	must(err)
	must(f.Close())
	return data.Bytes()
}
