// Package store persists the hub's configuration: the machines it drives.
package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// migrations[i] moves the database from user_version i to i+1.
var migrations = []string{
	`CREATE TABLE nodes (
		id       TEXT PRIMARY KEY,
		title    TEXT NOT NULL,
		ssh_host TEXT NOT NULL,
		added    INTEGER NOT NULL
	);`,
	`CREATE TABLE devices (
		id         TEXT PRIMARY KEY,
		title      TEXT NOT NULL,
		kind       INTEGER NOT NULL,
		-- SubjectPublicKeyInfo DER of a device key; NULL for passkeys.
		public_key BLOB,
		-- go-webauthn Credential as JSON for passkeys; NULL for device keys.
		credential BLOB,
		created    INTEGER NOT NULL,
		last_seen  INTEGER NOT NULL
	);
	CREATE TABLE tokens (
		hash      BLOB PRIMARY KEY,
		device_id TEXT NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
		expires   INTEGER NOT NULL,
		renewed   INTEGER NOT NULL
	);`,
	`CREATE TABLE model_prices (
		model_pattern  TEXT PRIMARY KEY,
		input_pm       REAL NOT NULL,
		output_pm      REAL NOT NULL,
		cache_read_pm  REAL NOT NULL,
		cache_write_pm REAL NOT NULL
	);`,
	// A node in a WSL distribution: of the Windows machine at ssh_host, or
	// of the hub's own when ssh_host is empty.
	`ALTER TABLE nodes ADD COLUMN wsl_distro TEXT NOT NULL DEFAULT '';`,
}

type Store struct {
	db *sql.DB
}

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
	for ; version < len(migrations); version++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[version]); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

// Node is a node the hub reaches over ssh, in a WSL distribution, or both.
type Node struct {
	ID    string
	Title string
	// SSHHost is the ssh destination; empty for the hub's own machine.
	SSHHost string
	// WSLDistro is the WSL distribution the node runs in; empty for the
	// machine itself.
	WSLDistro string
}

// Nodes returns the nodes in the order they were added.
func (s *Store) Nodes() ([]Node, error) {
	rows, err := s.db.Query(`SELECT id, title, ssh_host, wsl_distro FROM nodes ORDER BY added`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Title, &n.SSHHost, &n.WSLDistro); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) AddNode(n Node) error {
	_, err := s.db.Exec(`INSERT INTO nodes (id, title, ssh_host, wsl_distro, added) VALUES (?, ?, ?, ?, unixepoch('subsec') * 1000)`, n.ID, n.Title, n.SSHHost, n.WSLDistro)
	return err
}

func (s *Store) DeleteNode(id string) error {
	_, err := s.db.Exec(`DELETE FROM nodes WHERE id = ?`, id)
	return err
}

// Device is a browser or app that may sign in.
type Device struct {
	ID         string
	Title      string
	Kind       int32
	PublicKey  []byte
	Credential []byte
	Created    time.Time
	LastSeen   time.Time
}

const deviceColumns = `id, title, kind, public_key, credential, created, last_seen`

func scanDevice(row interface{ Scan(...any) error }) (Device, error) {
	var d Device
	var created, lastSeen int64
	err := row.Scan(&d.ID, &d.Title, &d.Kind, &d.PublicKey, &d.Credential, &created, &lastSeen)
	d.Created, d.LastSeen = time.UnixMilli(created), time.UnixMilli(lastSeen)
	return d, err
}

func (s *Store) Devices() ([]Device, error) {
	rows, err := s.db.Query(`SELECT ` + deviceColumns + ` FROM devices ORDER BY created`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Device returns the device with the id, or sql.ErrNoRows.
func (s *Store) Device(id string) (Device, error) {
	return scanDevice(s.db.QueryRow(`SELECT `+deviceColumns+` FROM devices WHERE id = ?`, id))
}

func (s *Store) AddDevice(d Device) error {
	_, err := s.db.Exec(`INSERT INTO devices (`+deviceColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.Title, d.Kind, d.PublicKey, d.Credential, d.Created.UnixMilli(), d.LastSeen.UnixMilli())
	return err
}

// SetCredential replaces a passkey device's stored credential, whose sign
// count moves with every login.
func (s *Store) SetCredential(id string, credential []byte) error {
	_, err := s.db.Exec(`UPDATE devices SET credential = ? WHERE id = ?`, credential, id)
	return err
}

// DeleteDevice removes the device and its tokens.
func (s *Store) DeleteDevice(id string) error {
	_, err := s.db.Exec(`DELETE FROM devices WHERE id = ?`, id)
	return err
}

func (s *Store) AddToken(hash []byte, deviceID string, expires time.Time) error {
	now := time.Now().UnixMilli()
	_, err := s.db.Exec(`INSERT INTO tokens (hash, device_id, expires, renewed) VALUES (?, ?, ?, ?)`, hash, deviceID, expires.UnixMilli(), now)
	return err
}

// Token returns the device and expiry of an unexpired token, or sql.ErrNoRows.
func (s *Store) Token(hash []byte) (deviceID string, expires, renewed time.Time, err error) {
	var exp, ren int64
	err = s.db.QueryRow(`SELECT device_id, expires, renewed FROM tokens WHERE hash = ? AND expires > ?`, hash, time.Now().UnixMilli()).
		Scan(&deviceID, &exp, &ren)
	return deviceID, time.UnixMilli(exp), time.UnixMilli(ren), err
}

// RenewToken moves a token's expiry and records the device as seen.
func (s *Store) RenewToken(hash []byte, deviceID string, expires time.Time) error {
	now := time.Now().UnixMilli()
	if _, err := s.db.Exec(`UPDATE tokens SET expires = ?, renewed = ? WHERE hash = ?`, expires.UnixMilli(), now, hash); err != nil {
		return err
	}
	_, err := s.db.Exec(`UPDATE devices SET last_seen = ? WHERE id = ?`, now, deviceID)
	return err
}

func (s *Store) DeleteToken(hash []byte) error {
	_, err := s.db.Exec(`DELETE FROM tokens WHERE hash = ?`, hash)
	return err
}

// ModelPriceRow is a user-defined per-million-token USD override stored on the hub.
type ModelPriceRow struct {
	ModelPattern         string
	InputPerMillion      float64
	OutputPerMillion     float64
	CacheReadPerMillion  float64
	CacheWritePerMillion float64
}

func (s *Store) CustomPrices() ([]ModelPriceRow, error) {
	rows, err := s.db.Query(`SELECT model_pattern, input_pm, output_pm, cache_read_pm, cache_write_pm FROM model_prices ORDER BY model_pattern`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ModelPriceRow
	for rows.Next() {
		var r ModelPriceRow
		if err := rows.Scan(&r.ModelPattern, &r.InputPerMillion, &r.OutputPerMillion, &r.CacheReadPerMillion, &r.CacheWritePerMillion); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ReplaceCustomPrices(prices []ModelPriceRow) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM model_prices`); err != nil {
		return err
	}
	for _, p := range prices {
		if _, err := tx.Exec(
			`INSERT INTO model_prices (model_pattern, input_pm, output_pm, cache_read_pm, cache_write_pm) VALUES (?, ?, ?, ?, ?)`,
			p.ModelPattern, p.InputPerMillion, p.OutputPerMillion, p.CacheReadPerMillion, p.CacheWritePerMillion,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}
