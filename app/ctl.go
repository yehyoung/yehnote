package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ANSI helpers (simple — no extra deps).
const (
	cReset  = "\x1b[0m"
	cDim    = "\x1b[2m"
	cBold   = "\x1b[1m"
	cGreen  = "\x1b[32m"
	cYellow = "\x1b[33m"
	cRed    = "\x1b[31m"
	cBlue   = "\x1b[34m"
	cCyan   = "\x1b[36m"
	cGrey   = "\x1b[90m"
)

// ctlContext bundles everything ctl subcommands typically need.
type ctlContext struct {
	Cfg    *Config
	DB     *sql.DB // may be nil if ctl was launched before DB exists
	closer func()
}

func openCtlContext() *ctlContext {
	cfg, err := loadConfig("config.yaml")
	if err != nil {
		fmt.Fprintln(os.Stderr, cRed+"無法讀取 config.yaml: "+err.Error()+cReset)
		os.Exit(1)
	}
	cc := &ctlContext{Cfg: cfg}

	// Try to open DB. We open via a ctl-specific DSN that does NOT try to
	// re-run migrations or change journal mode — that way we can coexist
	// with the running server which holds the same DB in WAL mode.
	dbPath := filepath.Join(cfg.Storage.DataDir, "yehnote.db")
	if _, err := os.Stat(dbPath); err == nil {
		dsn := "file:" + dbPath + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(3000)"
		db, err := sql.Open("sqlite", dsn)
		if err == nil {
			if err := db.Ping(); err == nil {
				cc.DB = db
				cc.closer = func() { _ = db.Close() }
			} else {
				db.Close()
				fmt.Fprintln(os.Stderr, cYellow+"warn: 開啟資料庫失敗:"+err.Error()+cReset)
			}
		} else {
			fmt.Fprintln(os.Stderr, cYellow+"warn: 開啟資料庫失敗:"+err.Error()+cReset)
		}
	}
	if cc.closer == nil {
		cc.closer = func() {}
	}
	return cc
}

func runCtl(args []string) {
	if len(args) == 0 {
		ctlInteractive()
		return
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "status":
		ctlStatus()
	case "start":
		ctlStart(rest)
	case "stop":
		ctlStop()
	case "restart":
		ctlStop()
		ctlStart(rest)
	case "serve":
		ctlServe(rest)
	case "user", "users":
		ctlUser(rest)
	case "note", "notes":
		ctlNote(rest)
	case "logs":
		ctlLogs(rest)
	case "doctor":
		ctlDoctor()
	case "backup":
		ctlBackup(rest)
	case "restore":
		ctlRestore(rest)
	case "config":
		ctlConfig(rest)
	case "clean":
		ctlClean(rest)
	case "help", "--help", "-h":
		ctlHelp()
	default:
		fmt.Fprintf(os.Stderr, "未知指令: %s\n", cmd)
		ctlHelp()
		os.Exit(1)
	}
}

func ctlHelp() {
	fmt.Println(cBold + "Yehnote 控制台" + cReset)
	fmt.Println()
	fmt.Println("用法:  yehnote.exe ctl <指令> [參數...]")
	fmt.Println("不帶參數時進入互動選單。")
	fmt.Println()
	groups := []struct {
		title string
		items []string
	}{
		{"服務", []string{
			"status                       狀態(PID / 埠 / 運行時間)",
			"start                        在新視窗啟動",
			"stop                         停止執行中的服務",
			"restart                      重新啟動",
			"serve                        以監督模式跑(崩潰自動重啟)",
		}},
		{"使用者", []string{
			"user list                    列出全部",
			"user info <name>             單一帳號詳情",
			"user approve <name>          核准",
			"user reject <name>           停用",
			"user promote <name>          升管理員",
			"user demote <name>           降一般使用者",
			"user delete <name>           刪除帳號(雙確認)",
			"user reset-password <name>   重設密碼(救星)",
		}},
		{"筆記", []string{
			"note list <user>             列出某人筆記",
			"note export <user> [-o dir]  匯出 .md",
			"note purge-trash [--days=30] 清舊廢紙簍",
		}},
		{"Log / 診斷", []string{
			"logs [--tail=100] [-f]       顯示 / tail",
			"doctor                       全套健康檢查",
		}},
		{"備份 / 還原 / 清理", []string{
			"backup [--to=<file>]         打包 data/",
			"restore <file.zip>           還原",
			"clean sessions               刪過期 session",
			"clean orphan-files           清孤兒檔",
		}},
		{"設定", []string{
			"config show                  顯示設定",
			"config set <key> <value>     修改",
		}},
	}
	for _, g := range groups {
		fmt.Println(cCyan + "  " + g.title + cReset)
		for _, it := range g.items {
			fmt.Println("    " + it)
		}
		fmt.Println()
	}
}

// ───── Interactive menu ─────

func ctlInteractive() {
	reader := bufio.NewReader(os.Stdin)
	for {
		clearScreen()
		running := showInteractiveHeader()
		fmt.Println()
		fmt.Println("  " + cBold + cCyan + "── 快速動作 ──" + cReset)
		if running {
			fmt.Println("  " + cBold + "b)" + cReset + " 🌐 在瀏覽器打開")
			fmt.Println("  " + cBold + "a)" + cReset + " 🛠 開啟管理頁")
			fmt.Println("  " + cBold + "x)" + cReset + " ⏹  停止服務")
			fmt.Println("  " + cBold + "r)" + cReset + " 🔁 重新啟動")
		} else {
			fmt.Println("  " + cBold + cGreen + "s)" + cReset + " ▶ 啟動 Yehnote(會自動開瀏覽器)")
		}
		fmt.Println()
		fmt.Println("  " + cBold + cCyan + "── 進階 ──" + cReset)
		fmt.Println("  " + cBold + "1)" + cReset + " 服務管理")
		fmt.Println("  " + cBold + "2)" + cReset + " 使用者管理")
		fmt.Println("  " + cBold + "3)" + cReset + " 即時 log")
		fmt.Println("  " + cBold + "4)" + cReset + " 診斷檢查 (doctor)")
		fmt.Println("  " + cBold + "5)" + cReset + " 備份 / 還原")
		fmt.Println("  " + cBold + "6)" + cReset + " 清理")
		fmt.Println("  " + cBold + "7)" + cReset + " 設定")
		fmt.Println("  " + cBold + "8)" + cReset + " 筆記管理")
		fmt.Println()
		fmt.Println("  " + cBold + "q)" + cReset + " 離開")
		fmt.Println()
		fmt.Print("> ")
		choice, _ := reader.ReadString('\n')
		choice = strings.TrimSpace(choice)
		switch choice {
		case "s", "S":
			if running {
				toastInline("服務已在執行中", cYellow)
			} else {
				ctlStart(nil)
			}
			pause(reader)
		case "b", "B":
			openLocal("/")
		case "a", "A":
			openLocal("/admin")
		case "x", "X":
			ctlStop()
			pause(reader)
		case "r", "R":
			ctlStop()
			ctlStart(nil)
			pause(reader)
		case "1":
			interactiveService(reader)
		case "2":
			interactiveUser(reader)
		case "3":
			ctlLogs([]string{"--tail=200"})
			pause(reader)
		case "4":
			ctlDoctor()
			pause(reader)
		case "5":
			interactiveBackup(reader)
		case "6":
			interactiveClean(reader)
		case "7":
			ctlConfig([]string{"show"})
			pause(reader)
		case "8":
			interactiveNote(reader)
		case "q", "Q", "exit", "quit":
			fmt.Println("再會 👋")
			return
		case "":
			// no-op (just refresh header)
		default:
			fmt.Println(cYellow + "未知選項" + cReset)
			pause(reader)
		}
	}
}

func openLocal(path string) {
	cfg, _ := loadConfig("config.yaml")
	port := 8080
	if cfg != nil && cfg.Server.Port != 0 {
		port = cfg.Server.Port
	}
	openBrowser(fmt.Sprintf("http://localhost:%d%s", port, path))
}

func toastInline(msg, color string) {
	fmt.Println(color + "  " + msg + cReset)
}

// showInteractiveHeader prints the status banner and returns true if the
// server appears to be currently running.
func showInteractiveHeader() bool {
	fmt.Println()
	fmt.Println(cBold + cBlue + "  ┌─────────────────────────────────────────┐" + cReset)
	fmt.Println(cBold + cBlue + "  │           " + cReset + cBold + "Yehnote 控制台 v1" + cReset + cBold + cBlue + "             │" + cReset)
	fmt.Println(cBold + cBlue + "  └─────────────────────────────────────────┘" + cReset)
	pi, _ := readPIDFile(filepath.Join("./data", "yehnote.pid"))
	running := pi != nil && processAlive(pi.PID)
	fmt.Println()
	if running {
		fmt.Printf("  %s🟢 服務執行中%s  · PID %d · 已運行 %s\n",
			cGreen+cBold, cReset, pi.PID, humanizeDuration(timeSince(pi.StartedAt)))
		ips := lanIPv4s()
		if len(ips) > 0 {
			fmt.Printf("  📡 %shttp://%s:%d%s   (區網)\n", cCyan, ips[0], pi.Port, cReset)
		}
		fmt.Printf("  📡 %shttp://localhost:%d%s   (本機)\n", cCyan, pi.Port, cReset)
	} else {
		fmt.Printf("  %s🔴 服務未執行%s   按 %ss%s 啟動\n",
			cRed+cBold, cReset, cBold+cGreen, cReset)
	}
	return running
}

func pause(reader *bufio.Reader) {
	fmt.Print("\n按 Enter 繼續...")
	_, _ = reader.ReadString('\n')
}

func clearScreen() {
	// ANSI clear
	fmt.Print("\x1b[H\x1b[2J")
}

func interactiveService(r *bufio.Reader) {
	clearScreen()
	fmt.Println(cBold + "服務管理" + cReset)
	fmt.Println()
	fmt.Println("  1) status")
	fmt.Println("  2) start (新視窗)")
	fmt.Println("  3) stop")
	fmt.Println("  4) restart")
	fmt.Println("  5) serve (監督模式,在這個視窗跑)")
	fmt.Println("  b) 返回")
	fmt.Print("\n> ")
	c, _ := r.ReadString('\n')
	switch strings.TrimSpace(c) {
	case "1":
		ctlStatus()
		pause(r)
	case "2":
		ctlStart(nil)
		pause(r)
	case "3":
		ctlStop()
		pause(r)
	case "4":
		ctlStop()
		ctlStart(nil)
		pause(r)
	case "5":
		ctlServe(nil)
	}
}

func interactiveUser(r *bufio.Reader) {
	clearScreen()
	fmt.Println(cBold + "使用者管理" + cReset)
	fmt.Println()
	fmt.Println("  1) 列出全部")
	fmt.Println("  2) 核准")
	fmt.Println("  3) 提升管理員")
	fmt.Println("  4) 降為一般")
	fmt.Println("  5) 停用")
	fmt.Println("  6) 重設密碼")
	fmt.Println("  7) 刪除")
	fmt.Println("  b) 返回")
	fmt.Print("\n> ")
	c, _ := r.ReadString('\n')
	c = strings.TrimSpace(c)
	if c == "1" {
		ctlUser([]string{"list"})
		pause(r)
		return
	}
	if c == "b" || c == "" {
		return
	}
	fmt.Print("帳號名稱:")
	name, _ := r.ReadString('\n')
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	switch c {
	case "2":
		ctlUser([]string{"approve", name})
	case "3":
		ctlUser([]string{"promote", name})
	case "4":
		ctlUser([]string{"demote", name})
	case "5":
		ctlUser([]string{"reject", name})
	case "6":
		ctlUser([]string{"reset-password", name})
	case "7":
		ctlUser([]string{"delete", name})
	}
	pause(r)
}

func interactiveBackup(r *bufio.Reader) {
	clearScreen()
	fmt.Println(cBold + "備份 / 還原" + cReset)
	fmt.Println()
	fmt.Println("  1) backup")
	fmt.Println("  2) restore <file>")
	fmt.Println("  b) 返回")
	fmt.Print("\n> ")
	c, _ := r.ReadString('\n')
	switch strings.TrimSpace(c) {
	case "1":
		ctlBackup(nil)
		pause(r)
	case "2":
		fmt.Print("zip 檔路徑:")
		p, _ := r.ReadString('\n')
		p = strings.TrimSpace(p)
		if p != "" {
			ctlRestore([]string{p})
		}
		pause(r)
	}
}

func interactiveClean(r *bufio.Reader) {
	clearScreen()
	fmt.Println(cBold + "清理" + cReset)
	fmt.Println()
	fmt.Println("  1) 過期 session")
	fmt.Println("  2) 孤兒檔")
	fmt.Println("  b) 返回")
	fmt.Print("\n> ")
	c, _ := r.ReadString('\n')
	switch strings.TrimSpace(c) {
	case "1":
		ctlClean([]string{"sessions"})
		pause(r)
	case "2":
		ctlClean([]string{"orphan-files"})
		pause(r)
	}
}

func interactiveNote(r *bufio.Reader) {
	clearScreen()
	fmt.Println(cBold + "筆記管理" + cReset)
	fmt.Println()
	fmt.Println("  1) 列出某人的筆記")
	fmt.Println("  2) 匯出 .md")
	fmt.Println("  3) 清理舊廢紙簍")
	fmt.Println("  b) 返回")
	fmt.Print("\n> ")
	c, _ := r.ReadString('\n')
	c = strings.TrimSpace(c)
	switch c {
	case "1":
		fmt.Print("使用者:")
		u, _ := r.ReadString('\n')
		ctlNote([]string{"list", strings.TrimSpace(u)})
	case "2":
		fmt.Print("使用者:")
		u, _ := r.ReadString('\n')
		fmt.Print("輸出目錄:")
		d, _ := r.ReadString('\n')
		ctlNote([]string{"export", strings.TrimSpace(u), "--to=" + strings.TrimSpace(d)})
	case "3":
		ctlNote([]string{"purge-trash"})
	}
	pause(r)
}
