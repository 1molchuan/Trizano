package store

import (
	"time"
)

// TrashItem is a file or directory FileService.DeleteFiles put in the trash.
type TrashItem struct {
	ID         string
	Workspace  string
	Path       string
	DeleteTime time.Time
	Device     string
	Directory  bool
	Size       int64
	Items      int32
}

func (s *Store) PutTrashItem(t TrashItem) error {
	_, err := s.db.Exec(`INSERT INTO trash_items (id, workspace, path, delete_time, device, directory, size, items)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Workspace, t.Path, t.DeleteTime.UnixMilli(), t.Device, t.Directory, t.Size, t.Items)
	return err
}

// TrashItems lists the trash of workspace, newest first.
func (s *Store) TrashItems(workspace string) ([]TrashItem, error) {
	return s.trashQuery(`WHERE workspace = ? ORDER BY delete_time DESC, id`, workspace)
}

// TrashItemsByID gives the items with ids; one that is not there is left out.
func (s *Store) TrashItemsByID(ids []string) ([]TrashItem, error) {
	var out []TrashItem
	for _, id := range ids {
		items, err := s.trashQuery(`WHERE id = ?`, id)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

// TrashItemsBefore lists the items deleted before t.
func (s *Store) TrashItemsBefore(t time.Time) ([]TrashItem, error) {
	return s.trashQuery(`WHERE delete_time < ?`, t.UnixMilli())
}

func (s *Store) trashQuery(where string, args ...any) ([]TrashItem, error) {
	rows, err := s.db.Query(`SELECT id, workspace, path, delete_time, device, directory, size, items FROM trash_items `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrashItem
	for rows.Next() {
		var t TrashItem
		var ms int64
		if err := rows.Scan(&t.ID, &t.Workspace, &t.Path, &ms, &t.Device, &t.Directory, &t.Size, &t.Items); err != nil {
			return nil, err
		}
		t.DeleteTime = time.UnixMilli(ms)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) DeleteTrashItem(id string) error {
	_, err := s.db.Exec(`DELETE FROM trash_items WHERE id = ?`, id)
	return err
}
