//go:build !js

package desktop

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/markdown"
)

// mermaidPage is the page that typesets formulas, and MathJax's build beside
// it in vendor/, which web/prepare-embeds.sh copies there. (Diagrams are
// limu's, laid out in the window's own process.)
//
//go:embed mermaid
var mermaidPage embed.FS

func init() { markdown.MathSubcommand = "typeset" }

// serveMath is the child that typesets the window's formulas
// (markdown.ServeMath): MathJax in a web view of a window it never shows, its
// page served from the program at tzn://localhost/. It ends as its input
// does.
func serveMath() {
	page, _ := fs.Sub(mermaidPage, "mermaid")
	mux := http.NewServeMux()
	mux.Handle("/", mygo.FileServer(page))
	if err := mygo.Protocol.Handle("tzn", mux); err != nil {
		log.Fatal(err)
	}
	// No icon in the Dock for it.
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Content: ui.View(func() {})})
		v, err := w.NewWebView(mygo.WebViewOptions{})
		if err != nil {
			log.Fatal(err)
		}
		ready := make(chan struct{})
		var once sync.Once
		v.Page().OnDidFinishLoad(func() { once.Do(func() { close(ready) }) })
		if err := v.Page().LoadURL("tzn://localhost/typeset.html"); err != nil {
			log.Fatal(err)
		}
		go func() {
			markdown.ServeMath(os.Stdin, os.Stdout, func(tex string, display bool) (string, error) {
				<-ready
				arg, _ := json.Marshal(tex)
				svg, err := v.Page().Eval("typeset(" + string(arg) + ",{display:" + strconv.FormatBool(display) + "})")
				// What MathJax said, as the web shows it.
				if ee := (*mygo.EvalError)(nil); errors.As(err, &ee) {
					return "", errors.New(ee.Message)
				}
				if err != nil {
					return "", err
				}
				return svg.(string), nil
			})
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
