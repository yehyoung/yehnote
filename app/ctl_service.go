package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

// ───── status ─────

func ctlStatus() {
	cc := openCtlContext()
	defer cc.closer()

	pidPath := filepath.Join(cc.Cfg.Storage.DataDir, "yehnote.pid")
	pi, err := readPIDFile(pidPath)

	if err != nil {
		fmt.Println(cRed + "🔴 服務未執行" + cReset + cDim + "  (找不到 PID 檔)" + cReset)
		fmt.Println()
		showCounts(cc.DB)
		return
	}
	if !processAlive(pi.PID) {
		fmt.Println(cRed + "🔴 服務未執行" + cReset + cDim + "  (PID 檔殘留,已清除)" + cReset)
		_ = os.Remove(pidPath)
		fmt.Println()
		showCounts(cc.DB)
		return
	}

	resp := healthCheck(pi.Port)

	fmt.Println(cBold + cGreen + "🟢 服務執行中" + cReset)
	fmt.Printf("  PID:       %d\n", pi.PID)
	fmt.Printf("  埠:        %d\n", pi.Port)
	fmt.Printf("  啟動時間:  %s  (%s 前)\n", pi.StartedAt.Local().Format("2006-01-02 15:04:05"), humanizeDuration(timeSince(pi.StartedAt)))
	if resp {
		fmt.Println("  /healthz:  " + cGreen + "OK" + cReset)
	} else {
		fmt.Println("  /healthz:  " + cYellow + "無回應(可能正在啟動)" + cReset)
	}
	for _, ip := range lanIPv4s() {
		fmt.Printf("  網址:      http://%s:%d\n", ip, pi.Port)
	}
	fmt.Println()
	showCounts(cc.DB)
}

func showCounts(db *sql.DB) {
	if db == nil {
		fmt.Println(cDim + "  (DB 未開啟,無法顯示計數)" + cReset)
		return
	}
	var users, notes, notebooks, tags int
	_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users)
	_ = db.QueryRow(`SELECT COUNT(*) FROM notes WHERE is_trashed=0`).Scan(&notes)
	_ = db.QueryRow(`SELECT COUNT(*) FROM notebooks`).Scan(&notebooks)
	_ = db.QueryRow(`SELECT COUNT(*) FROM tags`).Scan(&tags)
	fmt.Printf("  使用者:    %d\n", users)
	fmt.Printf("  筆記:      %d\n", notes)
	fmt.Printf("  筆記本:    %d\n", notebooks)
	fmt.Printf("  標籤:      %d\n", tags)
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		return windowsProcessAlive(pid)
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}

func healthCheck(port int) bool {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

// ───── start / stop / restart ─────

// ctlStart launches yehnote as a child process in a new console window
// (Windows). On exit ctl returns immediately so the user gets the prompt back.
func ctlStart(args []string) {
	cc := openCtlContext()
	cc.closer()

	pidPath := filepath.Join(cc.Cfg.Storage.DataDir, "yehnote.pid")
	if pi, err := readPIDFile(pidPath); err == nil && processAlive(pi.PID) {
		fmt.Println(cYellow + "服務已在執行中 (PID " + strconv.Itoa(pi.PID) + ")" + cReset)
		return
	}

	self, err := os.Executable()
	if err != nil {
		fmt.Println(cRed + "找不到自己的執行檔: " + err.Error() + cReset)
		return
	}

	cmd := exec.Command(self, "serve", "--no-browser")
	cmd.Dir, _ = os.Getwd()
	configureDetached(cmd)
	if err := cmd.Start(); err != nil {
		fmt.Println(cRed + "啟動失敗: " + err.Error() + cReset)
		return
	}
	fmt.Print(cDim + "啟動中" + cReset)
	port := cc.Cfg.Server.Port
	for i := 0; i < 50; i++ {
		fmt.Print(".")
		time.Sleep(150 * time.Millisecond)
		if healthCheck(port) {
			fmt.Println(" " + cGreen + "✓" + cReset)
			url := fmt.Sprintf("http://localhost:%d", port)
			fmt.Printf(cGreen+"已啟動於 %s%s\n", url, cReset)
			openBrowser(url)
			return
		}
	}
	fmt.Println()
	fmt.Println(cYellow + "服務似乎還沒上線,可用 'ctl status' 再試一次" + cReset)
}

func ctlStop() {
	cc := openCtlContext()
	defer cc.closer()

	pidPath := filepath.Join(cc.Cfg.Storage.DataDir, "yehnote.pid")
	pi, err := readPIDFile(pidPath)
	if err != nil {
		fmt.Println(cYellow + "服務未執行" + cReset)
		return
	}
	if !processAlive(pi.PID) {
		fmt.Println(cYellow + "服務未執行(清除舊 PID 檔)" + cReset)
		_ = os.Remove(pidPath)
		return
	}
	if err := terminate(pi.PID); err != nil {
		fmt.Println(cRed + "停止失敗: " + err.Error() + cReset)
		return
	}
	// Wait briefly for clean exit
	for i := 0; i < 20; i++ {
		if !processAlive(pi.PID) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	_ = os.Remove(pidPath)
	fmt.Println(cGreen + "✓ 已停止" + cReset)
}

func terminate(pid int) error {
	if runtime.GOOS == "windows" {
		return exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGTERM)
}

// ───── serve (supervisor mode) ─────

func ctlServe(args []string) {
	cc := openCtlContext()
	cc.closer()

	self, err := os.Executable()
	if err != nil {
		fmt.Println(cRed + "找不到自己的執行檔: " + err.Error() + cReset)
		return
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	fmt.Println(cBold + cGreen + "✦ 監督模式啟動" + cReset + cDim + " — 按 Ctrl+C 停止" + cReset)
	fmt.Println()

	backoff := time.Second
	const maxBackoff = 30 * time.Second
	for ctx.Err() == nil {
		cmd := exec.Command(self)
		cmd.Dir, _ = os.Getwd()
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		if err := cmd.Start(); err != nil {
			fmt.Printf(cRed+"啟動失敗: %v%s\n", err, cReset)
			return
		}
		fmt.Printf(cDim+"[supervisor] yehnote 已啟動 (PID %d)%s\n", cmd.Process.Pid, cReset)

		// Wait in a goroutine so we can also react to ctx done.
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		select {
		case <-ctx.Done():
			fmt.Println()
			fmt.Println(cDim + "[supervisor] 收到中斷,正在停止子程序…" + cReset)
			_ = terminate(cmd.Process.Pid)
			<-done
			fmt.Println(cGreen + "[supervisor] 已乾淨退出" + cReset)
			return
		case err := <-done:
			if err == nil {
				fmt.Println(cDim + "[supervisor] 子程序乾淨結束 — 不重啟" + cReset)
				return
			}
			fmt.Printf(cYellow+"[supervisor] 子程序非正常結束: %v — %s 後重啟%s\n",
				err, backoff, cReset)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}
}
