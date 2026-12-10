package lsp

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestSignatureHelp gives the signatures of a call, the parameter at the
// position bold in each and their spans in the lease's bytes, the server
// counting in UTF-16; its trigger characters are in its state.
func TestSignatureHelp(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	v := w.open("a.fk", "func add(a int, 名 string) int\nfunc add(x float)\nadd(1, \n").Version
	st := w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	if !st.SignatureHelp || !slices.Equal(st.SignatureTriggers, []string{"(", ","}) || !slices.Equal(st.SignatureRetriggers, []string{")"}) {
		t.Errorf("state %v", st)
	}
	res, err := h.m.SignatureHelp(context.Background(), &nodev1.SignatureHelpRequest{Doc: w.ref("a.fk"), Version: v, Position: at(2, 7), TriggerCharacter: ","})
	if err != nil {
		t.Fatal(err)
	}
	want := &nodev1.SignatureHelpResponse{Signatures: []*nodev1.SignatureInformation{
		{Label: "add(a int, 名 string) int", Documentation: "Calls **add**.", Markdown: true, ActiveParameter: 1, Parameters: []*nodev1.SignatureParameter{
			{Start: 4, End: 9, Documentation: "the a"}, {Start: 11, End: 21, Documentation: "the 名"}}},
		{Label: "add(x float)", Documentation: "Calls **add**.", Markdown: true, ActiveParameter: -1, Parameters: []*nodev1.SignatureParameter{
			{Start: 4, End: 11, Documentation: "the x"}}},
	}}
	if !proto.Equal(res, want) {
		t.Errorf("signatures %v", res)
	}
}
