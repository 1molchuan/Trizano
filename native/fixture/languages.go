package fixture

import (
	"embed"
	"encoding/json"
)

// langsamples are small files in the languages the editor highlights with
// tokenizers of its own: index.json gives the path under lang/ each text file
// has. The parity bench's seed reads the same, for demo-app. They are not on
// the workspace trizano's disk, whose tree other tests count: put one there
// with SetFile.
//
//go:embed langsamples
var langsamples embed.FS

// LanguageSamples are those files by path.
func LanguageSamples() map[string]string {
	raw, err := langsamples.ReadFile("langsamples/index.json")
	if err != nil {
		panic(err)
	}
	var index []struct{ File, Path string }
	if err := json.Unmarshal(raw, &index); err != nil {
		panic(err)
	}
	out := map[string]string{}
	for _, f := range index {
		text, err := langsamples.ReadFile("langsamples/" + f.File)
		if err != nil {
			panic(err)
		}
		out[f.Path] = string(text)
	}
	return out
}
