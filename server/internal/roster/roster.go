// Package roster is the signed member list every entry and node shares
// (docs/decentralization-spec.md S8), plus the session tickets entries issue
// against it (S10).
//
// A roster is a grow-only set of statements, each signed by an entry or by
// the root, the first entry's identity key. A statement starts an epoch with
// a list of members, adds one member, or removes the members admitted under
// some tags. Sets merge by union and Evaluate computes the effective devices,
// nodes and entries from the set alone, so every holder of the same
// statements sees the same members whatever order they arrived in.
//
// Only the root starts epochs; the newest epoch's statements alone count.
// Within it a remove counts when its signer is an entry by the structure of
// the set, removed or not, and an add counts while its tag is not removed and
// its signer is an effective entry. Removing a member names every tag it was
// admitted under, so a concurrent re-add of the same key survives.
//
// A Set has a single owner; it is not safe for concurrent use. A Roster is
// immutable once Evaluate returns it.
package roster

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
)

// Version is the only statement format version this package reads.
const Version = 1

const statementContext = "molchuan-roster-v1\n"

// ErrNewerFormat fails a whole sync that carries a statement this program
// cannot read; skipping it could evaluate a different roster than peers do.
var ErrNewerFormat = connect.NewError(connect.CodeFailedPrecondition, "名册格式比本程序新，请升级")

// ID identifies a statement: sha256(signer || signing input), the signer
// being SPKI DER and so self-delimiting. The signature is not part of it, so
// re-encoding a signature keeps the ID. The signer is: the same body signed
// by two keys is two statements, else a set would keep whichever copy came
// first and evaluate differently when only one signer counts.
type ID [sha256.Size]byte

// Tag names one admission of a member: an add's ID, or for the i-th member of
// an epoch statement sha256(epoch statement ID || uint32be(i)). Removes list
// tags.
type Tag [sha256.Size]byte

// Verified is a statement whose signature checked out and whose format this
// package reads. Whether its signer may sign is up to Evaluate.
type Verified struct {
	ID        ID
	Signed    *rosterv1.Signed
	Statement *rosterv1.Statement
}

func signingInput(body []byte) string { return statementContext + string(body) }

func statementID(signer []byte, input string) ID {
	return sha256.Sum256([]byte(string(signer) + input))
}

// Sign serializes st and signs it with key.
func Sign(key *ecdsa.PrivateKey, st *rosterv1.Statement) (*rosterv1.Signed, error) {
	v, err := sign(key, st)
	if err != nil {
		return nil, err
	}
	return v.Signed, nil
}

func sign(key *ecdsa.PrivateKey, st *rosterv1.Statement) (*Verified, error) {
	body, err := proto.Marshal(st)
	if err != nil {
		return nil, err
	}
	signer, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	input := signingInput(body)
	sig, err := nodeauth.Sign(key, input)
	if err != nil {
		return nil, err
	}
	return &Verified{
		ID:        statementID(signer, input),
		Signed:    &rosterv1.Signed{Body: body, Signer: signer, Signature: sig},
		Statement: st,
	}, nil
}

// Verify checks s's signature and decodes its statement (S8.4, receiving
// steps 1 and 2). A bad signature or a malformed statement is
// InvalidArgument and rejects s alone; ErrNewerFormat must fail the whole
// sync.
func Verify(s *rosterv1.Signed) (*Verified, error) {
	pub, err := nodeauth.ParseP256PublicKey(s.GetSigner())
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "名册条的签名者不是 P-256 公钥：%v", err)
	}
	input := signingInput(s.GetBody())
	if !nodeauth.Verify(pub, input, s.GetSignature()) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "名册条的签名不对")
	}
	st := &rosterv1.Statement{}
	if err := proto.Unmarshal(s.GetBody(), st); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "名册条无法解码：%v", err)
	}
	if st.GetVersion() != Version || st.GetKind() == nil {
		return nil, ErrNewerFormat
	}
	if err := checkStatement(st); err != nil {
		return nil, err
	}
	return &Verified{ID: statementID(s.Signer, input), Signed: s, Statement: st}, nil
}

// checkStatement rejects statements Evaluate could not place: epochs start
// at 1, and every member needs a role, an id and a key or credential.
func checkStatement(st *rosterv1.Statement) error {
	if st.Epoch == 0 {
		return connect.NewError(connect.CodeInvalidArgument, "名册条缺少纪元")
	}
	switch k := st.Kind.(type) {
	case *rosterv1.Statement_EpochStart:
		for _, m := range k.EpochStart.GetMembers() {
			if err := checkMember(m); err != nil {
				return err
			}
		}
	case *rosterv1.Statement_Add:
		return checkMember(k.Add.GetMember())
	case *rosterv1.Statement_Remove:
		for _, t := range k.Remove.GetTags() {
			if len(t) != len(Tag{}) {
				return connect.Errorf(connect.CodeInvalidArgument, "名册移除条的标签长度不对：%d", len(t))
			}
		}
	}
	return nil
}

func checkMember(m *rosterv1.Member) error {
	switch {
	case m == nil:
		return connect.NewError(connect.CodeInvalidArgument, "名册加入条缺少成员")
	case m.Role != rosterv1.Role_ROLE_DEVICE && m.Role != rosterv1.Role_ROLE_NODE && m.Role != rosterv1.Role_ROLE_ENTRY:
		return connect.Errorf(connect.CodeInvalidArgument, "名册成员的角色不对：%v", m.Role)
	case m.Id == "":
		return connect.NewError(connect.CodeInvalidArgument, "名册成员缺少 ID")
	case m.Passkey != "":
		if m.Role != rosterv1.Role_ROLE_DEVICE || len(m.PublicKey) != 0 {
			return connect.NewError(connect.CodeInvalidArgument, "只有设备能用 passkey，而且不能同时带公钥")
		}
		if len(credentialID(m.Passkey)) == 0 {
			return connect.NewError(connect.CodeInvalidArgument, "名册成员的 passkey 缺少凭据 ID")
		}
	default:
		if _, err := nodeauth.ParseP256PublicKey(m.PublicKey); err != nil {
			return connect.Errorf(connect.CodeInvalidArgument, "名册成员的公钥不对：%v", err)
		}
	}
	return nil
}

// credentialID reads the credential ID out of a go-webauthn Credential's
// JSON, or returns nil.
func credentialID(passkey string) []byte {
	var c struct {
		ID []byte `json:"id"`
	}
	if json.Unmarshal([]byte(passkey), &c) != nil {
		return nil
	}
	return c.ID
}

// Set holds verified statements, one per ID.
type Set struct {
	byID map[ID]*Verified
}

// NewSet returns an empty set.
func NewSet() *Set { return &Set{byID: map[ID]*Verified{}} }

// Add stores v and reports whether the set lacked it.
func (s *Set) Add(v *Verified) bool {
	if _, ok := s.byID[v.ID]; ok {
		return false
	}
	s.byID[v.ID] = v
	return true
}

// Merge receives one sync batch (S8.4): statements with a bad signature or
// malformed content are skipped and returned in rejected, the rest are
// stored and the new ones returned in added. A statement in a newer format
// fails the whole batch with ErrNewerFormat and stores nothing.
func (s *Set) Merge(batch []*rosterv1.Signed) (added []*Verified, rejected []error, err error) {
	var ok []*Verified
	for _, signed := range batch {
		v, err := Verify(signed)
		switch {
		case errors.Is(err, ErrNewerFormat):
			return nil, nil, err
		case err != nil:
			rejected = append(rejected, err)
		default:
			ok = append(ok, v)
		}
	}
	for _, v := range ok {
		if s.Add(v) {
			added = append(added, v)
		}
	}
	return added, rejected, nil
}

// Len returns how many statements s holds.
func (s *Set) Len() int { return len(s.byID) }

// All returns every statement in s, ascending by ID.
func (s *Set) All() []*Verified {
	all := make([]*Verified, 0, len(s.byID))
	for _, v := range s.byID {
		all = append(all, v)
	}
	slices.SortFunc(all, func(a, b *Verified) int { return strings.Compare(string(a.ID[:]), string(b.ID[:])) })
	return all
}
