package editor

import "slices"

// Encoding is an encoding of text files, by the identifier FileService names
// it with and the name people know it by.
type Encoding struct{ ID, Label string }

// Encodings are those the node reads and writes, in the order menus list them.
var Encodings = []Encoding{
	{"utf-8", "UTF-8"}, {"utf-8-bom", "UTF-8 with BOM"}, {"utf-16le", "UTF-16 LE"}, {"utf-16be", "UTF-16 BE"},
	{"gb18030", "GB18030"}, {"big5", "Big5"}, {"shift-jis", "Shift JIS"}, {"latin-1", "ISO-8859-1"},
}

// EncodingLabel is the name of an encoding, "" for none.
func EncodingLabel(id string) string {
	if i := slices.IndexFunc(Encodings, func(e Encoding) bool { return e.ID == id }); i >= 0 {
		return Encodings[i].Label
	}
	return id
}
