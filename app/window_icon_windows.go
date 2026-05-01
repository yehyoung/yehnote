//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// setWindowIcon attaches our generated 16×16 ICO to the WebView2 window so
// the title bar, Alt-Tab thumbnail and taskbar all show the Yehnote "Y"
// instead of the default Windows placeholder.
//
// The icon bytes are produced at runtime by makeYehnoteICO() (see icon.go).
// Since LoadImage from in-memory IconResource is fiddly via syscall, we
// stash a temp .ico file once and pass its path to LoadImageW. The OS
// caches the icon handles internally; the temp file can stick around.
func setWindowIcon(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	tmpDir := os.TempDir()
	icoPath := filepath.Join(tmpDir, "yehnote-tray-icon.ico")
	if _, err := os.Stat(icoPath); err != nil {
		if err := os.WriteFile(icoPath, makeYehnoteICO(), 0o644); err != nil {
			return
		}
	}

	user32 := syscall.NewLazyDLL("user32.dll")
	loadImage := user32.NewProc("LoadImageW")
	sendMessage := user32.NewProc("SendMessageW")

	pathPtr, err := syscall.UTF16PtrFromString(icoPath)
	if err != nil {
		return
	}

	const (
		imageIcon      = uintptr(1)
		lrLoadFromFile = uintptr(0x10)
		wmSetIcon      = uintptr(0x0080)
		iconSmall      = uintptr(0)
		iconBig        = uintptr(1)
	)

	// Small icon (title bar + Alt-Tab small) — 16×16.
	hSmall, _, _ := loadImage.Call(0, uintptr(unsafe.Pointer(pathPtr)),
		imageIcon, 16, 16, lrLoadFromFile)
	if hSmall != 0 {
		sendMessage.Call(hwnd, wmSetIcon, iconSmall, hSmall)
	}

	// Big icon (Alt-Tab large + taskbar) — request 32×32, OS will scale our
	// 16×16 source if needed. Looks acceptable; for crisp 32×32 we'd embed a
	// second image in the ICO directory.
	hBig, _, _ := loadImage.Call(0, uintptr(unsafe.Pointer(pathPtr)),
		imageIcon, 32, 32, lrLoadFromFile)
	if hBig != 0 {
		sendMessage.Call(hwnd, wmSetIcon, iconBig, hBig)
	}
}
