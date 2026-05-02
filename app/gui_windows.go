//go:build windows

package main

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jchv/go-webview2"
)

var (
	guiMu        sync.Mutex
	guiServerCmd *exec.Cmd
	guiPort      int
	guiWebview   webview2.WebView
)

// runGUI is the entry point when yehnote.exe is launched without arguments.
// It opens a native window (Edge WebView2) showing a HTML control panel
// that talks back to Go via webview Bind() — so this IS the management
// tool, not the notes website. The notes still open in a regular browser.
func runGUI() {
	cfg, _ := loadConfig("config.yaml")
	if cfg != nil {
		guiPort = cfg.Server.Port
	}
	if guiPort == 0 {
		guiPort = 8080
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "Yehnote 控制台",
			Width:  540,
			Height: 640,
			Center: true,
		},
	})
	if w == nil {
		// WebView2 not available — fall back to legacy text console.
		ctlInteractive()
		return
	}
	guiWebview = w
	defer w.Destroy()

	// Replace the default Windows placeholder icon with our Yehnote "Y".
	setWindowIcon(uintptr(w.Window()))

	w.Bind("ctlGetStatus", guiGetStatus)
	w.Bind("ctlStart", func() any { guiStartServer(); time.Sleep(200 * time.Millisecond); return guiGetStatus() })
	w.Bind("ctlStop", func() any { guiStopServer(); return guiGetStatus() })
	w.Bind("ctlRestart", func() any {
		guiStopServer()
		time.Sleep(400 * time.Millisecond)
		guiStartServer()
		time.Sleep(200 * time.Millisecond)
		return guiGetStatus()
	})
	w.Bind("ctlOpenNotes", func() any {
		openBrowser(fmt.Sprintf("http://localhost:%d", guiPort))
		return nil
	})
	w.Bind("ctlOpenAdmin", func() any {
		openBrowser(fmt.Sprintf("http://localhost:%d/admin", guiPort))
		return nil
	})
	w.Bind("ctlOpenLogs", func() any {
		cwd, _ := os.Getwd()
		exec.Command("explorer", filepath.Join(cwd, "data", "logs")).Start()
		return nil
	})
	w.Bind("ctlGetConfig", guiGetConfig)
	w.Bind("ctlSaveConfig", guiSaveConfig)
	w.Bind("ctlReset", func() any {
		// Stop server first
		guiStopServer()
		time.Sleep(500 * time.Millisecond)
		// Auto-backup before wiping
		cwd, _ := os.Getwd()
		backupFile := filepath.Join(cwd, fmt.Sprintf("yehnote-before-reset-%s.zip",
			time.Now().Format("2006-01-02-150405")))
		_ = zipDataDir("data", backupFile)
		// Wipe data folder. WAL files may still hold a Windows file handle for
		// a moment after the server exits — retry briefly.
		var lastErr error
		for i := 0; i < 10; i++ {
			if err := os.RemoveAll("data"); err == nil {
				lastErr = nil
				break
			} else {
				lastErr = err
				time.Sleep(200 * time.Millisecond)
			}
		}
		if lastErr != nil {
			return map[string]any{"ok": false, "error": lastErr.Error()}
		}
		// Restart fresh
		time.Sleep(300 * time.Millisecond)
		guiStartServer()
		return map[string]any{"ok": true, "backup": backupFile}
	})
	w.Bind("ctlBackup", func() any {
		cwd, _ := os.Getwd()
		out := filepath.Join(cwd, fmt.Sprintf("yehnote-backup-%s.zip", time.Now().Format("2006-01-02-150405")))
		if err := zipDataDir("data", out); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		return map[string]any{"ok": true, "file": out}
	})
	w.Bind("ctlQuit", func() any {
		guiStopServer()
		w.Terminate()
		return nil
	})

	// Auto-start server.
	go func() {
		time.Sleep(200 * time.Millisecond)
		guiStartServer()
	}()

	w.SetHtml(controlPanelHTML)
	w.Run()
	guiStopServer()
}

// ───── Config form (used by the Settings dialog) ─────

type configForm struct {
	Host         string `json:"host"`
	Port         int    `json:"port"`
	DataDir      string `json:"data_dir"`
	SiteName     string `json:"site_name"`
	BaseURL      string `json:"base_url"`
	Registration string `json:"registration"`
}

func guiGetConfig() any {
	cfg, err := loadConfig("config.yaml")
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return configForm{
		Host:         cfg.Server.Host,
		Port:         cfg.Server.Port,
		DataDir:      cfg.Storage.DataDir,
		SiteName:     cfg.Site.Name,
		BaseURL:      cfg.Site.BaseURL,
		Registration: cfg.Registration.Mode,
	}
}

func guiSaveConfig(form configForm) any {
	if form.Port < 1 || form.Port > 65535 {
		return map[string]any{"ok": false, "error": "埠號必須介於 1 ~ 65535"}
	}
	switch form.Registration {
	case "approval", "invite", "open":
	default:
		return map[string]any{"ok": false, "error": "註冊模式必須是 approval / invite / open"}
	}
	if strings.TrimSpace(form.Host) == "" {
		form.Host = "0.0.0.0"
	}
	if strings.TrimSpace(form.DataDir) == "" {
		form.DataDir = "./data"
	}
	if strings.TrimSpace(form.SiteName) == "" {
		form.SiteName = "Yehnote"
	}
	out := buildConfigYAML(form)
	if err := os.WriteFile("config.yaml", []byte(out), 0o644); err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true}
}

// buildConfigYAML emits a clean, readable config.yaml — same shape as the
// shipped template, including the comments. We rebuild from scratch (rather
// than yaml-marshalling) so the output stays human-friendly.
func buildConfigYAML(f configForm) string {
	return fmt.Sprintf(`server:
  host: "%s"        # 監聽介面(0.0.0.0 = 全部)
  port: %d             # 埠號

storage:
  data_dir: "%s"     # 資料根目錄

site:
  name: "%s"        # 顯示在頁面上的站名
  base_url: "%s"   # 用於 RSS 等絕對連結

registration:
  mode: "%s"       # approval | invite | open
                         # approval = 註冊後等管理員核准
                         # invite   = (未實作)
                         # open     = 註冊即可登入(開放網站才用)
`,
		f.Host, f.Port, f.DataDir, f.SiteName, f.BaseURL, f.Registration)
}

// guiGetStatus returns the current server state for the HTML to render.
func guiGetStatus() any {
	guiMu.Lock()
	cmd := guiServerCmd
	guiMu.Unlock()

	resp := map[string]any{
		"running": false,
		"port":    guiPort,
		"pid":     0,
		"url":     fmt.Sprintf("http://localhost:%d", guiPort),
		"lan":     []string{},
		"counts":  map[string]int{},
	}
	if cmd != nil && cmd.Process != nil && healthCheck(guiPort) {
		resp["running"] = true
		resp["pid"] = cmd.Process.Pid
		ips := lanIPv4s()
		urls := make([]string, 0, len(ips))
		for _, ip := range ips {
			urls = append(urls, fmt.Sprintf("http://%s:%d", ip, guiPort))
		}
		resp["lan"] = urls
		resp["counts"] = guiQuickCounts()
	}
	return resp
}

func guiQuickCounts() map[string]int {
	out := map[string]int{}
	cfg, _ := loadConfig("config.yaml")
	if cfg == nil {
		return out
	}
	dbPath := filepath.Join(cfg.Storage.DataDir, "yehnote.db")
	if _, err := os.Stat(dbPath); err != nil {
		return out
	}
	dsn := "file:" + dbPath + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(2000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return out
	}
	defer db.Close()
	queries := map[string]string{
		"users":     `SELECT COUNT(*) FROM users WHERE status='approved'`,
		"notes":     `SELECT COUNT(*) FROM notes WHERE is_trashed=0`,
		"notebooks": `SELECT COUNT(*) FROM notebooks`,
	}
	for k, q := range queries {
		var n int
		_ = db.QueryRow(q).Scan(&n)
		out[k] = n
	}
	return out
}

func guiStartServer() {
	guiMu.Lock()
	if guiServerCmd != nil && guiServerCmd.Process != nil {
		guiMu.Unlock()
		return
	}
	guiMu.Unlock()

	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "serve", "--no-browser")
	cmd.Dir, _ = os.Getwd()
	configureHidden(cmd)

	cwd, _ := os.Getwd()
	logsDir := filepath.Join(cwd, "data", "logs")
	_ = os.MkdirAll(logsDir, 0o755)
	logPath := filepath.Join(logsDir, "tray-server.log")
	// Rotate if over 5 MB — keep one .old generation.
	if info, err := os.Stat(logPath); err == nil && info.Size() > 5*1024*1024 {
		_ = os.Remove(logPath + ".old")
		_ = os.Rename(logPath, logPath+".old")
	}
	if logF, err := os.OpenFile(logPath,
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		cmd.Stdout = logF
		cmd.Stderr = logF
	}
	if err := cmd.Start(); err != nil {
		return
	}
	guiMu.Lock()
	guiServerCmd = cmd
	guiMu.Unlock()

	go func() {
		_ = cmd.Wait()
		guiMu.Lock()
		stoppedByUs := guiServerCmd != cmd
		if !stoppedByUs {
			guiServerCmd = nil
		}
		guiMu.Unlock()
	}()

	// Wait briefly for /healthz so first status read after Start sees running=true
	for i := 0; i < 40; i++ {
		time.Sleep(150 * time.Millisecond)
		if healthCheck(guiPort) {
			return
		}
	}
}

func guiStopServer() {
	guiMu.Lock()
	cmd := guiServerCmd
	guiServerCmd = nil
	guiMu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = terminate(cmd.Process.Pid)
}

// configureHidden — child runs without a visible console window but stdio
// is inherited so we can capture it via cmd.Stdout/Stderr.
func configureHidden(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}

// openAppWindow — kept as alias to openBrowser (notes app stays in real browser).
func openAppWindow(url string) { openBrowser(url) }
