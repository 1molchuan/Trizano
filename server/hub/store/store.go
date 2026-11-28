// Package store persists the hub's configuration: the machines it drives.
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE nodes (
	id       TEXT PRIMARY KEY,
	title    TEXT NOT NULL,
	ssh_host TEXT NOT NULL,
	added    INTEGER NOT NULL
);
`

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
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

// SSHNode is a machine the hub reaches over ssh.
type SSHNode struct {
	ID      string
	Title   string
	SSHHost string
}

// SSHNodes returns the machines in the order they were added.
func (s *Store) SSHNodes() ([]SSHNode, error) {
	rows, err := s.db.Query(`SELECT id, title, ssh_host FROM nodes ORDER BY added`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SSHNode
	for rows.Next() {
		var n SSHNode
		if err := rows.Scan(&n.ID, &n.Title, &n.SSHHost); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) AddSSHNode(n SSHNode) error {
	_, err := s.db.Exec(`INSERT INTO nodes (id, title, ssh_host, added) VALUES (?, ?, ?, unixepoch('subsec') * 1000)`, n.ID, n.Title, n.SSHHost)
	return err
}

func (s *Store) DeleteSSHNode(id string) error {
	_, err := s.db.Exec(`DELETE FROM nodes WHERE id = ?`, id)
	return err
}
