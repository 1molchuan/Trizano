//go:build !js

package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/settings"
)

// Recheck associations when the user comes back from installing an editor.
func watchEditors(c *ui.Context) {
	editors := ui.NewSignalFunc[[]settings.ExternalEditor](nil, nil)
	settings.Use().Editors = editors
	scanning := false
	ui.Watch(c.WindowActive().Get, func(active, _ bool) {
		if !active || scanning {
			return
		}
		scanning = true
		go func() {
			found := installedEditors()
			c.Post(func() {
				scanning = false
				if current := editors.Peek(); current == nil || !slices.Equal(current, found) {
					editors.Set(found)
				}
			})
		}()
	})
}

// OpenURL uses the desktop's scheme handler even for SSH and WSL paths.
func installedEditors() []settings.ExternalEditor {
	found := []settings.ExternalEditor{}
	seen := make(map[settings.Editor]bool)
	probe := func(ed settings.ExternalEditor) {
		if seen[ed.ID] {
			return
		}
		seen[ed.ID] = true
		app, err := mygo.Shell.DefaultApp(string(ed.ID) + "://file/")
		if err != nil {
			return
		}
		// Windows may return an executable left in the registry after uninstall.
		if runtime.GOOS == "windows" && filepath.IsAbs(app.Path) {
			if _, err := os.Stat(app.Path); err != nil {
				return
			}
		}
		found = append(found, ed)
	}
	for _, ed := range settings.EditorLinks {
		probe(ed)
	}
	// VS Code derivatives publish their own scheme in product.json.
	for _, pattern := range productPatterns() {
		paths, _ := filepath.Glob(pattern)
		for _, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var product struct {
				NameShort   string          `json:"nameShort"`
				URLProtocol settings.Editor `json:"urlProtocol"`
			}
			if json.Unmarshal(data, &product) == nil && product.URLProtocol != "" && product.NameShort != "" {
				probe(settings.ExternalEditor{ID: product.URLProtocol, Title: product.NameShort})
			}
		}
	}
	return found
}

func productPatterns() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "*", "resources", "app", "product.json"),
			filepath.Join(os.Getenv("ProgramFiles"), "*", "resources", "app", "product.json"),
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		const apps = "Applications/*.app/Contents/Resources/app/product.json"
		return []string{"/" + apps, filepath.Join(home, apps)}
	default:
		return []string{"/usr/share/*/resources/app/product.json", "/opt/*/resources/app/product.json"}
	}
}
