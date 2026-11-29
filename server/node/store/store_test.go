package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// TestMigrateV1 opens a database a node of schema version 1 left: its
// sessions and items survive, and catalogs can be stored.
func TestMigrateV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	sess := &nodev1.Session{Name: "sessions/s1", Agent: "claude", Model: "opus", Title: "old"}
	item := &nodev1.Item{Id: "user-1", Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "hi"}}}
	sessData, _ := proto.Marshal(sess)
	itemData, _ := proto.Marshal(item)
	for _, stmt := range []string{migrations[0], `PRAGMA user_version = 1`} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO sessions (id, data, handle) VALUES ('s1', ?, 'h1')`, sessData); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO items (session_id, id, ord, data) VALUES ('s1', 'user-1', 0, ?)`, itemData); err != nil {
		t.Fatal(err)
	}
	db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var version int
	st.db.QueryRow(`PRAGMA user_version`).Scan(&version)
	if version != 2 {
		t.Errorf("user_version %d, want 2", version)
	}
	sessions, err := st.Sessions()
	if err != nil || len(sessions) != 1 || !proto.Equal(sessions[0].Session, sess) || sessions[0].Handle != "h1" {
		t.Errorf("sessions %v, %v", sessions, err)
	}
	items, err := st.Items("s1")
	if err != nil || len(items) != 1 || !proto.Equal(items[0], item) {
		t.Errorf("items %v, %v", items, err)
	}

	catalog := &nodev1.Agent{Models: []*nodev1.AgentModel{{Id: "default"}}, DefaultModel: "default"}
	if err := st.PutCatalog("claude", "2.1.0", catalog); err != nil {
		t.Fatal(err)
	}
	catalogs, err := st.Catalogs()
	if err != nil || catalogs["claude"].Version != "2.1.0" || !proto.Equal(catalogs["claude"].Agent, catalog) {
		t.Errorf("catalogs %v, %v", catalogs, err)
	}
}

// TestOpenNew creates the latest schema at once, and opening again is a no-op.
func TestOpenNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.db")
	for range 2 {
		st, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.PutCatalog("codex", "0.1", &nodev1.Agent{}); err != nil {
			t.Fatal(err)
		}
		st.Close()
	}
}

// A database a newer node left is refused, not migrated backwards.
func TestOpenNewer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations)+1)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("open %v", err)
	}
}
