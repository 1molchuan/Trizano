// Package store persists a node's workspaces, sessions and timeline items.
// Rows hold protobuf-encoded messages so the schema does not track fields.
package store

import (
	"database/sql"
	"fmt"

	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

const schema = `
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
`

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
	if version == 1 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	if _, err := tx.Exec(`PRAGMA user_version = 1`); err != nil {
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
