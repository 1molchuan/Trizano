package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"connectrpc.com/connect/v2"
)

// detectBinary resolves the Chromium/Chrome/Edge binary without downloading.
func detectBinary() (string, error) {
	if env := os.Getenv("MOLCHUAN_BROWSER_BIN"); env != "" {
		if info, err := os.Stat(env); err == nil && !info.IsDir() {
			return env, nil
		}
		return "", connect.Errorf(connect.CodeFailedPrecondition, "环境变量 MOLCHUAN_BROWSER_BIN 指定的浏览器不存在：%s", env)
	}

	for _, p := range platformCandidates() {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}

	for _, name := range pathNames() {
		if found, err := exec.LookPath(name); err == nil {
			return found, nil
		}
	}

	return "", connect.NewError(connect.CodeFailedPrecondition, installHint())
}

func platformCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	case "windows":
		var list []string
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			if base == "" {
				continue
			}
			list = append(list,
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
			)
		}
		if local := os.Getenv("LocalAppData"); local != "" {
			list = append(list, filepath.Join(local, "Google", "Chrome", "Application", "chrome.exe"))
		}
		return list
	default:
		return []string{
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/bin/microsoft-edge",
			"/snap/bin/chromium",
		}
	}
}

func pathNames() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{"msedge.exe", "chrome.exe", "chromium.exe"}
	default:
		return []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "microsoft-edge"}
	}
}

func installHint() string {
	switch runtime.GOOS {
	case "darwin":
		return "未找到可用的浏览器（Chrome / Chromium / Edge）。请安装 Google Chrome 或通过 brew install --cask chromium 安装，也可通过 MOLCHUAN_BROWSER_BIN 指定路径。"
	case "windows":
		return "未找到可用的浏览器（Edge / Chrome）。请安装 Microsoft Edge 或 Google Chrome，也可通过 MOLCHUAN_BROWSER_BIN 指定路径。"
	default:
		return "未找到可用的浏览器（Chromium / Chrome / Edge）。请先安装浏览器（例如 apt install chromium fonts-noto-cjk，安装 fonts-noto-cjk 可避免中文显示为方块），也可通过 MOLCHUAN_BROWSER_BIN 指定路径。"
	}
}
