// Shot draws the window with the sample data into a PNG, without a window or
// a display, to look at a view while working on it.
//
//	go run ./cmd/shot -o /tmp/shot.png -open mac-mini/s1 -w 1200 -h 800
package main

import (
	"flag"
	"image/png"
	"log"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

func main() {
	out := flag.String("o", "shot.png", "the PNG to write")
	open := flag.String("open", "", "the session to open, as node/session")
	w := flag.Float64("w", 1200, "width in DIPs")
	h := flag.Float64("h", 800, "height in DIPs")
	scale := flag.Float64("scale", 1, "device pixels per DIP")
	dark := flag.Bool("dark", false, "dark appearance")
	flag.Parse()

	tt := ui.NewTester(func() {
		m := state.New()
		act := fixture.NewInstant(m)
		if node, session, ok := strings.Cut(*open, "/"); ok {
			act.Open(state.SessionKey{Node: node, Session: session})
		}
		app.View(m, act)
	}, float32(*w), float32(*h))
	tt.SetScale(float32(*scale))
	tt.SetDark(*dark)
	tt.Advance(time.Second)

	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
