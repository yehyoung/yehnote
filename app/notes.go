package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ───── Note model ─────

type Note struct {
	ID         string    `json:"id"`
	UserID     int64     `json:"-"`
	NotebookID *string   `json:"notebook_id,omitempty"`
	Title      string    `json:"title"`
	Content    string    `json:"content,omitempty"`
	Visibility string    `json:"visibility"`
	Slug       string    `json:"slug,omitempty"`
	IsStarred  bool      `json:"is_starred"`
	IsTrashed  bool      `json:"is_trashed"`
	Tags         []string `json:"tags,omitempty"`
	Preview      string   `json:"-"` // transient, populated for profile/RSS rendering
	NotebookName string   `json:"-"` // transient, populated by admin queries
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	// Populated when a viewer accesses a shared (non-owned) note so the UI
	// can render read-only / from-@owner badges.
	Permission    string `json:"permission,omitempty"`     // "owner" | "write" | "read"
	OwnerUsername string `json:"owner_username,omitempty"`
}

// noteAccess returns (note metadata, owner-user, permission). Permission is
// one of: "owner", "write", "read", or "" (no access). Owner is the user who
// owns the note (their username is needed for filesystem path).
func noteAccess(db *sql.DB, viewerID int64, noteID string) (*Note, *User, string, error) {
	n, err := getNoteMeta(db, noteID)
	if err != nil {
		return nil, nil, "", err
	}
	owner, err := getUserByID(db, n.UserID)
	if err != nil {
		return nil, nil, "", err
	}
	if n.UserID == viewerID {
		return n, owner, "owner", nil
	}
	if n.NotebookID != nil {
		var perm string
		err := db.QueryRow(`SELECT permission FROM notebook_shares WHERE notebook_id=? AND user_id=?`,
			*n.NotebookID, viewerID).Scan(&perm)
		if err == nil && (perm == "read" || perm == "write") {
			return n, owner, perm, nil
		}
	}
	return n, owner, "", nil
}

func newNoteID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ───── Filesystem layout ─────

func userDir(dataDir, username string) string {
	return filepath.Join(dataDir, "users", username)
}
func notesDir(dataDir, username string) string {
	return filepath.Join(userDir(dataDir, username), "notes")
}
func attachmentsDir(dataDir, username string) string {
	return filepath.Join(userDir(dataDir, username), "attachments")
}
func notePath(dataDir, username, noteID string) string {
	return filepath.Join(notesDir(dataDir, username), noteID+".md")
}

func ensureUserDirs(dataDir, username string) error {
	for _, d := range []string{notesDir(dataDir, username), attachmentsDir(dataDir, username)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// ───── Note CRUD ─────

func createNote(db *sql.DB, dataDir string, user *User, title, content string, notebookID *string) (*Note, error) {
	id, err := newNoteID()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if err := ensureUserDirs(dataDir, user.Username); err != nil {
		return nil, err
	}
	if notebookID != nil {
		if *notebookID == "" {
			notebookID = nil
		} else {
			ok, err := notebookExists(db, user.ID, *notebookID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, errors.New("筆記本不存在")
			}
		}
	}
	if err := os.WriteFile(notePath(dataDir, user.Username, id), []byte(content), 0o644); err != nil {
		return nil, err
	}
	_, err = db.Exec(
		`INSERT INTO notes (id, user_id, notebook_id, title, visibility, created_at, updated_at) VALUES (?, ?, ?, ?, 'private', ?, ?)`,
		id, user.ID, notebookID, title, now.Unix(), now.Unix())
	if err != nil {
		os.Remove(notePath(dataDir, user.Username, id))
		return nil, err
	}
	if err := indexNoteFTS(db, id, user.ID, title, content); err != nil {
		return nil, fmt.Errorf("index fts: %w", err)
	}
	return &Note{
		ID: id, UserID: user.ID, NotebookID: notebookID, Title: title, Content: content,
		Visibility: "private", CreatedAt: now, UpdatedAt: now,
	}, nil
}

type NoteUpdate struct {
	Title      *string   `json:"title,omitempty"`
	Content    *string   `json:"content,omitempty"`
	NotebookID *string   `json:"notebook_id,omitempty"` // empty string = move to "no notebook"
	Tags       *[]string `json:"tags,omitempty"`
	Visibility *string   `json:"visibility,omitempty"` // private | shared | public
}

func validVisibility(v string) bool {
	return v == "private" || v == "shared" || v == "public"
}

func updateNote(db *sql.DB, dataDir string, user *User, noteID string, upd NoteUpdate) error {
	n, err := getNoteMeta(db, noteID)
	if err != nil {
		return err
	}
	if n.UserID != user.ID {
		return errors.New("not your note")
	}

	now := time.Now().Unix()
	title := n.Title
	if upd.Title != nil {
		title = *upd.Title
		if strings.TrimSpace(title) == "" {
			title = "未命名筆記"
		}
	}

	var content string
	contentChanged := false
	if upd.Content != nil {
		content = *upd.Content
		contentChanged = true
		if err := os.WriteFile(notePath(dataDir, user.Username, noteID), []byte(content), 0o644); err != nil {
			return err
		}
	}

	if upd.NotebookID != nil {
		var nbID interface{}
		if *upd.NotebookID == "" {
			nbID = nil
		} else {
			ok, err := notebookExists(db, user.ID, *upd.NotebookID)
			if err != nil {
				return err
			}
			if !ok {
				return errors.New("筆記本不存在")
			}
			nbID = *upd.NotebookID
		}
		if _, err := db.Exec(`UPDATE notes SET notebook_id=?, updated_at=? WHERE id=?`, nbID, now, noteID); err != nil {
			return err
		}
	}

	if upd.Title != nil || upd.Content != nil {
		if _, err := db.Exec(`UPDATE notes SET title=?, updated_at=? WHERE id=?`, title, now, noteID); err != nil {
			return err
		}
	}

	if upd.Tags != nil {
		if err := setNoteTags(db, user.ID, noteID, *upd.Tags); err != nil {
			return err
		}
	}

	if upd.Visibility != nil {
		if !validVisibility(*upd.Visibility) {
			return errors.New("visibility 必須是 private / shared / public")
		}
		if _, err := db.Exec(`UPDATE notes SET visibility=?, updated_at=? WHERE id=?`, *upd.Visibility, now, noteID); err != nil {
			return err
		}
	}

	// Reindex FTS only if title or content changed
	if upd.Title != nil || contentChanged {
		// If content not provided in this call, read from disk for FTS
		if !contentChanged {
			data, err := os.ReadFile(notePath(dataDir, user.Username, noteID))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			content = string(data)
		}
		if err := indexNoteFTS(db, noteID, user.ID, title, content); err != nil {
			return err
		}
	}

	return nil
}

// trashNote soft-deletes a note (move to trash).
func trashNote(db *sql.DB, user *User, noteID string) error {
	res, err := db.Exec(
		`UPDATE notes SET is_trashed=1, trashed_at=? WHERE id=? AND user_id=? AND is_trashed=0`,
		time.Now().Unix(), noteID, user.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("筆記不存在或已在廢紙簍")
	}
	return nil
}

func restoreNote(db *sql.DB, user *User, noteID string) error {
	res, err := db.Exec(
		`UPDATE notes SET is_trashed=0, trashed_at=NULL, updated_at=? WHERE id=? AND user_id=? AND is_trashed=1`,
		time.Now().Unix(), noteID, user.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("筆記不在廢紙簍")
	}
	return nil
}

// purgeNote permanently deletes a note (must be in trash).
func purgeNote(db *sql.DB, dataDir string, user *User, noteID string) error {
	n, err := getNoteMeta(db, noteID)
	if err != nil {
		return err
	}
	if n.UserID != user.ID {
		return errors.New("not your note")
	}
	if !n.IsTrashed {
		return errors.New("請先移到廢紙簍才能永久刪除")
	}
	if _, err := db.Exec(`DELETE FROM notes WHERE id=?`, noteID); err != nil {
		return err
	}
	if _, err := db.Exec(`DELETE FROM notes_fts WHERE note_id=?`, noteID); err != nil {
		return err
	}
	_ = os.Remove(notePath(dataDir, user.Username, noteID))
	return nil
}

func setNoteStarred(db *sql.DB, user *User, noteID string, starred bool) error {
	v := 0
	if starred {
		v = 1
	}
	res, err := db.Exec(`UPDATE notes SET is_starred=? WHERE id=? AND user_id=?`, v, noteID, user.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("筆記不存在或無權限")
	}
	return nil
}

func getNoteMeta(db *sql.DB, noteID string) (*Note, error) {
	row := db.QueryRow(`
        SELECT id, user_id, notebook_id, title, visibility, COALESCE(slug,''),
               is_starred, is_trashed, created_at, updated_at
        FROM notes WHERE id=?`, noteID)
	return scanNote(row)
}

func loadNote(db *sql.DB, dataDir string, user *User, noteID string) (*Note, error) {
	n, err := getNoteMeta(db, noteID)
	if err != nil {
		return nil, err
	}
	if n.UserID != user.ID {
		return nil, errors.New("not your note")
	}
	data, err := os.ReadFile(notePath(dataDir, user.Username, noteID))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	n.Content = string(data)
	tags, err := getNoteTags(db, noteID)
	if err != nil {
		return nil, err
	}
	n.Tags = tags
	return n, nil
}

// ───── Note listing with views ─────

type ListView struct {
	Type string // "all" | "starred" | "notebook" | "tag" | "trash"
	ID   string // notebook id, or tag name
}

// listAllNotesForAdmin returns every note belonging to a user, including
// private and trashed ones, with the notebook name joined in. Used by the
// admin moderation view.
func listAllNotesForAdmin(db *sql.DB, userID int64) ([]*Note, error) {
	rows, err := db.Query(`
        SELECT n.id, n.user_id, n.notebook_id, n.title, n.visibility, COALESCE(n.slug,''),
               n.is_starred, n.is_trashed, n.created_at, n.updated_at,
               COALESCE(nb.name, '')
        FROM notes n
        LEFT JOIN notebooks nb ON nb.id = n.notebook_id
        WHERE n.user_id = ?
        ORDER BY n.is_trashed ASC, n.updated_at DESC
    `, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Note
	for rows.Next() {
		n := &Note{}
		var notebook sql.NullString
		var starred, trashed int
		var created, updated int64
		var nbName string
		if err := rows.Scan(&n.ID, &n.UserID, &notebook, &n.Title, &n.Visibility, &n.Slug,
			&starred, &trashed, &created, &updated, &nbName); err != nil {
			return nil, err
		}
		if notebook.Valid {
			s := notebook.String
			n.NotebookID = &s
		}
		n.IsStarred = starred == 1
		n.IsTrashed = trashed == 1
		n.CreatedAt = time.Unix(created, 0)
		n.UpdatedAt = time.Unix(updated, 0)
		n.NotebookName = nbName
		out = append(out, n)
	}
	return out, rows.Err()
}

// listPublicNotes returns all 'public' notes for a user, newest first.
func listPublicNotes(db *sql.DB, userID int64) ([]*Note, error) {
	rows, err := db.Query(`
        SELECT id, user_id, notebook_id, title, visibility, COALESCE(slug,''),
               is_starred, is_trashed, created_at, updated_at
        FROM notes
        WHERE user_id = ? AND visibility = 'public' AND is_trashed = 0
        ORDER BY updated_at DESC
        LIMIT 200
    `, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func listNotes(db *sql.DB, userID int64, view ListView) ([]*Note, error) {
	var (
		where = []string{`n.user_id = ?`}
		args  = []any{userID}
		join  = ""
	)
	switch view.Type {
	case "starred":
		where = append(where, `n.is_starred = 1`, `n.is_trashed = 0`)
	case "notebook":
		if view.ID == "" {
			where = append(where, `n.notebook_id IS NULL`, `n.is_trashed = 0`)
		} else {
			// If viewer is a sharee, the notes belong to the notebook owner,
			// not the viewer — replace the user_id filter accordingly.
			perm, ownerID, err := notebookAccess(db, userID, view.ID)
			if err != nil || perm == "" {
				return nil, nil
			}
			where = []string{`n.user_id = ?`, `n.notebook_id = ?`, `n.is_trashed = 0`}
			args = []any{ownerID, view.ID}
		}
	case "tag":
		join = `JOIN note_tags nt ON nt.note_id = n.id JOIN tags t ON t.id = nt.tag_id`
		where = append(where, `t.name = ?`, `n.is_trashed = 0`)
		args = append(args, view.ID)
	case "trash":
		where = append(where, `n.is_trashed = 1`)
	default: // "all"
		where = append(where, `n.is_trashed = 0`)
	}

	q := `
        SELECT n.id, n.user_id, n.notebook_id, n.title, n.visibility, COALESCE(n.slug,''),
               n.is_starred, n.is_trashed, n.created_at, n.updated_at
        FROM notes n ` + join + `
        WHERE ` + strings.Join(where, " AND ") + `
        ORDER BY n.updated_at DESC LIMIT 500
    `
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func scanNote(rs interface {
	Scan(...any) error
}) (*Note, error) {
	n := &Note{}
	var notebook sql.NullString
	var starred, trashed int
	var created, updated int64
	if err := rs.Scan(&n.ID, &n.UserID, &notebook, &n.Title, &n.Visibility, &n.Slug,
		&starred, &trashed, &created, &updated); err != nil {
		return nil, err
	}
	if notebook.Valid {
		s := notebook.String
		n.NotebookID = &s
	}
	n.IsStarred = starred == 1
	n.IsTrashed = trashed == 1
	n.CreatedAt = time.Unix(created, 0)
	n.UpdatedAt = time.Unix(updated, 0)
	return n, nil
}

// ───── FTS5 ─────

func indexNoteFTS(db *sql.DB, noteID string, userID int64, title, content string) error {
	if _, err := db.Exec(`DELETE FROM notes_fts WHERE note_id=?`, noteID); err != nil {
		return err
	}
	_, err := db.Exec(
		`INSERT INTO notes_fts (note_id, user_id, title, content) VALUES (?, ?, ?, ?)`,
		noteID, userID, title, content)
	return err
}

type SearchHit struct {
	Note    *Note  `json:"note"`
	Snippet string `json:"snippet"`
}

func searchNotes(db *sql.DB, userID int64, query string) ([]SearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	var terms []string
	for _, t := range strings.Fields(q) {
		terms = append(terms, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
	}
	matchExpr := strings.Join(terms, " ")

	rows, err := db.Query(`
        SELECT n.id, n.user_id, n.notebook_id, n.title, n.visibility, COALESCE(n.slug,''),
               n.is_starred, n.is_trashed, n.created_at, n.updated_at,
               snippet(notes_fts, 3, '<mark>', '</mark>', '…', 12)
        FROM notes_fts
        JOIN notes n ON n.id = notes_fts.note_id
        WHERE notes_fts MATCH ? AND notes_fts.user_id = ? AND n.is_trashed = 0
        ORDER BY rank LIMIT 50
    `, matchExpr, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchHit
	for rows.Next() {
		n := &Note{}
		var notebook sql.NullString
		var starred, trashed int
		var created, updated int64
		var snippet string
		if err := rows.Scan(&n.ID, &n.UserID, &notebook, &n.Title, &n.Visibility, &n.Slug,
			&starred, &trashed, &created, &updated, &snippet); err != nil {
			return nil, err
		}
		if notebook.Valid {
			s := notebook.String
			n.NotebookID = &s
		}
		n.IsStarred = starred == 1
		n.IsTrashed = trashed == 1
		n.CreatedAt = time.Unix(created, 0)
		n.UpdatedAt = time.Unix(updated, 0)
		out = append(out, SearchHit{Note: n, Snippet: snippet})
	}
	return out, rows.Err()
}

// ───── Image upload ─────

const maxUploadBytes = 10 << 20

func saveAttachment(dataDir string, user *User, filename string, data []byte) (string, error) {
	if err := os.MkdirAll(attachmentsDir(dataDir, user.Username), 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		ext = ".bin"
	}
	if !allowedAttachmentExt(ext) {
		return "", fmt.Errorf("不支援的副檔名: %s", ext)
	}
	dst := filepath.Join(attachmentsDir(dataDir, user.Username), hashHex+ext)
	if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("/attachments/%s/%s%s", user.Username, hashHex, ext), nil
}

func allowedAttachmentExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".pdf":
		return true
	}
	return false
}

func readMultipartFile(f io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
}

func serveAttachment(w http.ResponseWriter, r *http.Request, dataDir, username, filename string) {
	clean := filepath.Base(filename)
	if clean != filename || strings.Contains(filename, "..") {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(attachmentsDir(dataDir, username), clean)
	http.ServeFile(w, r, full)
}
