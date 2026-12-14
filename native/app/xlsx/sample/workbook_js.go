//go:build js

package sample

// Workbook keeps the browser fixture binary without linking excelize.
func Workbook() []byte { return []byte("PK xlsx") }
