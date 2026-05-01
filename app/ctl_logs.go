package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func ctlLogs(args []string) {
	cc := openCtlContext()
	defer cc.closer()

	tail := 100
	follow := false
	grep := ""
	for _, a := range args {
		switch {
		case a == "-f" || a == "--follow":
			follow = true
		case strings.HasPrefix(a, "--tail="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--tail="))
			if err == nil && n > 0 {
				tail = n
			}
		case strings.HasPrefix(a, "--grep="):
			grep = strings.TrimPrefix(a, "--grep=")
		}
	}

	logDir := filepath.Join(cc.Cfg.Storage.DataDir, "logs")
	files, err := os.ReadDir(logDir)
	if err != nil {
		fmt.Println(cYellow + "尚無 log 目錄,服務還沒啟動過" + cReset)
		return
	}
	var logFiles []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".log") {
			logFiles = append(logFiles, filepath.Join(logDir, f.Name()))
		}
	}
	if len(logFiles) == 0 {
		fmt.Println(cYellow + "log 目錄是空的" + cReset)
		return
	}
	sort.Strings(logFiles)
	latest := logFiles[len(logFiles)-1]

	// Load tail of latest file
	lines := tailFile(latest, tail)
	for _, l := range lines {
		if grep == "" || strings.Contains(l, grep) {
			printLogLine(l)
		}
	}

	if !follow {
		return
	}
	fmt.Println(cDim + "—— 跟隨 log 中,Ctrl+C 結束 ——" + cReset)
	followFile(latest, grep)
}

func tailFile(path string, n int) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func followFile(path, grep string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(0, 2); err != nil { // seek end
		return
	}
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			if grep == "" || strings.Contains(line, grep) {
				printLogLine(line)
			}
		}
		if err != nil {
			time.Sleep(300 * time.Millisecond)
		}
	}
}

func printLogLine(l string) {
	switch {
	case strings.Contains(l, "ERROR") || strings.Contains(l, "fail"):
		fmt.Println(cRed + l + cReset)
	case strings.Contains(l, "warn") || strings.Contains(l, "WARN"):
		fmt.Println(cYellow + l + cReset)
	default:
		fmt.Println(l)
	}
}
