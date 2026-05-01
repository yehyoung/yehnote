package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// ───── User & Session models ─────

type User struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	Role         string
	Status       string
	CreatedAt    time.Time
}

type Session struct {
	ID        string
	UserID    int64
	ExpiresAt time.Time
}

const (
	sessionCookie   = "yehnote_session"
	sessionLifetime = 30 * 24 * time.Hour
)

var (
	usernameRE = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,30}$`)
	emailRE    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// ───── Password hashing (argon2id) ─────

type argonParams struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	saltLength  uint32
	keyLength   uint32
}

var defaultArgon = argonParams{
	memory:      64 * 1024,
	iterations:  1,
	parallelism: 4,
	saltLength:  16,
	keyLength:   32,
}

func hashPassword(plain string) (string, error) {
	p := defaultArgon
	salt := make([]byte, p.saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(plain), salt, p.iterations, p.memory, p.parallelism, p.keyLength)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.iterations, p.parallelism, b64Salt, b64Hash), nil
}

func verifyPassword(encoded, plain string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return false
	}
	var p argonParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.iterations, &p.parallelism); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	p.keyLength = uint32(len(expected))
	got := argon2.IDKey([]byte(plain), salt, p.iterations, p.memory, p.parallelism, p.keyLength)
	return subtle.ConstantTimeCompare(expected, got) == 1
}

// ───── User store ─────

func countUsers(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func createUser(db *sql.DB, username, email, passwordHash, role, status string) (int64, error) {
	now := time.Now().Unix()
	res, err := db.Exec(
		`INSERT INTO users (username, email, password_hash, role, status, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		username, email, passwordHash, role, status, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func scanUser(rs interface {
	Scan(...any) error
}) (*User, error) {
	u := &User{}
	var created int64
	if err := rs.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.Status, &created); err != nil {
		return nil, err
	}
	u.CreatedAt = time.Unix(created, 0)
	return u, nil
}

func getUserByID(db *sql.DB, id int64) (*User, error) {
	row := db.QueryRow(`SELECT id, username, email, password_hash, role, status, created_at FROM users WHERE id=?`, id)
	return scanUser(row)
}

func getUserByUsername(db *sql.DB, username string) (*User, error) {
	row := db.QueryRow(`SELECT id, username, email, password_hash, role, status, created_at FROM users WHERE username=?`, username)
	return scanUser(row)
}

func listUsersByStatus(db *sql.DB, status string) ([]*User, error) {
	rows, err := db.Query(`SELECT id, username, email, password_hash, role, status, created_at FROM users WHERE status=? ORDER BY created_at ASC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func updateUserStatus(db *sql.DB, id int64, status string) error {
	_, err := db.Exec(`UPDATE users SET status=? WHERE id=?`, status, id)
	return err
}

func updateUserRole(db *sql.DB, id int64, role string) error {
	_, err := db.Exec(`UPDATE users SET role=? WHERE id=?`, role, id)
	return err
}

func deleteUserCascade(db *sql.DB, id int64) error {
	_, err := db.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

func setUserPasswordHash(db *sql.DB, id int64, hash string) error {
	_, err := db.Exec(`UPDATE users SET password_hash=? WHERE id=?`, hash, id)
	return err
}

// deleteAllUserSessions force-logs-out a user from every device. Used after
// password reset so the new password takes effect immediately everywhere.
func deleteAllUserSessions(db *sql.DB, id int64) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE user_id=?`, id)
	return err
}

// countActiveAdmins returns how many admins are currently approved.
// Used to ensure at least one admin always remains.
func countActiveAdmins(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin' AND status='approved'`).Scan(&n)
	return n, err
}

// ───── Session store ─────

func newSessionID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func createSession(db *sql.DB, userID int64) (*Session, error) {
	id, err := newSessionID()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	expires := now.Add(sessionLifetime)
	_, err = db.Exec(`INSERT INTO sessions (id, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		id, userID, now.Unix(), expires.Unix())
	if err != nil {
		return nil, err
	}
	return &Session{ID: id, UserID: userID, ExpiresAt: expires}, nil
}

func getSession(db *sql.DB, id string) (*Session, error) {
	row := db.QueryRow(`SELECT id, user_id, expires_at FROM sessions WHERE id=?`, id)
	s := &Session{}
	var expires int64
	if err := row.Scan(&s.ID, &s.UserID, &expires); err != nil {
		return nil, err
	}
	s.ExpiresAt = time.Unix(expires, 0)
	if time.Now().After(s.ExpiresAt) {
		return nil, errors.New("session expired")
	}
	return s, nil
}

func deleteSession(db *sql.DB, id string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE id=?`, id)
	return err
}

// ───── Middleware & helpers ─────

type ctxKey int

const userCtxKey ctxKey = 0

func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(userCtxKey).(*User)
	return u
}

func loadUserMiddleware(db *sql.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(sessionCookie)
			if err == nil && c.Value != "" {
				sess, err := getSession(db, c.Value)
				if err == nil {
					user, err := getUserByID(db, sess.UserID)
					if err == nil {
						r = r.WithContext(context.WithValue(r.Context(), userCtxKey, user))
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func requireApproved(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if u.Status != "approved" {
			http.Redirect(w, r, "/pending", http.StatusSeeOther)
			return
		}
		h(w, r)
	}
}

func requireAdmin(h http.HandlerFunc) http.HandlerFunc {
	return requireApproved(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r).Role != "admin" {
			http.Error(w, "需要管理員權限", http.StatusForbidden)
			return
		}
		h(w, r)
	})
}

func setSessionCookie(w http.ResponseWriter, sess *Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    sess.ID,
		Path:     "/",
		Expires:  sess.ExpiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
