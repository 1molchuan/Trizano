// Shot draws the window with the sample data into a PNG, without a window or
// a display, to look at a view while working on it.
//
//	go run ./cmd/shot -o /tmp/shot.png -open mac-mini/s1 -w 1200 -h 800
//
// -connect draws the pairing screen instead, and -pair that screen with the
// code of a pairing with a hub it runs for the purpose.
package main

import (
	"flag"
	"image/png"
	"log"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// pairWait is how long -pair waits for the hub's code.
const pairWait = 10 * time.Second

func main() {
	out := flag.String("o", "shot.png", "the PNG to write")
	open := flag.String("open", "", "the session to open, as node/session")
	w := flag.Float64("w", 1200, "width in DIPs")
	h := flag.Float64("h", 800, "height in DIPs")
	scale := flag.Float64("scale", 1, "device pixels per DIP")
	dark := flag.Bool("dark", false, "dark appearance")
	pairing := flag.Bool("connect", false, "the pairing screen")
	pair := flag.Bool("pair", false, "the pairing screen showing a code")
	flag.Parse()

	tt := ui.NewTester(func() {
		theme.Use()
		if *pairing || *pair {
			connect.View(func(*client.Hub) {})
			return
		}
		m := state.New()
		act := fixture.NewInstant(m)
		if node, session, ok := strings.Cut(*open, "/"); ok {
			act.Open(state.SessionKey{Node: node, Session: session})
		}
		app.View(m, act)
	}, float32(*w), float32(*h))
	tt.SetLocale(theme.Locale)
	tt.SetScale(float32(*scale))
	tt.SetDark(*dark)
	if *pair {
		tt.Type(serveHub())
		tt.Key(0, ui.KeyEnter)
		code := regexp.MustCompile(`^\d{6}$`)
		for deadline := time.Now().Add(pairWait); !slices.ContainsFunc(tt.Texts(), code.MatchString); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				log.Fatalf("no code shows: %q", tt.Texts())
			}
			tt.Frame()
		}
	}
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
