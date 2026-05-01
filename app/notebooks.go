package main

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

type Notebook struct {
	ID        string    `json:"id"`
	UserID    int64     `json:"-"`
	Name      string    `json:"name"`
	ParentID  *string   `json:"parent_id,omitempty"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	NoteCount int       `json:"note_count,omitempty"`

	// Populated when a notebook is listed for a viewer who is NOT the owner.
	OwnerUsername string `json:"owner_username,omitempty"`
	Permission    string `json:"permission,omitempty"` // "owner" | "read" | "write"
}

func newNotebookID() (string, error) {
	return newNoteID() // same hex random ID generator
}

func createNotebook(db *sql.DB, userID int64, name string, parentID *string) (*Notebook, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("筆記本名稱不可為空")
	}
	id, err := newNotebookID()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if parentID != nil && *parentID == "" {
		parentID = nil
	}
	_, err = db.Exec(
		`INSERT INTO notebooks (id, user_id, name, parent_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, name, parentID, now.Unix(), now.Unix())
	if err != nil {
		return nil, err
	}
	return &Notebook{ID: id, UserID: userID, Name: name, ParentID: parentID, CreatedAt: now, UpdatedAt: now}, nil
}

func updateNotebook(db *sql.DB, userID int64, id string, name string, parentID *string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("筆記本名稱不可為空")
	}
	if parentID != nil && *parentID == "" {
		parentID = nil
	}
	if parentID != nil && *parentID == id {
		return errors.New("不能把筆記本設為自己的子層")
	}
	res, err := db.Exec(
		`UPDATE notebooks SET name=?, parent_id=?, updated_at=? WHERE id=? AND user_id=?`,
		name, parentID, time.Now().Unix(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("筆記本不存在或無權限")
	}
	return nil
}

// deleteNotebook removes the notebook. Notes inside have their notebook_id set to NULL by FK.
// Sub-notebooks cascade-delete (and their notes also get set to NULL through their own FK chain).
func deleteNotebook(db *sql.DB, userID int64, id string) error {
	res, err := db.Exec(`DELETE FROM notebooks WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("筆記本不存在或無權限")
	}
	return nil
}

func listNotebooks(db *sql.DB, userID int64) ([]*Notebook, error) {
	rows, err := db.Query(`
        SELECT nb.id, nb.user_id, nb.name, nb.parent_id, nb.sort_order, nb.created_at, nb.updated_at,
               (SELECT COUNT(*) FROM notes n WHERE n.notebook_id = nb.id AND n.is_trashed = 0) AS note_count
        FROM notebooks nb
        WHERE nb.user_id = ?
        ORDER BY nb.sort_order, nb.name
    `, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Notebook
	for rows.Next() {
		nb := &Notebook{}
		var parent sql.NullString
		var created, updated int64
		if err := rows.Scan(&nb.ID, &nb.UserID, &nb.Name, &parent, &nb.SortOrder, &created, &updated, &nb.NoteCount); err != nil {
			return nil, err
		}
		if parent.Valid {
			s := parent.String
			nb.ParentID = &s
		}
		nb.CreatedAt = time.Unix(created, 0)
		nb.UpdatedAt = time.Unix(updated, 0)
		out = append(out, nb)
	}
	return out, rows.Err()
}

func notebookExists(db *sql.DB, userID int64, id string) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM notebooks WHERE id=? AND user_id=?`, id, userID).Scan(&n)
	return n > 0, err
}

// listAccessibleNotebooks returns owned notebooks plus those shared with the
// user. Owned ones come first (Permission = "owner"), shared after.
func listAccessibleNotebooks(db *sql.DB, userID int64) ([]*Notebook, error) {
	owned, err := listNotebooks(db, userID)
	if err != nil {
		return nil, err
	}
	for _, nb := range owned {
		nb.Permission = "owner"
	}
	rows, err := db.Query(`
        SELECT nb.id, nb.user_id, nb.name, nb.parent_id, nb.sort_order,
               nb.created_at, nb.updated_at,
               (SELECT COUNT(*) FROM notes n WHERE n.notebook_id = nb.id AND n.is_trashed = 0),
               u.username, ns.permission
        FROM notebooks nb
        JOIN notebook_shares ns ON ns.notebook_id = nb.id
        JOIN users u ON u.id = nb.user_id
        WHERE ns.user_id = ?
        ORDER BY u.username, nb.name
    `, userID)
	if err != nil {
		return owned, nil
	}
	defer rows.Close()
	for rows.Next() {
		nb := &Notebook{}
		var parent sql.NullString
		var created, updated int64
		if err := rows.Scan(&nb.ID, &nb.UserID, &nb.Name, &parent, &nb.SortOrder,
			&created, &updated, &nb.NoteCount, &nb.OwnerUsername, &nb.Permission); err != nil {
			continue
		}
		if parent.Valid {
			s := parent.String
			nb.ParentID = &s
		}
		nb.CreatedAt = time.Unix(created, 0)
		nb.UpdatedAt = time.Unix(updated, 0)
		owned = append(owned, nb)
	}
	return owned, nil
}

// ───── Notebook share management ─────

type NotebookShare struct {
	UserID     int64     `json:"user_id"`
	Username   string    `json:"username"`
	Permission string    `json:"permission"`
	CreatedAt  time.Time `json:"created_at"`
}

func listNotebookShares(db *sql.DB, notebookID string) ([]*NotebookShare, error) {
	rows, err := db.Query(`
        SELECT u.id, u.username, ns.permission, ns.created_at
        FROM notebook_shares ns
        JOIN users u ON u.id = ns.user_id
        WHERE ns.notebook_id = ?
        ORDER BY u.username
    `, notebookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*NotebookShare
	for rows.Next() {
		s := &NotebookShare{}
		var created int64
		if err := rows.Scan(&s.UserID, &s.Username, &s.Permission, &created); err != nil {
			continue
		}
		s.CreatedAt = time.Unix(created, 0)
		out = append(out, s)
	}
	return out, rows.Err()
}

func upsertNotebookShare(db *sql.DB, notebookID string, userID int64, permission string) error {
	if permission != "read" && permission != "write" {
		return errors.New("permission 必須是 read 或 write")
	}
	_, err := db.Exec(`
        INSERT INTO notebook_shares (notebook_id, user_id, permission, created_at)
        VALUES (?, ?, ?, ?)
        ON CONFLICT(notebook_id, user_id) DO UPDATE SET permission = excluded.permission
    `, notebookID, userID, permission, time.Now().Unix())
	return err
}

func removeNotebookShare(db *sql.DB, notebookID string, userID int64) error {
	_, err := db.Exec(`DELETE FROM notebook_shares WHERE notebook_id=? AND user_id=?`, notebookID, userID)
	return err
}

// notebookAccess returns the permission level a viewer has on a notebook.
//   "owner" — viewer owns it
//   "write" — shared with write
//   "read"  — shared with read
//   ""      — no access
func notebookAccess(db *sql.DB, viewerID int64, notebookID string) (string, int64, error) {
	var ownerID int64
	if err := db.QueryRow(`SELECT user_id FROM notebooks WHERE id=?`, notebookID).Scan(&ownerID); err != nil {
		return "", 0, err
	}
	if ownerID == viewerID {
		return "owner", ownerID, nil
	}
	var perm string
	err := db.QueryRow(`SELECT permission FROM notebook_shares WHERE notebook_id=? AND user_id=?`,
		notebookID, viewerID).Scan(&perm)
	if err == sql.ErrNoRows {
		return "", ownerID, nil
	}
	if err != nil {
		return "", ownerID, err
	}
	return perm, ownerID, nil
}
