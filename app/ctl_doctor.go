package main

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type checkResult struct {
	name    string
	status  string // ok | warn | fail | info
	message string
}

func ctlDoctor() {
	cc := openCtlContext()
	defer cc.closer()

	results := []checkResult{}

	// 1. Config
	results = append(results, checkResult{"設定檔", "ok",
		fmt.Sprintf("解析成功,埠 %d, 註冊政策 %s", cc.Cfg.Server.Port, cc.Cfg.Registration.Mode)})

	// 2. DB
	if cc.DB == nil {
		results = append(results, checkResult{"資料庫", "fail", "找不到或無法開啟 yehnote.db"})
	} else {
		var v int
		if err := cc.DB.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
			results = append(results, checkResult{"資料庫", "fail", err.Error()})
		} else {
			results = append(results, checkResult{"資料庫 schema 版本", "ok", fmt.Sprintf("v%d", v)})
		}
		// integrity check
		row := cc.DB.QueryRow(`PRAGMA integrity_check`)
		var integrity string
		_ = row.Scan(&integrity)
		if integrity == "ok" {
			results = append(results, checkResult{"資料庫完整性", "ok", "integrity_check = ok"})
		} else {
			results = append(results, checkResult{"資料庫完整性", "fail", integrity})
		}
	}

	// 3. Port availability (or reachable when running)
	port := cc.Cfg.Server.Port
	if portInUse(port) {
		// Probably our own server
		pi, _ := readPIDFile(filepath.Join(cc.Cfg.Storage.DataDir, "yehnote.pid"))
		if pi != nil && processAlive(pi.PID) {
			results = append(results, checkResult{fmt.Sprintf("埠 %d", port), "ok", fmt.Sprintf("由本服務佔用 (PID %d)", pi.PID)})
		} else {
			results = append(results, checkResult{fmt.Sprintf("埠 %d", port), "warn", "被其他程式佔用"})
		}
	} else {
		results = append(results, checkResult{fmt.Sprintf("埠 %d", port), "ok", "可用"})
	}

	// 4. User dirs
	if cc.DB != nil {
		results = append(results, checkUserDirs(cc.DB, cc.Cfg.Storage.DataDir))
	}

	// 5. Note .md files
	if cc.DB != nil {
		results = append(results, checkNoteFiles(cc.DB, cc.Cfg.Storage.DataDir))
	}

	// 6. FTS5 sync
	if cc.DB != nil {
		var notesN, ftsN int
		_ = cc.DB.QueryRow(`SELECT COUNT(*) FROM notes WHERE is_trashed=0`).Scan(&notesN)
		_ = cc.DB.QueryRow(`SELECT COUNT(*) FROM notes_fts`).Scan(&ftsN)
		if notesN == ftsN {
			results = append(results, checkResult{"FTS5 索引", "ok", fmt.Sprintf("%d 筆,與筆記表一致", ftsN)})
		} else {
			results = append(results, checkResult{"FTS5 索引", "warn",
				fmt.Sprintf("notes=%d 但 notes_fts=%d 有偏差", notesN, ftsN)})
		}
	}

	// 7. Disk usage
	results = append(results, checkResult{"磁碟使用",
		"info", humanizeBytes(dirSize(cc.Cfg.Storage.DataDir))})

	// 8. Last log line
	if line := lastLogLine(filepath.Join(cc.Cfg.Storage.DataDir, "logs")); line != "" {
		results = append(results, checkResult{"最後 log", "info", line})
	}

	// Print
	fmt.Println(cBold + "Yehnote 健康檢查" + cReset)
	fmt.Println()
	fails, warns := 0, 0
	for _, r := range results {
		var sym string
		switch r.status {
		case "ok":
			sym = cGreen + "✓" + cReset
		case "warn":
			sym = cYellow + "⚠" + cReset
			warns++
		case "fail":
			sym = cRed + "✗" + cReset
			fails++
		case "info":
			sym = cDim + "·" + cReset
		}
		fmt.Printf(" %s  %-22s  %s\n", sym, r.name, r.message)
	}
	fmt.Println()
	if fails == 0 && warns == 0 {
		fmt.Println(cGreen + cBold + "全部通過 ✓" + cReset)
	} else {
		fmt.Printf("%d 個問題、%d 個警告\n", fails, warns)
	}
}

func checkUserDirs(db *sql.DB, dataDir string) checkResult {
	rows, err := db.Query(`SELECT username FROM users WHERE status='approved'`)
	if err != nil {
		return checkResult{"使用者目錄", "fail", err.Error()}
	}
	defer rows.Close()
	missing := 0
	total := 0
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err == nil {
			total++
			if _, err := os.Stat(filepath.Join(dataDir, "users", u)); os.IsNotExist(err) {
				missing++
			}
		}
	}
	if missing == 0 {
		return checkResult{"使用者目錄", "ok", fmt.Sprintf("%d 位使用者全部存在", total)}
	}
	return checkResult{"使用者目錄", "warn", fmt.Sprintf("%d/%d 位使用者目錄缺失", missing, total)}
}

func checkNoteFiles(db *sql.DB, dataDir string) checkResult {
	rows, err := db.Query(`
        SELECT n.id, u.username FROM notes n
        JOIN users u ON u.id = n.user_id
        WHERE n.is_trashed = 0
    `)
	if err != nil {
		return checkResult{"筆記檔案", "fail", err.Error()}
	}
	defer rows.Close()
	missing, total := 0, 0
	for rows.Next() {
		var id, u string
		if err := rows.Scan(&id, &u); err != nil {
			continue
		}
		total++
		if _, err := os.Stat(notePath(dataDir, u, id)); os.IsNotExist(err) {
			missing++
		}
	}
	if missing == 0 {
		return checkResult{"筆記 .md 檔", "ok", fmt.Sprintf("%d 篇全部存在", total)}
	}
	return checkResult{"筆記 .md 檔", "warn", fmt.Sprintf("%d/%d 篇 .md 檔缺失", missing, total)}
}

func portInUse(port int) bool {
	d := net.Dialer{Timeout: 200 * time.Millisecond}
	conn, err := d.DialContext(context.Background(), "tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func dirSize(path string) int64 {
	var total int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func humanizeBytes(b int64) string {
	const k = 1024
	if b < k {
		return fmt.Sprintf("%d B", b)
	}
	if b < k*k {
		return fmt.Sprintf("%.1f KB", float64(b)/k)
	}
	if b < k*k*k {
		return fmt.Sprintf("%.1f MB", float64(b)/(k*k))
	}
	return fmt.Sprintf("%.2f GB", float64(b)/(k*k*k))
}

func lastLogLine(logDir string) string {
	files, err := os.ReadDir(logDir)
	if err != nil {
		return ""
	}
	var latest string
	for _, f := range files {
		if !f.IsDir() && f.Name() > latest {
			latest = f.Name()
		}
	}
	if latest == "" {
		return ""
	}
	lines := tailFile(filepath.Join(logDir, latest), 1)
	if len(lines) == 0 {
		return ""
	}
	if len(lines[0]) > 100 {
		return lines[0][:100] + "…"
	}
	return lines[0]
}
