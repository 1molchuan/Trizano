// Package store persists a node's workspaces, sessions, timeline items and
// agent catalogs.
// Rows hold protobuf-encoded messages so the schema does not track fields.
package store

import (
	"database/sql"
	"fmt"

	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// migrations[v] brings a database from user_version v to v+1.
var migrations = []string{`
CREATE TABLE workspaces (
	id   TEXT PRIMARY KEY,
	data BLOB NOT NULL
);
CREATE TABLE sessions (
	id     TEXT PRIMARY KEY,
	data   BLOB NOT NULL,
	handle TEXT NOT NULL
);
CREATE TABLE items (
	session_id TEXT NOT NULL,
	id         TEXT NOT NULL,
	ord        INTEGER NOT NULL,
	data       BLOB NOT NULL,
	PRIMARY KEY (session_id, id)
);
CREATE INDEX items_by_order ON items (session_id, ord);
`, `
CREATE TABLE agent_catalogs (
	agent_id TEXT PRIMARY KEY,
	version  TEXT NOT NULL,
	data     BLOB NOT NULL
);
`}

type Store struct {
	db *sql.DB
}

// Open opens the database at path, creating it on first use.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(on)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	switch {
	case version == len(migrations):
		return nil
	case version > len(migrations):
		return fmt.Errorf("the database is of schema %d, newer than this node's %d", version, len(migrations))
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, step := range migrations[version:] {
		if _, err := tx.Exec(step); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations))); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Workspaces() ([]*nodev1.Workspace, error) {
	rows, err := s.db.Query(`SELECT data FROM workspaces`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func() *nodev1.Workspace { return new(nodev1.Workspace) })
}

func (s *Store) PutWorkspace(id string, w *nodev1.Workspace) error {
	data, err := proto.Marshal(w)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO workspaces (id, data) VALUES (?, ?)
		ON CONFLICT (id) DO UPDATE SET data = excluded.data`, id, data)
	return err
}

func (s *Store) DeleteWorkspace(id string) error {
	_, err := s.db.Exec(`DELETE FROM workspaces WHERE id = ?`, id)
	return err
}

// StoredSession is a session with the agent's own handle for resuming it.
type StoredSession struct {
	Session *nodev1.Session
	Handle  string
}

func (s *Store) Sessions() ([]StoredSession, error) {
	rows, err := s.db.Query(`SELECT data, handle FROM sessions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSession
	for rows.Next() {
		var data []byte
		var handle string
		if err := rows.Scan(&data, &handle); err != nil {
			return nil, err
		}
		sess := new(nodev1.Session)
		if err := proto.Unmarshal(data, sess); err != nil {
			return nil, err
		}
		out = append(out, StoredSession{Session: sess, Handle: handle})
	}
	return out, rows.Err()
}

func (s *Store) PutSession(id string, sess *nodev1.Session, handle string) error {
	data, err := proto.Marshal(sess)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO sessions (id, data, handle) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET data = excluded.data, handle = excluded.handle`, id, data, handle)
	return err
}

// DeleteSession removes the session and its items.
func (s *Store) DeleteSession(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM items WHERE session_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Items returns the session's items in timeline order.
func (s *Store) Items(sessionID string) ([]*nodev1.Item, error) {
	rows, err := s.db.Query(`SELECT data FROM items WHERE session_id = ? ORDER BY ord`, sessionID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func() *nodev1.Item { return new(nodev1.Item) })
}

// PutItem stores the item at position ord of the session's timeline.
func (s *Store) PutItem(sessionID string, ord int, it *nodev1.Item) error {
	data, err := proto.Marshal(it)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO items (session_id, id, ord, data) VALUES (?, ?, ?, ?)
		ON CONFLICT (session_id, id) DO UPDATE SET data = excluded.data`, sessionID, it.Id, ord, data)
	return err
}

// StoredCatalog is what an agent's CLI offered when it was probed at Version.
type StoredCatalog struct {
	Version string
	Agent   *nodev1.Agent
}

// Catalogs returns the stored catalogs by agent id.
func (s *Store) Catalogs() (map[string]StoredCatalog, error) {
	rows, err := s.db.Query(`SELECT agent_id, version, data FROM agent_catalogs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]StoredCatalog)
	for rows.Next() {
		var id, version string
		var data []byte
		if err := rows.Scan(&id, &version, &data); err != nil {
			return nil, err
		}
		a := new(nodev1.Agent)
		if err := proto.Unmarshal(data, a); err != nil {
			return nil, err
		}
		out[id] = StoredCatalog{Version: version, Agent: a}
	}
	return out, rows.Err()
}

func (s *Store) PutCatalog(agentID, version string, a *nodev1.Agent) error {
	data, err := proto.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO agent_catalogs (agent_id, version, data) VALUES (?, ?, ?)
		ON CONFLICT (agent_id) DO UPDATE SET version = excluded.version, data = excluded.data`, agentID, version, data)
	return err
}

func collect[M proto.Message](rows *sql.Rows, alloc func() M) ([]M, error) {
	defer rows.Close()
	var out []M
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		m := alloc()
		if err := proto.Unmarshal(data, m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
