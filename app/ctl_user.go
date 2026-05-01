package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

func ctlUser(args []string) {
	if len(args) == 0 {
		fmt.Println("用法: ctl user <list|info|approve|reject|promote|demote|delete|reset-password> [name|id]")
		return
	}
	cc := openCtlContext()
	defer cc.closer()
	if cc.DB == nil {
		fmt.Println(cRed + "資料庫未開啟" + cReset)
		return
	}

	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		userList(cc.DB)
	case "info":
		if len(rest) < 1 {
			fmt.Println("缺少帳號名稱")
			return
		}
		userInfo(cc.DB, rest[0])
	case "approve":
		userSetStatus(cc, rest, "approved", "✓ 已核准")
	case "reject":
		userSetStatus(cc, rest, "rejected", "✓ 已停用")
	case "promote":
		userSetRole(cc.DB, rest, "admin", "✓ 已提升為管理員")
	case "demote":
		userSetRole(cc.DB, rest, "user", "✓ 已降為一般使用者")
	case "delete":
		userDelete(cc, rest)
	case "reset-password":
		userResetPassword(cc, rest)
	default:
		fmt.Println("未知指令: " + sub)
	}
}

func resolveUser(db *sql.DB, ref string) (*User, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		return getUserByID(db, id)
	}
	return getUserByUsername(db, ref)
}

func userList(db *sql.DB) {
	rows, err := db.Query(`SELECT id, username, email, role, status, created_at FROM users ORDER BY id`)
	if err != nil {
		fmt.Println(cRed + err.Error() + cReset)
		return
	}
	defer rows.Close()
	fmt.Printf("%-4s  %-18s  %-28s  %-8s  %-10s  %s\n", "ID", "帳號", "Email", "角色", "狀態", "註冊時間")
	fmt.Println(strings.Repeat("─", 100))
	for rows.Next() {
		var id int64
		var u, e, role, status string
		var created int64
		if err := rows.Scan(&id, &u, &e, &role, &status, &created); err != nil {
			continue
		}
		statusColor := ""
		switch status {
		case "approved":
			statusColor = cGreen
		case "pending":
			statusColor = cYellow
		case "rejected":
			statusColor = cRed
		}
		roleStr := role
		if role == "admin" {
			roleStr = cBold + role + cReset
		}
		fmt.Printf("%-4d  %-18s  %-28s  %-8s  %s%-10s%s  %s\n",
			id, u, e, roleStr, statusColor, status, cReset,
			fmtUnix(created))
	}
}

func userInfo(db *sql.DB, ref string) {
	u, err := resolveUser(db, ref)
	if err != nil {
		fmt.Println(cRed + "找不到使用者: " + ref + cReset)
		return
	}
	fmt.Printf("%-12s %d\n", "ID:", u.ID)
	fmt.Printf("%-12s %s\n", "帳號:", u.Username)
	fmt.Printf("%-12s %s\n", "Email:", u.Email)
	fmt.Printf("%-12s %s\n", "角色:", u.Role)
	fmt.Printf("%-12s %s\n", "狀態:", u.Status)
	fmt.Printf("%-12s %s\n", "註冊:", u.CreatedAt.Local().Format("2006-01-02 15:04:05"))

	var notes, nb, sessions int
	_ = db.QueryRow(`SELECT COUNT(*) FROM notes WHERE user_id=?`, u.ID).Scan(&notes)
	_ = db.QueryRow(`SELECT COUNT(*) FROM notebooks WHERE user_id=?`, u.ID).Scan(&nb)
	_ = db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id=?`, u.ID).Scan(&sessions)
	fmt.Printf("%-12s %d\n", "筆記數:", notes)
	fmt.Printf("%-12s %d\n", "筆記本數:", nb)
	fmt.Printf("%-12s %d\n", "Session 數:", sessions)
}

func userSetStatus(cc *ctlContext, args []string, status, msg string) {
	if len(args) < 1 {
		fmt.Println("缺少帳號名稱")
		return
	}
	u, err := resolveUser(cc.DB, args[0])
	if err != nil {
		fmt.Println(cRed + "找不到使用者: " + args[0] + cReset)
		return
	}
	if status == "approved" {
		_ = ensureUserDirs(cc.Cfg.Storage.DataDir, u.Username)
	}
	if err := updateUserStatus(cc.DB, u.ID, status); err != nil {
		fmt.Println(cRed + err.Error() + cReset)
		return
	}
	fmt.Println(cGreen + msg + ": @" + u.Username + cReset)
}

func userSetRole(db *sql.DB, args []string, role, msg string) {
	if len(args) < 1 {
		fmt.Println("缺少帳號名稱")
		return
	}
	u, err := resolveUser(db, args[0])
	if err != nil {
		fmt.Println(cRed + "找不到使用者: " + args[0] + cReset)
		return
	}
	if role == "user" {
		// keep at least one admin
		n, _ := countActiveAdmins(db)
		if n <= 1 && u.Role == "admin" {
			fmt.Println(cRed + "至少需保留一位管理員,無法降級" + cReset)
			return
		}
	}
	if err := updateUserRole(db, u.ID, role); err != nil {
		fmt.Println(cRed + err.Error() + cReset)
		return
	}
	fmt.Println(cGreen + msg + ": @" + u.Username + cReset)
}

func userDelete(cc *ctlContext, args []string) {
	if len(args) < 1 {
		fmt.Println("缺少帳號名稱")
		return
	}
	u, err := resolveUser(cc.DB, args[0])
	if err != nil {
		fmt.Println(cRed + "找不到使用者: " + args[0] + cReset)
		return
	}
	// last admin protection
	if u.Role == "admin" {
		n, _ := countActiveAdmins(cc.DB)
		if n <= 1 {
			fmt.Println(cRed + "至少需保留一位管理員,無法刪除" + cReset)
			return
		}
	}
	r := bufio.NewReader(os.Stdin)
	fmt.Printf(cYellow+"⚠ 即將刪除 @%s,該帳號的所有筆記、筆記本、標籤都會被永久刪除。輸入帳號名稱以確認:%s\n> ", u.Username, cReset)
	confirm, _ := r.ReadString('\n')
	confirm = strings.TrimSpace(confirm)
	if confirm != u.Username {
		fmt.Println("已取消")
		return
	}
	if err := deleteUserCascade(cc.DB, u.ID); err != nil {
		fmt.Println(cRed + err.Error() + cReset)
		return
	}
	_ = os.RemoveAll(userDir(cc.Cfg.Storage.DataDir, u.Username))
	fmt.Println(cGreen + "✓ 已刪除 @" + u.Username + cReset)
}

func userResetPassword(cc *ctlContext, args []string) {
	if len(args) < 1 {
		fmt.Println("缺少帳號名稱")
		return
	}
	u, err := resolveUser(cc.DB, args[0])
	if err != nil {
		fmt.Println(cRed + "找不到使用者: " + args[0] + cReset)
		return
	}
	// Either --password=... arg or interactive prompt (hidden)
	var pw string
	for _, a := range args[1:] {
		if strings.HasPrefix(a, "--password=") {
			pw = strings.TrimPrefix(a, "--password=")
		}
	}
	if pw == "" {
		fmt.Printf("為 @%s 輸入新密碼(輸入時不顯示,至少 8 字元):", u.Username)
		raw, err := readSecret()
		fmt.Println()
		if err != nil {
			fmt.Println(cRed + "讀取密碼失敗: " + err.Error() + cReset)
			return
		}
		pw = raw
	}
	if len(pw) < 8 {
		fmt.Println(cRed + "密碼至少 8 字元" + cReset)
		return
	}
	hash, err := hashPassword(pw)
	if err != nil {
		fmt.Println(cRed + err.Error() + cReset)
		return
	}
	if err := setUserPasswordHash(cc.DB, u.ID, hash); err != nil {
		fmt.Println(cRed + err.Error() + cReset)
		return
	}
	_ = deleteAllUserSessions(cc.DB, u.ID)
	fmt.Println(cGreen + "✓ @" + u.Username + " 的密碼已重設,所有 session 已清除" + cReset)
}

func readSecret() (string, error) {
	// Hide echo when reading from stdin (Windows + Unix)
	fd := int(syscall.Stdin)
	if !term.IsTerminal(fd) {
		// Not a TTY — fall back to bufio
		r := bufio.NewReader(os.Stdin)
		s, err := r.ReadString('\n')
		return strings.TrimRight(s, "\r\n"), err
	}
	b, err := term.ReadPassword(fd)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func fmtUnix(u int64) string {
	if u == 0 {
		return "—"
	}
	return time.Unix(u, 0).Local().Format("2006-01-02 15:04")
}
