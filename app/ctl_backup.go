package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func ctlBackup(args []string) {
	cc := openCtlContext()
	cc.closer()

	out := fmt.Sprintf("yehnote-backup-%s.zip", time.Now().Format("2006-01-02-150405"))
	for _, a := range args {
		if strings.HasPrefix(a, "--to=") {
			out = strings.TrimPrefix(a, "--to=")
		}
	}
	if err := zipDataDir(cc.Cfg.Storage.DataDir, out); err != nil {
		fmt.Println(cRed + "備份失敗: " + err.Error() + cReset)
		return
	}
	info, _ := os.Stat(out)
	size := int64(0)
	if info != nil {
		size = info.Size()
	}
	fmt.Printf(cGreen+"✓ 備份完成 → %s (%s)%s\n", out, humanizeBytes(size), cReset)
}

func zipDataDir(srcDir, outFile string) error {
	f, err := os.Create(outFile)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()

	srcDir = filepath.Clean(srcDir)
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		// Skip live PID file (process-specific) and any temp lock files.
		base := filepath.Base(path)
		if base == "yehnote.pid" {
			return nil
		}
		rel, err := filepath.Rel(filepath.Dir(srcDir), path)
		if err != nil {
			return err
		}
		// Use forward slashes inside zip
		rel = strings.ReplaceAll(rel, "\\", "/")
		if info.IsDir() {
			if path != srcDir {
				_, err = zw.Create(rel + "/")
			}
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = rel
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(w, src)
		return err
	})
}

func ctlRestore(args []string) {
	if len(args) < 1 {
		fmt.Println("用法: ctl restore <file.zip>")
		return
	}
	zipPath := args[0]
	cc := openCtlContext()
	defer cc.closer()

	// Make sure server is not running
	pidPath := filepath.Join(cc.Cfg.Storage.DataDir, "yehnote.pid")
	if pi, err := readPIDFile(pidPath); err == nil && processAlive(pi.PID) {
		fmt.Println(cRed + "服務正在執行中,請先 'ctl stop' 再還原" + cReset)
		return
	}

	fmt.Println(cYellow + "⚠ 還原會覆蓋目前的 data/ 目錄。" + cReset)
	fmt.Print("輸入 'yes' 繼續:")
	var confirm string
	fmt.Scanln(&confirm)
	if strings.TrimSpace(confirm) != "yes" {
		fmt.Println("已取消")
		return
	}

	// Move existing data/ aside
	bak := cc.Cfg.Storage.DataDir + ".bak-" + time.Now().Format("20060102-150405")
	if _, err := os.Stat(cc.Cfg.Storage.DataDir); err == nil {
		if err := os.Rename(cc.Cfg.Storage.DataDir, bak); err != nil {
			fmt.Println(cRed + "備份原 data/ 失敗: " + err.Error() + cReset)
			return
		}
		fmt.Println(cDim + "原 data/ 已重新命名為 " + bak + cReset)
	}
	if err := unzipTo(zipPath, "."); err != nil {
		fmt.Println(cRed + "還原失敗: " + err.Error() + cReset)
		// try roll back
		_ = os.RemoveAll(cc.Cfg.Storage.DataDir)
		_ = os.Rename(bak, cc.Cfg.Storage.DataDir)
		return
	}
	fmt.Println(cGreen + "✓ 已還原" + cReset)
}

func unzipTo(zipPath, destRoot string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		dest := filepath.Join(destRoot, f.Name)
		// Prevent zip-slip
		if !strings.HasPrefix(filepath.Clean(dest), filepath.Clean(destRoot)) {
			return fmt.Errorf("不安全的路徑: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(dest, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
