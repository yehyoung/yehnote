package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ───── config ─────

func ctlConfig(args []string) {
	if len(args) == 0 {
		fmt.Println("用法: ctl config <show | set <key> <value> | get <key>>")
		return
	}
	switch args[0] {
	case "show":
		data, err := os.ReadFile("config.yaml")
		if err != nil {
			fmt.Println(cRed + err.Error() + cReset)
			return
		}
		fmt.Println(string(data))
	case "get":
		if len(args) < 2 {
			fmt.Println("缺少 key")
			return
		}
		v := readConfigKey(args[1])
		fmt.Println(v)
	case "set":
		if len(args) < 3 {
			fmt.Println("用法: ctl config set <key> <value>")
			return
		}
		if err := writeConfigKey(args[1], args[2]); err != nil {
			fmt.Println(cRed + err.Error() + cReset)
			return
		}
		fmt.Println(cGreen + "✓ 已寫入 config.yaml — 重啟服務生效" + cReset)
	default:
		fmt.Println("未知子指令")
	}
}

func readConfigKey(key string) string {
	cfg, err := loadConfig("config.yaml")
	if err != nil {
		return ""
	}
	switch key {
	case "host":
		return cfg.Server.Host
	case "port":
		return fmt.Sprintf("%d", cfg.Server.Port)
	case "data_dir":
		return cfg.Storage.DataDir
	case "site.name":
		return cfg.Site.Name
	case "site.base_url":
		return cfg.Site.BaseURL
	case "registration.mode":
		return cfg.Registration.Mode
	}
	return ""
}

func writeConfigKey(key, value string) error {
	data, err := os.ReadFile("config.yaml")
	if err != nil {
		return err
	}
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		raw = map[string]any{}
	}
	parts := strings.Split(key, ".")
	if len(parts) == 1 {
		raw[parts[0]] = parseConfigValue(value)
	} else {
		// nested 1 level (sufficient for our config)
		section, _ := raw[parts[0]].(map[string]any)
		if section == nil {
			section = map[string]any{}
		}
		section[parts[1]] = parseConfigValue(value)
		raw[parts[0]] = section
	}
	out, err := yaml.Marshal(raw)
	if err != nil {
		return err
	}
	return os.WriteFile("config.yaml", out, 0o644)
}

func parseConfigValue(s string) any {
	// try int
	var i int
	if _, err := fmt.Sscanf(s, "%d", &i); err == nil && fmt.Sprintf("%d", i) == s {
		return i
	}
	if s == "true" {
		return true
	}
	if s == "false" {
		return false
	}
	return s
}

// ───── clean ─────

func ctlClean(args []string) {
	if len(args) == 0 {
		fmt.Println("用法: ctl clean <sessions | orphan-files>")
		return
	}
	cc := openCtlContext()
	defer cc.closer()
	switch args[0] {
	case "sessions":
		if cc.DB == nil {
			fmt.Println(cRed + "資料庫未開啟" + cReset)
			return
		}
		now := time.Now().Unix()
		res, err := cc.DB.Exec(`DELETE FROM sessions WHERE expires_at < ?`, now)
		if err != nil {
			fmt.Println(cRed + err.Error() + cReset)
			return
		}
		n, _ := res.RowsAffected()
		fmt.Printf(cGreen+"✓ 刪除 %d 筆過期 session%s\n", n, cReset)
	case "orphan-files":
		cleanOrphanFiles(cc)
	default:
		fmt.Println("未知子指令")
	}
}

func cleanOrphanFiles(cc *ctlContext) {
	if cc.DB == nil {
		fmt.Println(cRed + "資料庫未開啟" + cReset)
		return
	}
	usersDir := filepath.Join(cc.Cfg.Storage.DataDir, "users")
	entries, err := os.ReadDir(usersDir)
	if err != nil {
		fmt.Println(cYellow + "找不到 users 目錄" + cReset)
		return
	}

	// Collect note IDs from DB by user
	dbIDs := map[string]map[string]bool{}
	rows, _ := cc.DB.Query(`
        SELECT u.username, n.id FROM notes n
        JOIN users u ON u.id = n.user_id
    `)
	for rows.Next() {
		var u, id string
		_ = rows.Scan(&u, &id)
		if dbIDs[u] == nil {
			dbIDs[u] = map[string]bool{}
		}
		dbIDs[u][id] = true
	}
	rows.Close()

	totalOrphan := 0
	totalSize := int64(0)
	var orphans []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		username := e.Name()
		notesDir := filepath.Join(usersDir, username, "notes")
		notes, _ := os.ReadDir(notesDir)
		for _, n := range notes {
			if n.IsDir() || !strings.HasSuffix(n.Name(), ".md") {
				continue
			}
			id := strings.TrimSuffix(n.Name(), ".md")
			if !dbIDs[username][id] {
				p := filepath.Join(notesDir, n.Name())
				info, _ := n.Info()
				if info != nil {
					totalSize += info.Size()
				}
				totalOrphan++
				orphans = append(orphans, p)
			}
		}
	}
	if totalOrphan == 0 {
		fmt.Println(cGreen + "沒有孤兒檔" + cReset)
		return
	}
	fmt.Printf("找到 %d 個孤兒 .md 檔(約 %s)\n", totalOrphan, humanizeBytes(totalSize))
	for _, p := range orphans {
		fmt.Println("  " + p)
	}
	fmt.Print("\n刪除這些檔案?(yes/no): ")
	var confirm string
	fmt.Scanln(&confirm)
	if strings.TrimSpace(confirm) != "yes" {
		fmt.Println("已取消")
		return
	}
	for _, p := range orphans {
		_ = os.Remove(p)
	}
	fmt.Println(cGreen + "✓ 已清除" + cReset)
}

// ───── note ─────

func ctlNote(args []string) {
	if len(args) == 0 {
		fmt.Println("用法: ctl note <list <user> | export <user> --to=<dir> | purge-trash [--days=30]>")
		return
	}
	cc := openCtlContext()
	defer cc.closer()
	if cc.DB == nil {
		fmt.Println(cRed + "資料庫未開啟" + cReset)
		return
	}
	switch args[0] {
	case "list":
		if len(args) < 2 {
			fmt.Println("缺少使用者")
			return
		}
		u, err := resolveUser(cc.DB, args[1])
		if err != nil {
			fmt.Println(cRed + "找不到使用者" + cReset)
			return
		}
		notes, _ := listAllNotesForAdmin(cc.DB, u.ID)
		fmt.Printf("@%s 的筆記 (共 %d 篇)\n\n", u.Username, len(notes))
		for _, n := range notes {
			marker := ""
			if n.IsTrashed {
				marker = cDim + " [trash]" + cReset
			}
			star := ""
			if n.IsStarred {
				star = "⭐ "
			}
			fmt.Printf("  %s  %s%-40s  %-8s  %s%s\n",
				n.UpdatedAt.Local().Format("01-02 15:04"),
				star, truncate(n.Title, 40), n.Visibility, n.NotebookName, marker)
		}
	case "export":
		if len(args) < 2 {
			fmt.Println("缺少使用者")
			return
		}
		dest := "./export"
		for _, a := range args[2:] {
			if strings.HasPrefix(a, "--to=") {
				dest = strings.TrimPrefix(a, "--to=")
			}
		}
		u, err := resolveUser(cc.DB, args[1])
		if err != nil {
			fmt.Println(cRed + "找不到使用者" + cReset)
			return
		}
		notes, _ := listAllNotesForAdmin(cc.DB, u.ID)
		_ = os.MkdirAll(dest, 0o755)
		count := 0
		for _, n := range notes {
			src := notePath(cc.Cfg.Storage.DataDir, u.Username, n.ID)
			data, err := os.ReadFile(src)
			if err != nil {
				continue
			}
			fname := safeFilename(n.Title) + "-" + n.ID[:8] + ".md"
			if err := os.WriteFile(filepath.Join(dest, fname), data, 0o644); err == nil {
				count++
			}
		}
		fmt.Printf(cGreen+"✓ 匯出 %d 篇至 %s%s\n", count, dest, cReset)
	case "purge-trash":
		days := 30
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "--days=") {
				fmt.Sscanf(strings.TrimPrefix(a, "--days="), "%d", &days)
			}
		}
		cutoff := time.Now().AddDate(0, 0, -days).Unix()
		// list first
		rows, _ := cc.DB.Query(`SELECT id, user_id FROM notes WHERE is_trashed=1 AND trashed_at < ?`, cutoff)
		var toDelete []struct{ id, username string }
		for rows.Next() {
			var id string
			var uid int64
			_ = rows.Scan(&id, &uid)
			u, _ := getUserByID(cc.DB, uid)
			if u != nil {
				toDelete = append(toDelete, struct{ id, username string }{id, u.Username})
			}
		}
		rows.Close()
		if len(toDelete) == 0 {
			fmt.Printf("沒有超過 %d 天的廢紙簍筆記\n", days)
			return
		}
		fmt.Printf("將永久刪除 %d 篇超過 %d 天的廢紙簍筆記。輸入 'yes' 確認:", len(toDelete), days)
		var confirm string
		fmt.Scanln(&confirm)
		if strings.TrimSpace(confirm) != "yes" {
			fmt.Println("已取消")
			return
		}
		for _, item := range toDelete {
			_, _ = cc.DB.Exec(`DELETE FROM notes WHERE id=?`, item.id)
			_, _ = cc.DB.Exec(`DELETE FROM notes_fts WHERE note_id=?`, item.id)
			_ = os.Remove(notePath(cc.Cfg.Storage.DataDir, item.username, item.id))
		}
		fmt.Printf(cGreen+"✓ 已永久刪除 %d 篇%s\n", len(toDelete), cReset)
	default:
		fmt.Println("未知子指令")
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func safeFilename(s string) string {
	if s == "" {
		s = "untitled"
	}
	bad := []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"}
	for _, b := range bad {
		s = strings.ReplaceAll(s, b, "_")
	}
	return strings.TrimSpace(s)
}
