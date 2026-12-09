package store

import (
	"time"
)

// DiscardBackup is what DiscardFiles saved of a work tree's files before it
// discarded them.
type DiscardBackup struct {
	ID        string
	Workspace string
	// Worktree is the request's worktree, "" for the workspace's own.
	Worktree string
	Time     time.Time
	// Expire is when the backup and the blobs only it refers to may go.
	Expire time.Time
	Files  []DiscardBackupFile
}

// DiscardBackupFile is one file of a DiscardBackup, as it was before the
// discard and as the discard left it.
type DiscardBackupFile struct {
	Path string
	// Existed is false for a tracked file that was deleted.
	Existed bool
	// Tracked is false for an untracked file.
	Tracked bool
	Mode    uint32
	// Symlink is the target when the file was a symbolic link.
	Symlink string
	// BlobSHA names the saved content of a regular file that existed.
	BlobSHA string
	// After fingerprints the path as the discard left it.
	After string
}

func (s *Store) PutDiscardBackup(b *DiscardBackup) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO discard_backups (id, workspace, worktree, create_time, expire_time) VALUES (?, ?, ?, ?, ?)`,
		b.ID, b.Workspace, b.Worktree, b.Time.UnixMilli(), b.Expire.UnixMilli()); err != nil {
		return err
	}
	for _, f := range b.Files {
		if _, err := tx.Exec(`INSERT INTO discard_backup_files (backup_id, path, existed, tracked, mode, symlink, blob_sha, after) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			b.ID, f.Path, f.Existed, f.Tracked, f.Mode, f.Symlink, f.BlobSHA, f.After); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DiscardBackups gives the backups of a work tree that have not expired, the
// newest first.
func (s *Store) DiscardBackups(workspace, worktree string) ([]*DiscardBackup, error) {
	return s.discardBackups(`WHERE workspace = ? AND worktree = ? AND expire_time > ?`, workspace, worktree, time.Now().UnixMilli())
}

// DiscardBackup gives the backup id, or nil when there is none or it expired.
func (s *Store) DiscardBackup(id string) (*DiscardBackup, error) {
	bs, err := s.discardBackups(`WHERE id = ? AND expire_time > ?`, id, time.Now().UnixMilli())
	if len(bs) == 0 {
		return nil, err
	}
	return bs[0], err
}

func (s *Store) discardBackups(where string, args ...any) ([]*DiscardBackup, error) {
	rows, err := s.db.Query(`SELECT id, workspace, worktree, create_time, expire_time FROM discard_backups `+where+` ORDER BY create_time DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	var out []*DiscardBackup
	for rows.Next() {
		var b DiscardBackup
		var t, e int64
		if err := rows.Scan(&b.ID, &b.Workspace, &b.Worktree, &t, &e); err != nil {
			rows.Close()
			return nil, err
		}
		b.Time, b.Expire = time.UnixMilli(t), time.UnixMilli(e)
		out = append(out, &b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for _, b := range out {
		frows, err := s.db.Query(`SELECT path, existed, tracked, mode, symlink, blob_sha, after FROM discard_backup_files WHERE backup_id = ? ORDER BY path`, b.ID)
		if err != nil {
			return nil, err
		}
		for frows.Next() {
			var f DiscardBackupFile
			if err := frows.Scan(&f.Path, &f.Existed, &f.Tracked, &f.Mode, &f.Symlink, &f.BlobSHA, &f.After); err != nil {
				frows.Close()
				return nil, err
			}
			b.Files = append(b.Files, f)
		}
		if err := frows.Err(); err != nil {
			return nil, err
		}
		frows.Close()
	}
	return out, nil
}

// DeleteExpiredDiscardBackups drops the backups that expired before now.
func (s *Store) DeleteExpiredDiscardBackups(now time.Time) error {
	_, err := s.db.Exec(`DELETE FROM discard_backups WHERE expire_time <= ?`, now.UnixMilli())
	return err
}
