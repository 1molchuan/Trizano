package roster

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"math/big"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
)

func TestSignVerify(t *testing.T) {
	k := newKey(t)
	s, err := NewAdd(k.priv, 1, device("d1", newKey(t)), t0)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Verify(s)
	if err != nil {
		t.Fatal(err)
	}
	if want := ID(sha256.Sum256([]byte(string(k.spki) + "molchuan-roster-v1\n" + string(s.Body)))); v.ID != want {
		t.Fatalf("ID = %x, want sha256 of signer and signing input %x", v.ID, want)
	}
	if string(s.Signer) != string(k.spki) || v.Statement.GetAdd().GetMember().GetId() != "d1" || v.Statement.Version != Version {
		t.Fatalf("decoded %v signed by %x", v.Statement, s.Signer)
	}
}

// signRaw signs an arbitrary body over an arbitrary signing input.
func signRaw(t *testing.T, k testKey, input string, body []byte) *rosterv1.Signed {
	t.Helper()
	sig, err := nodeauth.Sign(k.priv, input)
	if err != nil {
		t.Fatal(err)
	}
	return &rosterv1.Signed{Body: body, Signer: k.spki, Signature: sig}
}

func marshal(t *testing.T, st *rosterv1.Statement) []byte {
	t.Helper()
	b, err := proto.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func addStatement(m *rosterv1.Member) *rosterv1.Statement {
	st := statement(1, t0)
	st.Kind = &rosterv1.Statement_Add{Add: &rosterv1.Add{Member: m}}
	return st
}

func TestVerifyRejectsBadSignatures(t *testing.T) {
	k, other := newKey(t), newKey(t)
	body := marshal(t, addStatement(device("d1", newKey(t))))
	tampered := slices.Clone(body)
	tampered[len(tampered)-1] ^= 1
	byOther := signRaw(t, other, "molchuan-roster-v1\n"+string(body), body)
	byOther.Signer = k.spki
	for name, s := range map[string]*rosterv1.Signed{
		"wrong key":         byOther,
		"no prefix":         signRaw(t, k, string(body), body),
		"wrong prefix":      signRaw(t, k, "molchuan-ticket-v1\n"+string(body), body),
		"tampered body":     {Body: tampered, Signer: k.spki, Signature: signRaw(t, k, "molchuan-roster-v1\n"+string(body), body).Signature},
		"no signature":      {Body: body, Signer: k.spki},
		"signer not a key":  {Body: body, Signer: []byte("nope"), Signature: byOther.Signature},
		"signer not P-256":  {Body: body, Signer: p384(t), Signature: byOther.Signature},
		"body not protobuf": signRaw(t, k, "molchuan-roster-v1\n\xff\xff", []byte("\xff\xff")),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Verify(s)
			wantCode(t, err, connect.CodeInvalidArgument)
		})
	}
}

func p384(t *testing.T) []byte {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return spki
}

func TestVerifyRejectsMalformedMembers(t *testing.T) {
	k := newKey(t)
	pk := newKey(t)
	passkeyNode := node("n1", pk)
	passkeyNode.PublicKey, passkeyNode.Passkey = nil, `{"id":"AQID"}`
	passkeyAndKey := device("d1", pk)
	passkeyAndKey.Passkey = `{"id":"AQID"}`
	for name, st := range map[string]*rosterv1.Statement{
		"add without member": addStatement(nil),
		"unknown role":       addStatement(&rosterv1.Member{Role: 7, Id: "x", PublicKey: pk.spki}),
		"unspecified role":   addStatement(&rosterv1.Member{Id: "x", PublicKey: pk.spki}),
		"empty id":           addStatement(device("", pk)),
		"no key":             addStatement(&rosterv1.Member{Role: rosterv1.Role_ROLE_NODE, Id: "n1"}),
		"bad key":            addStatement(&rosterv1.Member{Role: rosterv1.Role_ROLE_NODE, Id: "n1", PublicKey: []byte("nope")}),
		"passkey on a node":  addStatement(passkeyNode),
		"passkey and key":    addStatement(passkeyAndKey),
		"passkey without id": addStatement(&rosterv1.Member{Role: rosterv1.Role_ROLE_DEVICE, Id: "d1", Passkey: `{"type":"public-key"}`}),
		"passkey not json":   addStatement(&rosterv1.Member{Role: rosterv1.Role_ROLE_DEVICE, Id: "d1", Passkey: `{`}),
		"bad epoch member": func() *rosterv1.Statement {
			st := statement(1, t0)
			st.Kind = &rosterv1.Statement_EpochStart{EpochStart: &rosterv1.Epoch{Members: []*rosterv1.Member{entry("e", k), device("", pk)}}}
			return st
		}(),
		"epoch 0": func() *rosterv1.Statement {
			st := addStatement(device("d1", pk))
			st.Epoch = 0
			return st
		}(),
		"short tag": func() *rosterv1.Statement {
			st := statement(1, t0)
			st.Kind = &rosterv1.Statement_Remove{Remove: &rosterv1.Remove{Tags: [][]byte{make([]byte, 32), make([]byte, 31)}}}
			return st
		}(),
	} {
		t.Run(name, func(t *testing.T) {
			s, err := Sign(k.priv, st)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Verify(s)
			wantCode(t, err, connect.CodeInvalidArgument)
		})
	}
}

func TestVerifyAcceptsPasskeyDevice(t *testing.T) {
	k := newKey(t)
	s, err := NewAdd(k.priv, 1, &rosterv1.Member{Role: rosterv1.Role_ROLE_DEVICE, Id: "d1", Passkey: `{"id":"AQID","publicKey":"BAU="}`}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(s); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRejectsNewerFormat(t *testing.T) {
	k := newKey(t)
	m := device("d1", newKey(t))
	v2 := addStatement(m)
	v2.Version = 2
	v0 := addStatement(m)
	v0.Version = 0
	noKind := statement(1, t0)
	// A kind added by a newer program: field 13 of the oneof, unknown here.
	futureKind := protowire.AppendTag(marshal(t, statement(1, t0)), 13, protowire.BytesType)
	futureKind = protowire.AppendBytes(futureKind, []byte{0x0a, 0x00})
	for name, body := range map[string][]byte{
		"version 2":   marshal(t, v2),
		"version 0":   marshal(t, v0),
		"no kind":     marshal(t, noKind),
		"future kind": futureKind,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Verify(signRaw(t, k, "molchuan-roster-v1\n"+string(body), body))
			wantCode(t, err, connect.CodeFailedPrecondition)
			if !strings.Contains(err.Error(), "名册格式比本程序新，请升级") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestMergeFailsWholeBatchOnNewerFormat(t *testing.T) {
	k := newKey(t)
	good, err := NewAdd(k.priv, 1, device("d1", newKey(t)), t0)
	if err != nil {
		t.Fatal(err)
	}
	newer := addStatement(device("d2", newKey(t)))
	newer.Version = 2
	body := marshal(t, newer)
	set := NewSet()
	added, rejected, err := set.Merge([]*rosterv1.Signed{good, signRaw(t, k, "molchuan-roster-v1\n"+string(body), body)})
	wantCode(t, err, connect.CodeFailedPrecondition)
	if set.Len() != 0 || added != nil || rejected != nil {
		t.Fatalf("a failed merge stored %d statements, returned %v %v", set.Len(), added, rejected)
	}
}

func TestMergeSkipsBadSignatures(t *testing.T) {
	k := newKey(t)
	good, err := NewAdd(k.priv, 1, device("d1", newKey(t)), t0)
	if err != nil {
		t.Fatal(err)
	}
	bad := proto.Clone(good).(*rosterv1.Signed)
	bad.Body = append(slices.Clone(bad.Body), 0)
	set := NewSet()
	added, rejected, err := set.Merge([]*rosterv1.Signed{bad, good, good})
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || set.Len() != 1 || len(rejected) != 1 {
		t.Fatalf("added %d, holds %d, rejected %v", len(added), set.Len(), rejected)
	}
	wantCode(t, rejected[0], connect.CodeInvalidArgument)
	added, rejected, err = set.Merge([]*rosterv1.Signed{good})
	if err != nil || len(added) != 0 || len(rejected) != 0 {
		t.Fatalf("re-merge: added %d, rejected %v, err %v", len(added), rejected, err)
	}
}

// A re-encoded signature (s -> n-s) is still valid and keeps the ID, so a
// statement cannot be stored twice.
func TestSignatureMalleabilityKeepsID(t *testing.T) {
	k := newKey(t)
	s, err := NewAdd(k.priv, 1, device("d1", newKey(t)), t0)
	if err != nil {
		t.Fatal(err)
	}
	var rs struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(s.Signature, &rs); err != nil {
		t.Fatal(err)
	}
	rs.S.Sub(elliptic.P256().Params().N, rs.S)
	flipped, err := asn1.Marshal(rs)
	if err != nil {
		t.Fatal(err)
	}
	other := &rosterv1.Signed{Body: s.Body, Signer: s.Signer, Signature: flipped}
	set := NewSet()
	added, rejected, err := set.Merge([]*rosterv1.Signed{s, other})
	if err != nil || len(rejected) != 0 {
		t.Fatalf("rejected %v, err %v", rejected, err)
	}
	if len(added) != 1 || set.Len() != 1 {
		t.Fatalf("stored %d statements for one body", set.Len())
	}
}

func TestSetAllSortedByID(t *testing.T) {
	k := newKey(t)
	set := NewSet()
	for range 10 {
		v := verified(t)(NewAdd(k.priv, 1, device("d", newKey(t)), t0))
		if !set.Add(v) || set.Add(v) {
			t.Fatal("Add must report only the first insertion")
		}
	}
	all := set.All()
	if len(all) != 10 || !slices.IsSortedFunc(all, func(a, b *Verified) int { return strings.Compare(string(a.ID[:]), string(b.ID[:])) }) {
		t.Fatalf("All returned %d statements, sorted: %v", len(all), all)
	}
}

// The same body signed by two keys is two statements: keeping only the first
// to arrive would make the result depend on arrival order.
func TestSameBodyTwoSigners(t *testing.T) {
	a, b := newKey(t), newKey(t)
	body := marshal(t, addStatement(device("d1", newKey(t))))
	input := "molchuan-roster-v1\n" + string(body)
	set := NewSet()
	added, rejected, err := set.Merge([]*rosterv1.Signed{signRaw(t, a, input, body), signRaw(t, b, input, body)})
	if err != nil || len(rejected) != 0 {
		t.Fatalf("rejected %v, err %v", rejected, err)
	}
	if len(added) != 2 || added[0].ID == added[1].ID {
		t.Fatalf("one body by two signers stored as %d statements", set.Len())
	}
}
