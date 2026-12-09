package editor

import "github.com/egoist/mygo/ui"

// symbolKinds are the kinds of completion (LSP's CompletionItemKind) whose
// icons the kinds of symbol (SymbolKind, 1 File to 26 TypeParameter, 0 for
// none) show with, so that a function is the same mark in the outline as in
// the completions.
var symbolKinds = [27]int32{0, 17, 9, 9, 9, 7, 2, 10, 5, 4, 13, 8, 3, 6, 21, 1, 12, 12, 6, 22, 14, 12, 20, 22, 23, 24, 25}

// SymbolIcon is the icon of a kind of symbol, as the node gives it.
func SymbolIcon(kind int32) *ui.SVG { return kindIcons[symbolKinds[kind]] }
