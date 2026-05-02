package main

import (
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type App struct {
	DB     *sql.DB
	Cfg    *Config
	Pages  map[string]*template.Template
	Static http.Handler
}

type pageData struct {
	User  *User
	Site  string
	Title string
	Flash string
	Data  any
}

func (a *App) render(w http.ResponseWriter, r *http.Request, page string, data any, flash string) {
	tpl, ok := a.Pages[page]
	if !ok {
		http.Error(w, "template missing: "+page, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tpl.ExecuteTemplate(w, "base", &pageData{
		User: currentUser(r), Site: a.Cfg.Site.Name, Title: page, Flash: flash, Data: data,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ───── Public pages ─────

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	u := currentUser(r)
	if u == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if u.Status != "approved" {
		http.Redirect(w, r, "/pending", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte("ok"))
}

// ───── Register / Login / Logout / Pending ─────

func (a *App) handleRegisterGet(w http.ResponseWriter, r *http.Request) {
	if currentUser(r) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, r, "register", map[string]string{}, "")
}

func (a *App) handleRegisterPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	email := strings.TrimSpace(strings.ToLower(r.FormValue("email")))
	password := r.FormValue("password")
	form := map[string]string{"username": username, "email": email}

	if !usernameRE.MatchString(username) {
		a.render(w, r, "register", form, "帳號需為 3-30 字元的英數、底線或連字號")
		return
	}
	if !emailRE.MatchString(email) {
		a.render(w, r, "register", form, "Email 格式不正確")
		return
	}
	if len(password) < 8 {
		a.render(w, r, "register", form, "密碼至少 8 字元")
		return
	}

	if _, err := getUserByUsername(a.DB, username); err == nil {
		a.render(w, r, "register", form, "此帳號已被使用")
		return
	} else if !errors.Is(err, sql.ErrNoRows) {
		a.render(w, r, "register", form, "資料庫錯誤:"+err.Error())
		return
	}

	hash, err := hashPassword(password)
	if err != nil {
		a.render(w, r, "register", form, "密碼處理失敗")
		return
	}

	count, err := countUsers(a.DB)
	if err != nil {
		a.render(w, r, "register", form, "資料庫錯誤:"+err.Error())
		return
	}
	role, status := "user", "pending"
	if count == 0 {
		role, status = "admin", "approved"
	}
	id, err := createUser(a.DB, username, email, hash, role, status)
	if err != nil {
		a.render(w, r, "register", form, "註冊失敗:"+err.Error())
		return
	}
	logEvent("INFO", "user_registered", map[string]any{
		"user": username, "role": role, "status": status, "ip": remoteIP(r),
	})
	if status == "approved" {
		_ = ensureUserDirs(a.Cfg.Storage.DataDir, username)
		if sess, err := createSession(a.DB, id); err == nil {
			setSessionCookie(w, sess)
			http.Redirect(w, r, "/notes", http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/login?registered=1", http.StatusSeeOther)
}

func (a *App) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	if u := currentUser(r); u != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	flash := ""
	if r.URL.Query().Get("registered") == "1" {
		flash = "註冊成功!請等候管理員核准後即可登入。"
	}
	a.render(w, r, "login", nil, flash)
}

func (a *App) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	user, err := getUserByUsername(a.DB, username)
	if err != nil || !verifyPassword(user.PasswordHash, password) {
		if err != nil {
			_, _ = hashPassword(password)
		}
		logEvent("WARN", "login_failed", map[string]any{"username": username, "ip": remoteIP(r)})
		a.render(w, r, "login", nil, "帳號或密碼錯誤")
		return
	}
	if user.Status == "rejected" {
		logEvent("WARN", "login_blocked", map[string]any{"user": user.Username, "reason": "rejected", "ip": remoteIP(r)})
		a.render(w, r, "login", nil, "此帳號已被拒絕,請聯絡管理員")
		return
	}
	sess, err := createSession(a.DB, user.ID)
	if err != nil {
		logEvent("ERROR", "session_create_failed", map[string]any{"user": user.Username, "err": err.Error()})
		a.render(w, r, "login", nil, "建立登入階段失敗")
		return
	}
	setSessionCookie(w, sess)
	logEvent("INFO", "login_ok", map[string]any{"user": user.Username, "ip": remoteIP(r)})
	if user.Status != "approved" {
		http.Redirect(w, r, "/pending", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = deleteSession(a.DB, c.Value)
	}
	clearSessionCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *App) handlePending(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if u.Status == "approved" {
		http.Redirect(w, r, "/notes", http.StatusSeeOther)
		return
	}
	a.render(w, r, "pending", u, "")
}

// ───── Admin ─────

func (a *App) handleAdmin(w http.ResponseWriter, r *http.Request) {
	pending, err := listUsersByStatus(a.DB, "pending")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	approved, err := listUsersByStatus(a.DB, "approved")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	rejected, err := listUsersByStatus(a.DB, "rejected")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	a.render(w, r, "admin", map[string]any{
		"Pending":  pending,
		"Approved": approved,
		"Rejected": rejected,
		"Self":     currentUser(r),
	}, "")
}

func (a *App) handleAdminAction(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	action := r.PathValue("action")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	self := currentUser(r)
	target, err := getUserByID(a.DB, id)
	if err != nil {
		http.Error(w, "找不到使用者", http.StatusNotFound)
		return
	}
	isSelf := self != nil && self.ID == target.ID

	// Helper: ensure we don't kill the last admin.
	mustKeepAdmin := func() error {
		if target.Role != "admin" {
			return nil
		}
		n, err := countActiveAdmins(a.DB)
		if err != nil {
			return err
		}
		if n <= 1 {
			return errors.New("至少需保留一位作用中的管理員")
		}
		return nil
	}

	switch action {
	case "approve":
		_ = ensureUserDirs(a.Cfg.Storage.DataDir, target.Username)
		if err := updateUserStatus(a.DB, id, "approved"); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "reject":
		// "reject" on pending = decline; on approved = suspend.
		if isSelf {
			http.Error(w, "無法停用自己", http.StatusBadRequest)
			return
		}
		if target.Status == "approved" {
			if err := mustKeepAdmin(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		if err := updateUserStatus(a.DB, id, "rejected"); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "promote":
		if target.Status != "approved" {
			http.Error(w, "只能提升已核准的使用者", http.StatusBadRequest)
			return
		}
		if err := updateUserRole(a.DB, id, "admin"); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "demote":
		if isSelf {
			http.Error(w, "無法取消自己的管理員身份", http.StatusBadRequest)
			return
		}
		if err := mustKeepAdmin(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := updateUserRole(a.DB, id, "user"); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "delete":
		if isSelf {
			http.Error(w, "無法刪除自己的帳號", http.StatusBadRequest)
			return
		}
		if err := mustKeepAdmin(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Cascade DB deletion (FKs handle notes/notebooks/tags/sessions)
		if err := deleteUserCascade(a.DB, id); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		// Then wipe the user's filesystem folder
		_ = os.RemoveAll(userDir(a.Cfg.Storage.DataDir, target.Username))
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	logEvent("INFO", "admin_action", map[string]any{
		"actor":  self.Username,
		"target": target.Username,
		"action": action,
	})
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

// ───── Admin moderation ─────

func (a *App) handleAdminUserNotes(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	target, err := getUserByID(a.DB, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	notes, err := listAllNotesForAdmin(a.DB, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	// Count by status for the summary
	stats := map[string]int{}
	for _, n := range notes {
		stats[n.Visibility]++
		if n.IsTrashed {
			stats["trash"]++
		}
	}
	a.render(w, r, "admin_user_notes", map[string]any{
		"Target": target,
		"Notes":  notes,
		"Stats":  stats,
	}, "")
}

func (a *App) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	password := r.FormValue("password")
	if len(password) < 8 {
		http.Error(w, "新密碼至少 8 字元", http.StatusBadRequest)
		return
	}
	target, err := getUserByID(a.DB, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := setUserPasswordHash(a.DB, id, hash); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	// Force re-login on all devices for the affected user (unless we are
	// resetting our own password, in which case keep current session alive).
	self := currentUser(r)
	if self == nil || self.ID != target.ID {
		_ = deleteAllUserSessions(a.DB, id)
	}
	actor := "system"
	if self != nil {
		actor = self.Username
	}
	logEvent("INFO", "password_reset", map[string]any{
		"actor": actor, "target": target.Username,
	})
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

// ───── Notes UI ─────

func (a *App) appShellData(noteID string) map[string]any {
	tplJSON, _ := json.Marshal(noteTemplates)
	return map[string]any{
		"NoteID":        noteID,
		"TemplatesJSON": template.JS(tplJSON),
		"Templates":     noteTemplates,
	}
}

func (a *App) handleNotesIndex(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "app", a.appShellData(""), "")
}

func (a *App) handleNoteEdit(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "app", a.appShellData(r.PathValue("id")), "")
}

// extractAtUsername reads the {at_username} path value and returns the username
// if it begins with '@'. Otherwise returns "" and indicates the caller should 404.
func extractAtUsername(r *http.Request) string {
	s := r.PathValue("at_username")
	if len(s) < 2 || s[0] != '@' {
		return ""
	}
	return s[1:]
}

// handleProfile serves /@{username} — list of public notes for that user.
func (a *App) handleProfile(w http.ResponseWriter, r *http.Request) {
	username := extractAtUsername(r)
	if username == "" {
		http.NotFound(w, r)
		return
	}
	user, err := getUserByUsername(a.DB, username)
	if err != nil || user.Status != "approved" {
		http.NotFound(w, r)
		return
	}
	notes, err := listPublicNotes(a.DB, user.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	for _, n := range notes {
		data, _ := os.ReadFile(notePath(a.Cfg.Storage.DataDir, user.Username, n.ID))
		n.Preview = mdToPreview(string(data), 180)
		tags, _ := getNoteTags(a.DB, n.ID)
		n.Tags = tags
	}
	viewer := currentUser(r)
	isOwner := viewer != nil && viewer.ID == user.ID
	a.render(w, r, "profile", map[string]any{
		"Author":   user,
		"Notes":    notes,
		"IsOwner":  isOwner,
		"RSSURL":   "/feed/" + user.Username,
		"BlogPath": "/@" + user.Username,
	}, "")
}

// handleRSS serves /feed/{username} — RSS 2.0 feed of public notes.
func (a *App) handleRSS(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	user, err := getUserByUsername(a.DB, username)
	if err != nil || user.Status != "approved" {
		http.NotFound(w, r)
		return
	}
	notes, err := listPublicNotes(a.DB, user.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	base := strings.TrimRight(a.Cfg.Site.BaseURL, "/")
	if base == "" || strings.Contains(base, "localhost") {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}

	type rssItem struct {
		XMLName     xml.Name `xml:"item"`
		Title       string   `xml:"title"`
		Link        string   `xml:"link"`
		GUID        string   `xml:"guid"`
		Description string   `xml:"description"`
		PubDate     string   `xml:"pubDate"`
	}
	type atomLink struct {
		XMLName xml.Name `xml:"atom:link"`
		Href    string   `xml:"href,attr"`
		Rel     string   `xml:"rel,attr"`
		Type    string   `xml:"type,attr"`
	}
	type rssChan struct {
		XMLName     xml.Name  `xml:"channel"`
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Generator   string    `xml:"generator"`
		Language    string    `xml:"language"`
		AtomLink    atomLink  `xml:"atom:link"`
		LastBuild   string    `xml:"lastBuildDate,omitempty"`
		Items       []rssItem `xml:"item"`
	}
	type rss struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		AtomNS  string   `xml:"xmlns:atom,attr"`
		Channel rssChan  `xml:"channel"`
	}

	items := []rssItem{}
	var lastBuild time.Time
	for _, n := range notes {
		mdBytes, _ := os.ReadFile(notePath(a.Cfg.Storage.DataDir, user.Username, n.ID))
		preview := mdToPreview(string(mdBytes), 400)
		items = append(items, rssItem{
			Title:       n.Title,
			Link:        base + "/n/" + n.ID,
			GUID:        base + "/n/" + n.ID,
			Description: preview,
			PubDate:     n.UpdatedAt.UTC().Format(time.RFC1123Z),
		})
		if n.UpdatedAt.After(lastBuild) {
			lastBuild = n.UpdatedAt
		}
	}

	feed := rss{
		Version: "2.0",
		AtomNS:  "http://www.w3.org/2005/Atom",
		Channel: rssChan{
			Title:       "@" + user.Username + " 的筆記",
			Link:        base + "/@" + user.Username,
			Description: "@" + user.Username + " 在 " + a.Cfg.Site.Name + " 的公開筆記",
			Generator:   a.Cfg.Site.Name,
			Language:    "zh-TW",
			AtomLink: atomLink{
				Href: base + "/feed/" + user.Username,
				Rel:  "self",
				Type: "application/rss+xml",
			},
			Items: items,
		},
	}
	if !lastBuild.IsZero() {
		feed.Channel.LastBuild = lastBuild.UTC().Format(time.RFC1123Z)
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(feed)
}

// handlePlayNote serves /p/{id} — reveal.js slide player.
// Owner can play any of their own notes regardless of visibility.
// Anyone can play shared / public notes via the link.
func (a *App) handlePlayNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	note, err := getNoteMeta(a.DB, id)
	if err != nil || note.IsTrashed {
		http.NotFound(w, r)
		return
	}
	viewer := currentUser(r)
	isOwner := viewer != nil && viewer.ID == note.UserID
	if note.Visibility == "private" && !isOwner {
		http.NotFound(w, r)
		return
	}
	author, err := getUserByID(a.DB, note.UserID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	mdBytes, err := os.ReadFile(notePath(a.Cfg.Storage.DataDir, author.Username, id))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	slides := splitSlides(string(mdBytes))
	rendered := make([][]template.HTML, 0, len(slides))
	for _, vert := range slides {
		v := make([]template.HTML, 0, len(vert))
		for _, segment := range vert {
			h, err := renderMarkdown(segment)
			if err != nil {
				continue
			}
			v = append(v, template.HTML(h))
		}
		rendered = append(rendered, v)
	}

	a.render(w, r, "play", map[string]any{
		"Note":   note,
		"Author": author,
		"Slides": rendered,
	}, "")
}

// handlePublicNote serves /n/{id}. Visibility rules:
//   - owner can read any of their own notes (including private/trashed)
//   - admin can read any note (moderation)
//   - everyone else needs visibility != private and not trashed
func (a *App) handlePublicNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	note, err := getNoteMeta(a.DB, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	viewer := currentUser(r)
	isOwner := viewer != nil && viewer.ID == note.UserID
	isAdmin := viewer != nil && viewer.Role == "admin" && viewer.Status == "approved"
	if !isOwner && !isAdmin {
		if note.IsTrashed || note.Visibility == "private" {
			http.NotFound(w, r)
			return
		}
	}
	author, err := getUserByID(a.DB, note.UserID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	mdBytes, err := os.ReadFile(notePath(a.Cfg.Storage.DataDir, author.Username, id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	htmlContent, err := renderMarkdown(string(mdBytes))
	if err != nil {
		http.Error(w, "渲染失敗:"+err.Error(), http.StatusInternalServerError)
		return
	}
	tags, _ := getNoteTags(a.DB, id)
	note.Tags = tags

	a.render(w, r, "public_note", map[string]any{
		"Note":        note,
		"Author":      author,
		"HTMLContent": template.HTML(htmlContent),
		"IsOwner":     currentUser(r) != nil && currentUser(r).ID == author.ID,
	}, "")
}

// ───── Notes JSON API ─────

func parseView(r *http.Request) ListView {
	v := r.URL.Query().Get("view")
	switch {
	case v == "" || v == "all":
		return ListView{Type: "all"}
	case v == "starred":
		return ListView{Type: "starred"}
	case v == "trash":
		return ListView{Type: "trash"}
	case v == "unfiled":
		return ListView{Type: "notebook", ID: ""}
	case strings.HasPrefix(v, "notebook:"):
		return ListView{Type: "notebook", ID: strings.TrimPrefix(v, "notebook:")}
	case strings.HasPrefix(v, "tag:"):
		return ListView{Type: "tag", ID: strings.TrimPrefix(v, "tag:")}
	default:
		return ListView{Type: "all"}
	}
}

func (a *App) handleAPINotesList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	notes, err := listNotes(a.DB, u.ID, parseView(r))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, notes)
}

func (a *App) handleAPINoteCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Title      string  `json:"title"`
		Content    string  `json:"content"`
		NotebookID *string `json:"notebook_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Title == "" {
		body.Title = "未命名筆記"
	}
	n, err := createNote(a.DB, a.Cfg.Storage.DataDir, u, body.Title, body.Content, body.NotebookID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, n)
}

func (a *App) handleAPINoteGet(w http.ResponseWriter, r *http.Request) {
	viewer := currentUser(r)
	_, owner, perm, err := noteAccess(a.DB, viewer.ID, r.PathValue("id"))
	if err != nil || perm == "" {
		writeJSON(w, 404, map[string]string{"error": "not found or no access"})
		return
	}
	n, err := loadNote(a.DB, a.Cfg.Storage.DataDir, owner, r.PathValue("id"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	n.Permission = perm
	if perm != "owner" {
		n.OwnerUsername = owner.Username
	}
	writeJSON(w, 200, n)
}

func (a *App) handleAPINoteUpdate(w http.ResponseWriter, r *http.Request) {
	viewer := currentUser(r)
	id := r.PathValue("id")
	_, owner, perm, err := noteAccess(a.DB, viewer.ID, id)
	if err != nil || perm == "" {
		writeJSON(w, 404, map[string]string{"error": "not found or no access"})
		return
	}
	var upd NoteUpdate
	if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	// Sharees: read = nothing; write = title/content only.
	if perm == "read" {
		writeJSON(w, 403, map[string]string{"error": "唯讀權限,無法修改"})
		return
	}
	if perm == "write" {
		if upd.Visibility != nil || upd.NotebookID != nil || upd.Tags != nil {
			writeJSON(w, 403, map[string]string{"error": "僅擁有者可修改可見度、筆記本或標籤"})
			return
		}
	}
	if err := updateNote(a.DB, a.Cfg.Storage.DataDir, owner, id, upd); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "updated_at": time.Now().Unix()})
}

func (a *App) handleAPINoteTrash(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := trashNote(a.DB, u, r.PathValue("id")); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleAPINoteRestore(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := restoreNote(a.DB, u, r.PathValue("id")); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleAPINotePurge(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := purgeNote(a.DB, a.Cfg.Storage.DataDir, u, r.PathValue("id")); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleAPINoteStar(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Starred bool `json:"starred"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := setNoteStarred(a.DB, u, r.PathValue("id"), body.Starred); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleAPISearch(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	hits, err := searchNotes(a.DB, u.ID, r.URL.Query().Get("q"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, hits)
}

// ───── Notebooks API ─────

func (a *App) handleAPINotebooksList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	nbs, err := listAccessibleNotebooks(a.DB, u.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, nbs)
}

func (a *App) handleAPINotebookCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	nb, err := createNotebook(a.DB, u.ID, body.Name, body.ParentID)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, nb)
}

func (a *App) handleAPINotebookUpdate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	if err := updateNotebook(a.DB, u.ID, r.PathValue("id"), body.Name, body.ParentID); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleAPINotebookDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := deleteNotebook(a.DB, u.ID, r.PathValue("id")); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ───── Counts API ─────

func (a *App) handleAPICounts(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	out := map[string]int{}
	queries := []struct {
		key, sql string
	}{
		{"all", `SELECT COUNT(*) FROM notes WHERE user_id=? AND is_trashed=0`},
		{"starred", `SELECT COUNT(*) FROM notes WHERE user_id=? AND is_starred=1 AND is_trashed=0`},
		{"unfiled", `SELECT COUNT(*) FROM notes WHERE user_id=? AND notebook_id IS NULL AND is_trashed=0`},
		{"trash", `SELECT COUNT(*) FROM notes WHERE user_id=? AND is_trashed=1`},
	}
	for _, q := range queries {
		var n int
		if err := a.DB.QueryRow(q.sql, u.ID).Scan(&n); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		out[q.key] = n
	}
	writeJSON(w, 200, out)
}

// ───── Notebook share API ─────

func (a *App) handleAPISharesList(w http.ResponseWriter, r *http.Request) {
	viewer := currentUser(r)
	nbID := r.PathValue("id")
	perm, _, _ := notebookAccess(a.DB, viewer.ID, nbID)
	if perm != "owner" {
		writeJSON(w, 403, map[string]string{"error": "僅擁有者可管理共享"})
		return
	}
	shares, err := listNotebookShares(a.DB, nbID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, shares)
}

func (a *App) handleAPISharesAdd(w http.ResponseWriter, r *http.Request) {
	viewer := currentUser(r)
	nbID := r.PathValue("id")
	perm, _, _ := notebookAccess(a.DB, viewer.ID, nbID)
	if perm != "owner" {
		writeJSON(w, 403, map[string]string{"error": "僅擁有者可管理共享"})
		return
	}
	var body struct {
		Username   string `json:"username"`
		Permission string `json:"permission"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	if body.Permission == "" {
		body.Permission = "read"
	}
	target, err := getUserByUsername(a.DB, body.Username)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "找不到使用者 @" + body.Username})
		return
	}
	if target.ID == viewer.ID {
		writeJSON(w, 400, map[string]string{"error": "不能跟自己分享"})
		return
	}
	if err := upsertNotebookShare(a.DB, nbID, target.ID, body.Permission); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	logEvent("INFO", "notebook_share_added", map[string]any{
		"actor":      viewer.Username,
		"notebook":   nbID,
		"target":     target.Username,
		"permission": body.Permission,
	})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) handleAPISharesRemove(w http.ResponseWriter, r *http.Request) {
	viewer := currentUser(r)
	nbID := r.PathValue("id")
	uidStr := r.PathValue("user_id")
	perm, _, _ := notebookAccess(a.DB, viewer.ID, nbID)
	if perm != "owner" {
		writeJSON(w, 403, map[string]string{"error": "僅擁有者可管理共享"})
		return
	}
	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad user id"})
		return
	}
	if err := removeNotebookShare(a.DB, nbID, uid); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	logEvent("INFO", "notebook_share_removed", map[string]any{
		"actor":         viewer.Username,
		"notebook":      nbID,
		"target_userid": uid,
	})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ───── Tags API ─────

func (a *App) handleAPITagsList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	tags, err := listTagsWithCount(a.DB, u.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, tags)
}

// ───── Image upload (Vditor format) ─────

func (a *App) handleAPIUpload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeJSON(w, 400, map[string]any{"msg": err.Error(), "code": 1})
		return
	}
	files := r.MultipartForm.File["file[]"]
	if len(files) == 0 {
		files = r.MultipartForm.File["file"]
	}
	succ := map[string]string{}
	var errs []string
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			errs = append(errs, fh.Filename)
			continue
		}
		data, err := readMultipartFile(f)
		f.Close()
		if err != nil || len(data) > maxUploadBytes {
			errs = append(errs, fh.Filename)
			continue
		}
		url, err := saveAttachment(a.Cfg.Storage.DataDir, u, fh.Filename, data)
		if err != nil {
			errs = append(errs, fh.Filename)
			continue
		}
		succ[fh.Filename] = url
	}
	writeJSON(w, 200, map[string]any{
		"msg": "", "code": 0,
		"data": map[string]any{"errFiles": errs, "succMap": succ},
	})
}

func (a *App) handleAttachment(w http.ResponseWriter, r *http.Request) {
	serveAttachment(w, r, a.Cfg.Storage.DataDir, r.PathValue("user"), r.PathValue("file"))
}
