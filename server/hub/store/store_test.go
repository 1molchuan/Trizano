package store

import (
	"bytes"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreReverseNodesAndMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	// Add an SSH node (NULL public_key).
	if err := st.AddNode(Node{ID: "vps", Title: "VPS", Kind: NodeKindSSH, SSHHost: "vps-hk"}); err != nil {
		t.Fatalf("AddNode ssh: %v", err)
	}
	// Add a second SSH node to ensure partial unique index allows multiple NULL public_keys.
	if err := st.AddNode(Node{ID: "vps2", Title: "VPS 2", Kind: NodeKindSSH, SSHHost: "vps-sg"}); err != nil {
		t.Fatalf("AddNode ssh2: %v", err)
	}

	pub := []byte("fake-spki-der-key-bytes")
	rev := Node{
		ID:             "home-pc",
		Title:          "Home PC",
		Kind:           NodeKindReverse,
		PublicKey:      pub,
		KeyFingerprint: "sha256:0123456789abcdef",
	}
	if err := st.AddNode(rev); err != nil {
		t.Fatalf("AddNode reverse: %v", err)
	}

	// Duplicate public key must be rejected by the unique index.
	if err := st.AddNode(Node{ID: "dup", Title: "Dup", Kind: NodeKindReverse, PublicKey: pub}); err == nil {
		t.Fatal("duplicate public_key insert unexpectedly succeeded")
	}

	got, err := st.Node("home-pc")
	if err != nil {
		t.Fatalf("Node: %v", err)
	}
	if got.Kind != NodeKindReverse || !bytes.Equal(got.PublicKey, pub) || got.KeyFingerprint != rev.KeyFingerprint {
		t.Fatalf("Node mismatch: %+v", got)
	}
	if !got.LastSeen.IsZero() {
		t.Fatalf("expected zero LastSeen, got %v", got.LastSeen)
	}

	byKey, err := st.NodeByPublicKey(pub)
	if err != nil || byKey.ID != "home-pc" {
		t.Fatalf("NodeByPublicKey: %+v, %v", byKey, err)
	}

	seen := time.Now().Truncate(time.Millisecond)
	if err := st.UpdateNodeLastSeen("home-pc", seen); err != nil {
		t.Fatalf("UpdateNodeLastSeen: %v", err)
	}
	got, err = st.Node("home-pc")
	if err != nil {
		t.Fatalf("Node after UpdateNodeLastSeen: %v", err)
	}
	if !got.LastSeen.Equal(seen) {
		t.Fatalf("LastSeen = %v, want %v", got.LastSeen, seen)
	}

	if err := st.DeleteNode("home-pc"); err != nil {
		t.Fatalf("DeleteNode: %v", err)
	}
	if _, err := st.Node("home-pc"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected ErrNoRows after delete, got %v", err)
	}
}
