//go:build windows

package main

import "syscall"

func init() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	_, _, _ = kernel32.NewProc("SetConsoleOutputCP").Call(65001) // CP_UTF8
	_, _, _ = kernel32.NewProc("SetConsoleCP").Call(65001)
}
