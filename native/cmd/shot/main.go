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
	"fmt"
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
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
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
	variant := flag.String("variant", "", "the preset palette, as the theme picker names it")
	bg := flag.String("bg", "", "a custom background color, #rrggbb")
	accent := flag.String("accent", "", "a custom accent color, #rrggbb")
	pairing := flag.Bool("connect", false, "the pairing screen")
	pair := flag.Bool("pair", false, "the pairing screen showing a code")
	flag.Parse()

	// The palette is chosen in a store of the shot's own, not the device's.
	st := store.NewMemory()
	if *variant != "" {
		st.Local.Set("trizano:theme-variant", *variant)
	}
	if *bg != "" || *accent != "" {
		st.Local.Set("trizano:custom-colors", fmt.Sprintf(`{"background":%q,"accent":%q}`, *bg, *accent))
	}
	tt := ui.NewTester(func() {
		theme.UseIn(st, settings.New(st))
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
