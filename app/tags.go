package main

import (
	"database/sql"
	"strings"
)

type Tag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// setNoteTags replaces a note's tags with the given list. Auto-creates tags as needed.
// Caller is responsible for permission checks (user owns the note).
func setNoteTags(db *sql.DB, userID int64, noteID string, names []string) error {
	clean := normalizeTagNames(names)

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM note_tags WHERE note_id=?`, noteID); err != nil {
		return err
	}
	for _, name := range clean {
		var tagID int64
		err := tx.QueryRow(`SELECT id FROM tags WHERE user_id=? AND name=?`, userID, name).Scan(&tagID)
		if err == sql.ErrNoRows {
			res, err := tx.Exec(`INSERT INTO tags (user_id, name) VALUES (?, ?)`, userID, name)
			if err != nil {
				return err
			}
			tagID, _ = res.LastInsertId()
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO note_tags (note_id, tag_id) VALUES (?, ?)`, noteID, tagID); err != nil {
			return err
		}
	}

	// Clean up orphaned tags (no notes attached) for this user
	if _, err := tx.Exec(`
        DELETE FROM tags
         WHERE user_id = ?
           AND id NOT IN (SELECT DISTINCT tag_id FROM note_tags)
    `, userID); err != nil {
		return err
	}

	return tx.Commit()
}

func getNoteTags(db *sql.DB, noteID string) ([]string, error) {
	rows, err := db.Query(`
        SELECT t.name FROM tags t
        JOIN note_tags nt ON nt.tag_id = t.id
        WHERE nt.note_id = ?
        ORDER BY t.name
    `, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func listTagsWithCount(db *sql.DB, userID int64) ([]Tag, error) {
	rows, err := db.Query(`
        SELECT t.name, COUNT(nt.note_id) AS cnt
        FROM tags t
        LEFT JOIN note_tags nt ON nt.tag_id = t.id
        LEFT JOIN notes n ON n.id = nt.note_id AND n.is_trashed = 0
        WHERE t.user_id = ?
        GROUP BY t.id, t.name
        HAVING cnt > 0
        ORDER BY t.name
    `, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func normalizeTagNames(names []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		n = strings.TrimPrefix(n, "#")
		if n == "" {
			continue
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}
