package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	// Dispatch:
	//   yehnote.exe                  → GUI 模式(系統列圖示 + 自動開瀏覽器)
	//   yehnote.exe serve [...]      → 跑伺服器(headless,給 ctl/tray 呼叫)
	//   yehnote.exe ctl <subcmd>     → 腳本用子指令
	//   yehnote.exe console          → 強制走互動文字控制台
	if len(os.Args) > 1 {
		// On Windows the binary is compiled as the GUI subsystem (no console
		// auto-attached), so for any cmdline tool route we manually hook
		// into the parent terminal's console.
		attachToParentConsole()
		switch os.Args[1] {
		case "serve":
			runServer()
			return
		case "ctl":
			runCtl(os.Args[2:])
			return
		case "console":
			ctlInteractive()
			return
		case "help", "--help", "-h":
			ctlHelp()
			return
		}
	}
	// No args (Explorer double-click): GUI mode.
	runGUI()
}

func runServer() {
	cfg, err := loadConfig("config.yaml")
	if err != nil {
		log.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(cfg.Storage.DataDir, "users"), 0o755); err != nil {
		log.Fatalf("create data dir: %v", err)
	}

	// Set up file-based logging (in addition to stderr).
	logCloser := setupFileLogging(cfg.Storage.DataDir)
	defer logCloser()

	// Write PID file so `yehnote.exe ctl` commands can find us.
	pidPath := filepath.Join(cfg.Storage.DataDir, "yehnote.pid")
	if err := writePIDFile(pidPath, cfg.Server.Port); err != nil {
		log.Printf("warn: write pid file: %v", err)
	}
	defer os.Remove(pidPath)

	db, err := openDB(filepath.Join(cfg.Storage.DataDir, "yehnote.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	pages, err := loadPages()
	if err != nil {
		log.Fatalf("load templates: %v", err)
	}
	static, err := staticHandler()
	if err != nil {
		log.Fatalf("static fs: %v", err)
	}

	app := &App{DB: db, Cfg: cfg, Pages: pages, Static: static}

	mux := http.NewServeMux()
	registerRoutes(mux, app, static)

	handler := loadUserMiddleware(db)(accessLog(mux))

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{Addr: addr, Handler: handler}

	// Graceful shutdown on Ctrl+C / SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		log.Println("收到中斷信號,正在關閉…")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	printStartupBanner(cfg.Server.Port)
	log.Printf("Yehnote 啟動,監聽 %s,PID=%d", addr, os.Getpid())

	// Auto-open browser unless --no-browser passed
	noBrowser := false
	for _, a := range os.Args[1:] {
		if a == "--no-browser" {
			noBrowser = true
		}
	}
	if !noBrowser {
		go func() {
			// wait for server to actually accept connections
			for i := 0; i < 50; i++ {
				time.Sleep(100 * time.Millisecond)
				c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.Server.Port), 200*time.Millisecond)
				if err == nil {
					c.Close()
					openBrowser(fmt.Sprintf("http://localhost:%d", cfg.Server.Port))
					return
				}
			}
		}()
	}

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	log.Println("Yehnote 已停止")
}

// openBrowser tries the platform-native default-browser launcher.
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// registerRoutes wires every HTTP route. Extracted so it can be re-used or
// tested.
func registerRoutes(mux *http.ServeMux, app *App, static http.Handler) {
	// Public
	mux.HandleFunc("GET /", app.handleHome)
	mux.HandleFunc("GET /healthz", app.handleHealth)
	mux.HandleFunc("GET /register", app.handleRegisterGet)
	mux.HandleFunc("POST /register", app.handleRegisterPost)
	mux.HandleFunc("GET /login", app.handleLoginGet)
	mux.HandleFunc("POST /login", app.handleLoginPost)
	mux.HandleFunc("POST /logout", app.handleLogout)
	mux.HandleFunc("GET /pending", app.handlePending)

	// Public note + slide player + profile + RSS
	mux.HandleFunc("GET /n/{id}", app.handlePublicNote)
	mux.HandleFunc("GET /p/{id}", app.handlePlayNote)
	mux.HandleFunc("GET /{at_username}", app.handleProfile)
	mux.HandleFunc("GET /feed/{username}", app.handleRSS)

	// Static
	mux.Handle("GET /static/", static)

	// Notes UI
	mux.HandleFunc("GET /notes", requireApproved(app.handleNotesIndex))
	mux.HandleFunc("GET /notes/{id}", requireApproved(app.handleNoteEdit))

	// Notes JSON API
	mux.HandleFunc("GET /api/notes", requireApproved(app.handleAPINotesList))
	mux.HandleFunc("POST /api/notes", requireApproved(app.handleAPINoteCreate))
	mux.HandleFunc("GET /api/notes/{id}", requireApproved(app.handleAPINoteGet))
	mux.HandleFunc("PUT /api/notes/{id}", requireApproved(app.handleAPINoteUpdate))
	mux.HandleFunc("DELETE /api/notes/{id}", requireApproved(app.handleAPINotePurge))
	mux.HandleFunc("POST /api/notes/{id}/star", requireApproved(app.handleAPINoteStar))
	mux.HandleFunc("POST /api/notes/{id}/trash", requireApproved(app.handleAPINoteTrash))
	mux.HandleFunc("POST /api/notes/{id}/restore", requireApproved(app.handleAPINoteRestore))
	mux.HandleFunc("GET /api/search", requireApproved(app.handleAPISearch))
	mux.HandleFunc("POST /api/upload", requireApproved(app.handleAPIUpload))
	mux.HandleFunc("GET /attachments/{user}/{file}", app.handleAttachment)

	// Notebooks API
	mux.HandleFunc("GET /api/notebooks", requireApproved(app.handleAPINotebooksList))
	mux.HandleFunc("POST /api/notebooks", requireApproved(app.handleAPINotebookCreate))
	mux.HandleFunc("PUT /api/notebooks/{id}", requireApproved(app.handleAPINotebookUpdate))
	mux.HandleFunc("DELETE /api/notebooks/{id}", requireApproved(app.handleAPINotebookDelete))
	mux.HandleFunc("GET /api/notebooks/{id}/shares", requireApproved(app.handleAPISharesList))
	mux.HandleFunc("POST /api/notebooks/{id}/shares", requireApproved(app.handleAPISharesAdd))
	mux.HandleFunc("DELETE /api/notebooks/{id}/shares/{user_id}", requireApproved(app.handleAPISharesRemove))

	// Tags + counts
	mux.HandleFunc("GET /api/tags", requireApproved(app.handleAPITagsList))
	mux.HandleFunc("GET /api/counts", requireApproved(app.handleAPICounts))

	// Admin
	mux.HandleFunc("GET /admin", requireAdmin(app.handleAdmin))
	mux.HandleFunc("GET /admin/users/{id}/notes", requireAdmin(app.handleAdminUserNotes))
	mux.HandleFunc("POST /admin/users/{id}/reset-password", requireAdmin(app.handleAdminResetPassword))
	mux.HandleFunc("POST /admin/users/{id}/{action}", requireAdmin(app.handleAdminAction))
}

// ───── Banner & network helpers ─────

func printStartupBanner(port int) {
	fmt.Println()
	fmt.Println("  Yehnote 已啟動,可從以下網址連線:")
	fmt.Printf("    本機:  http://localhost:%d\n", port)
	for _, ip := range lanIPv4s() {
		fmt.Printf("    區網:  http://%s:%d\n", ip, port)
	}
	fmt.Println()
	fmt.Println("  按 Ctrl+C 結束")
	fmt.Println()
}

func lanIPv4s() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.IsLoopback() {
				continue
			}
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				ips = append(ips, ip4.String())
			}
		}
	}
	return ips
}

// ───── PID file ─────

type pidInfo struct {
	PID       int
	Port      int
	StartedAt time.Time
}

func writePIDFile(path string, port int) error {
	content := fmt.Sprintf("%d\n%d\n%s\n", os.Getpid(), port, time.Now().UTC().Format(time.RFC3339))
	return os.WriteFile(path, []byte(content), 0o644)
}

func readPIDFile(path string) (*pidInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := splitLines(string(data))
	if len(lines) < 3 {
		return nil, fmt.Errorf("pid file malformed")
	}
	pid, err := strconv.Atoi(lines[0])
	if err != nil {
		return nil, err
	}
	port, _ := strconv.Atoi(lines[1])
	t, _ := time.Parse(time.RFC3339, lines[2])
	return &pidInfo{PID: pid, Port: port, StartedAt: t}, nil
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, c := range s {
		if c == '\n' {
			out = append(out, cur)
			cur = ""
		} else if c != '\r' {
			cur += string(c)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// ───── File logging ─────

// logRetentionDays — yehnote-YYYY-MM-DD.log 比這個天數舊的會在啟動時刪除。
const logRetentionDays = 30

func setupFileLogging(dataDir string) func() {
	logDir := filepath.Join(dataDir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return func() {}
	}
	cleanOldLogs(logDir, logRetentionDays)
	today := time.Now().Format("2006-01-02")
	f, err := os.OpenFile(
		filepath.Join(logDir, "yehnote-"+today+".log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY,
		0o644,
	)
	if err != nil {
		return func() {}
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
	log.SetFlags(log.LstdFlags)
	return func() { _ = f.Close() }
}

var dailyLogRE = regexp.MustCompile(`^yehnote-(\d{4}-\d{2}-\d{2})\.log$`)

// cleanOldLogs deletes per-day log files older than `keepDays` days.
// Files matching `yehnote-YYYY-MM-DD.log` whose embedded date is more than
// `keepDays` days ago at startup are removed.
func cleanOldLogs(logDir string, keepDays int) {
	cutoff := time.Now().AddDate(0, 0, -keepDays)
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := dailyLogRE.FindStringSubmatch(e.Name())
		if len(m) < 2 {
			continue
		}
		t, err := time.Parse("2006-01-02", m[1])
		if err != nil {
			continue
		}
		if t.Before(cutoff) {
			if err := os.Remove(filepath.Join(logDir, e.Name())); err == nil {
				removed++
			}
		}
	}
	if removed > 0 {
		log.Printf("[INFO] log rotation: removed %d log file(s) older than %d days", removed, keepDays)
	}
}

// ───── HTTP access log middleware ─────

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *loggingResponseWriter) WriteHeader(s int) {
	w.status = s
	w.ResponseWriter.WriteHeader(s)
}

func accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lrw := &loggingResponseWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(lrw, r)
		// Skip noisy static / healthz noise.
		if strings.HasPrefix(r.URL.Path, "/static/") || r.URL.Path == "/healthz" {
			return
		}
		userTag := "-"
		if u := currentUser(r); u != nil {
			userTag = "@" + u.Username
		}
		log.Printf("%s %s %s %s -> %d (%v)",
			remoteIP(r), userTag, r.Method, r.URL.Path, lrw.status, time.Since(start))
	})
}

// logEvent is the structured event logger used by handlers for important
// non-routine actions (login, register, admin actions, share changes …).
// Format: `[LEVEL] EVENT actor=… ...`
func logEvent(level, event string, fields map[string]any) {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %s", level, event)
	// Stable key order so log lines diff cleanly
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sortStrings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%v", k, fields[k])
	}
	log.Print(b.String())
}

func sortStrings(s []string) {
	// Tiny insertion sort — fields are usually 1-4 keys.
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

func remoteIP(r *http.Request) string {
	if h := r.Header.Get("X-Forwarded-For"); h != "" {
		return h
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
