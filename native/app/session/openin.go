package session

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// Links that open a node's folders in an editor on the device the window
// runs on, over ssh when the node is another machine (web/src/lib/openIn.tsx,
// whose URL forms follow t3code's; MIT License, see web/LICENSE-t3code).

// editor is an editor that takes a link: its mark, in its own colors or the
// text's.
type editor struct {
	id     settings.Editor
	title  string
	scheme string
	mark   func(size float32) ui.Element
}

func image(svg *ui.SVG) func(float32) ui.Element {
	return func(size float32) ui.Element {
		return ui.Image(svg).Style(s.Width(size), s.Height(size), s.NoShrink(true))
	}
}

func glyph(svg *ui.SVG) func(float32) ui.Element {
	return func(size float32) ui.Element { return icon.Of(svg, size) }
}

// editors are the editors offered, in the menu's order (EDITORS).
var editors = []editor{
	{settings.EditorVSCode, "VS Code", "vscode", image(icon.Editors["vscode"].Image)},
	{settings.EditorCursor, "Cursor", "cursor", glyph(icon.Editors["cursor"].Icon)},
	{settings.EditorWindsurf, "Windsurf", "windsurf", glyph(icon.Editors["windsurf"].Icon)},
	{settings.EditorVSCodeInsiders, "VS Code Insiders", "vscode-insiders", image(icon.Editors["vscode-insiders"].Image)},
	{settings.EditorZed, "Zed", "zed", glyph(icon.Editors["zed"].Icon)},
}

// editorOf is the editor of the id; one this build no longer has, as a
// stored setting may name, is the first.
func editorOf(id settings.Editor) editor {
	for _, e := range editors {
		if e.id == id {
			return e
		}
	}
	return editors[0]
}

// phoneMax is the width under which a window with a coarse pointer alone is
// a phone's, which has no editor to take the links (Tailwind's md).
const phoneMax = 768

// canOpenIn reports whether this device offers to open in an editor: not on
// a phone (useCanOpenIn).
func canOpenIn(c *ui.Context) bool {
	return c.Size().Get().Width >= phoneMax || c.Preferences().Pointer != ui.PointerCoarse
}

// target is where an editor opens a node's path: host "" is the device
// itself, wsl names the WSL distribution the path is in, "" for none.
type target struct {
	host, wsl, path string
	line            int
	directory       bool
}

var windowsPath = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// encodedPath is the path as a URL's path, each segment encoded; a Windows
// path goes as "/C:/…" with the drive's colon kept.
func encodedPath(path string) string {
	windows := windowsPath.MatchString(path)
	if windows {
		path = "/" + strings.ReplaceAll(path, `\`, "/")
	}
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if !(windows && i == 1) {
			parts[i] = encodeComponent(p)
		}
	}
	return strings.Join(parts, "/")
}

// encodeComponent is JavaScript's encodeURIComponent.
func encodeComponent(v string) string {
	const keep = "-_.!~*'()"
	var b strings.Builder
	for _, c := range []byte(v) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(keep, c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}

// sshDestination is "user@host" or "host" as Remote-SSH's authority; it
// splits on "+", so a destination holding one goes as hex JSON.
func sshDestination(host string) string {
	if !strings.Contains(host, "+") {
		return host
	}
	type dest struct {
		HostName string `json:"hostName"`
		User     string `json:"user,omitempty"`
	}
	d := dest{HostName: host}
	if at := strings.LastIndex(host, "@"); at >= 0 {
		d = dest{HostName: host[at+1:], User: host[:at]}
	}
	data, _ := json.Marshal(d)
	return hex.EncodeToString(data)
}

var hostPort = regexp.MustCompile(`^([^:]*):(\d+)$`)

// zedDestination is "user@host:port" as Zed's ssh authority: user and host
// encoded, the "@" and the port's ":" kept.
func zedDestination(host string) string {
	at := strings.LastIndex(host, "@")
	user := ""
	if at >= 0 {
		user = encodeComponent(host[:at]) + "@"
	}
	rest := host[at+1:]
	if m := hostPort.FindStringSubmatch(rest); m != nil {
		return user + encodeComponent(m[1]) + ":" + m[2]
	}
	return user + encodeComponent(rest)
}

// openInURL is the link that opens t in the editor (openInUrl).
func openInURL(ed editor, t target) (string, error) {
	path := encodedPath(t.path)
	position := "?windowId=_blank"
	if !t.directory {
		position = ":" + itoa(max(t.line, 1)) + ":1"
	}
	if t.wsl != "" {
		// Remote-SSH and Remote-WSL do not chain, and Zed reaches no WSL by URL.
		if t.host != "" || ed.id == settings.EditorZed {
			return "", errors.New("WSL " + t.wsl + " 的文件只能在它所在的 Windows 上用 VS Code 一类的编辑器打开；在别的设备上，请在「编辑器 › SSH 主机」里填一个能直接连到这个分发的 ssh 主机")
		}
		return ed.scheme + "://vscode-remote/wsl+" + encodeComponent(t.wsl) + path + position, nil
	}
	local := ""
	if t.line > 0 {
		local = ":" + itoa(t.line) + ":1"
	}
	switch {
	case ed.id == settings.EditorZed && t.host == "":
		return "zed://file" + path + local, nil
	case ed.id == settings.EditorZed:
		return "zed://ssh/" + zedDestination(t.host) + path + local, nil
	case t.host == "":
		return ed.scheme + "://file" + path + local, nil
	}
	// A bare remote path opens as a folder, a position makes it a file;
	// without windowId=_blank a folder replaces the last active window.
	return ed.scheme + "://vscode-remote/ssh-remote+" + encodeComponent(sshDestination(t.host)) + path + position, nil
}

// loopback are the hosts of the device itself.
var loopback = map[string]bool{"localhost": true, "127.0.0.1": true, "[::1]": true, "::1": true}

// defaultEditorHost is the node's ssh destination, or the hub's own host for
// the hub's machine; "" when that is this device or the node is a reverse
// one.
func defaultEditorHost(n *hubv1.Node, hubHost string) string {
	switch {
	case n.GetKind() == hubv1.NodeKind_NODE_KIND_REVERSE:
		return ""
	case n.GetSshHost() != "":
		return n.GetSshHost()
	case loopback[hubHost]:
		return ""
	case n.GetInfo() != nil:
		// A node that has not reported yet has no user to log in as.
		return n.GetInfo().GetUser() + "@" + hubHost
	}
	return hubHost
}

// editorTarget is where an editor on this device opens the node's files:
// this device's setting's host, else the default one and the node's WSL
// distribution.
func editorTarget(hosts map[string]string, id string, n *hubv1.Node, hubHost string) (host, wsl string, err error) {
	if own := hosts[id]; own != "" {
		return own, "", nil
	}
	if n.GetKind() == hubv1.NodeKind_NODE_KIND_REVERSE {
		return "", "", errors.New("主动接入的节点没有默认 SSH 地址；请在「设置 › 编辑器 › SSH 主机」里填写这台机器可达的 SSH 主机名")
	}
	return defaultEditorHost(n, hubHost), n.GetWslDistro(), nil
}

// openAt opens a node's path in the editor, a file at a line unless 0 or a
// directory, or tells why it cannot.
func (h *host) openAt(ed editor, n *state.Node, path string, line int, directory bool) {
	host, wsl, err := editorTarget(h.set.EditorHosts.Peek(), n.ID, n.Info.Peek(), h.hubHost())
	link := ""
	if err == nil {
		link, err = openInURL(ed, target{host: host, wsl: wsl, path: path, line: line, directory: directory})
	}
	if err != nil {
		toast.Show(h.c, toast.Toast{Title: "无法在 " + ed.title + " 中打开", Description: err.Error(), Tone: toast.Error})
		return
	}
	h.hooks.OpenURL(link)
}

// openIn opens a node's directory in the editor, or tells why it cannot.
func (h *host) openIn(ed editor, n *state.Node, dir string) { h.openAt(ed, n, dir, 0, true) }

// OpenIn opens the session's directory, its worktree or else its
// workspace's, in this device's editor, as editor.open does where it can.
func OpenIn(c *ui.Context, key state.SessionKey) {
	h := hosts[c]
	n := nodeOf(h.m, key.Node)
	info := h.m.Session(key).Info.Peek()
	root := info.GetWorktreePath()
	if root == "" {
		root = workspaceOf(n, info.GetWorkspace()).GetPath()
	}
	h.openIn(editorOf(h.set.Editor.Peek()), n, root)
}

// OpenPath opens a directory of a node in this device's editor, as the
// sidebar's menus do for a workspace.
func OpenPath(c *ui.Context, node, path string) {
	h := hosts[c]
	h.openIn(editorOf(h.set.Editor.Peek()), nodeOf(h.m, node), path)
}

func itoa(n int) string { return strconv.Itoa(n) }

// OpenFile opens a path of a node, a file at a line unless 0 or a directory,
// in this device's editor (openIn).
func OpenFile(c *ui.Context, node, path string, line int, directory bool) {
	h := hosts[c]
	h.openAt(editorOf(h.set.Editor.Peek()), nodeOf(h.m, node), path, line, directory)
}

// Editor is the title of this device's editor, as the settings name it, and
// its mark, bound to the setting: for the menus that open a file in it.
func Editor(c *ui.Context) (title string, mark func(size float32) ui.Element) {
	h := hosts[c]
	ed := editorOf(h.set.Editor.Get())
	return ed.title, ed.mark
}

// CanOpenIn reports, bound, whether this device offers to open in an editor:
// not on a phone.
func CanOpenIn(c *ui.Context) bool { return canOpenIn(c) }
