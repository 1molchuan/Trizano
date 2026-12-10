package fixture

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What the nodes' file services were asked, for the tests that count the
// reads; StatFiles, which a node of an earlier version has not; and a file
// deleted as something else than the window would.

// fileLog is the calls of the nodes' file services, as "ReadFile path",
// "ListDirectory dir" and "StatFiles path", and whether they lack StatFiles.
type fileLog struct {
	calls  []string
	noStat bool
}

func (d disk) log(call string) { d.asked.calls = append(d.asked.calls, call) }

// FileCalls are the calls the nodes' file services answered since the last
// ClearFileCalls, in order: "ReadFile path", "ListDirectory dir" and
// "StatFiles path" for each file asked about.
func FileCalls(act state.Actions) []string {
	return append([]string(nil), act.(*actions).disk.asked.calls...)
}

// ClearFileCalls forgets the calls answered so far.
func ClearFileCalls(act state.Actions) { act.(*actions).disk.asked.calls = nil }

// NoStatFiles makes the nodes ones that have not StatFiles, as nodes of an
// earlier version.
func NoStatFiles(act state.Actions) { act.(*actions).disk.asked.noStat = true }

// RemoveFile deletes a file of a node's workspace as something else than the
// window would, as a command in a terminal.
func RemoveFile(act state.Actions, node, workspace, path string) {
	d := act.(*actions).disk
	k := fileKey{node, workspace, path}
	delete(d.texts, k)
	d.changed(k)
}

func (f files) StatFiles(_ context.Context, req *nodev1.StatFilesRequest) (*nodev1.StatFilesResponse, error) {
	if f.a.disk.asked.noStat {
		return nil, connect.NewError(connect.CodeUnimplemented, "trizano.node.v1.FileService.StatFiles is not implemented")
	}
	res := &nodev1.StatFilesResponse{}
	for _, st := range req.GetFiles() {
		f.a.disk.log("StatFiles " + st.GetPath())
		text, ok := f.a.disk.texts[f.key(req.GetWorkspace(), st.GetPath())]
		out := &nodev1.FileStat{Path: st.GetPath(), Exists: ok}
		if ok && len(text) <= readLimit {
			out.Sha256 = shaOf(text)
		}
		res.Files = append(res.Files, out)
	}
	return res, nil
}
