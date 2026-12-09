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
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
)

// mermaidPage is the page that renders diagrams and typesets formulas, and
// mermaid's and MathJax's builds beside it in vendor/, which web/build.sh
// copies there.
//
//go:embed mermaid
var mermaidPage embed.FS

func init() { markdown.MermaidSubcommand = "mermaid" }

// serveMermaid is the child that renders the window's diagrams and
// formulas (markdown.ServeMermaid): mermaid and MathJax in a web view of a
// window it never shows, its page served from the program at
// tzn://localhost/. It ends as its input does.
func serveMermaid() {
	page, _ := fs.Sub(mermaidPage, "mermaid")
	mux := http.NewServeMux()
	mux.Handle("/", mygo.FileServer(page))
	mux.Handle("/fonts/", http.StripPrefix("/fonts/", mygo.FileServer(theme.FontFiles)))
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
		if err := v.Page().LoadURL("tzn://localhost/mermaid.html"); err != nil {
			log.Fatal(err)
		}
		go func() {
			markdown.ServeMermaid(os.Stdin, os.Stdout, func(kind, code string, config []byte) (string, error) {
				<-ready
				arg, _ := json.Marshal(code)
				// kind is the name of the page's function that answers it.
				svg, err := v.Page().Eval(kind + "(" + string(arg) + "," + string(config) + ")")
				// What mermaid said, as the web shows it.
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
