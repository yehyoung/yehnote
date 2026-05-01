//go:build !windows

package main

// On non-Windows we don't ship a tray icon yet — fall back to the interactive
// console menu, which is what the user gets if there's no GUI subsystem.
func runGUI() {
	ctlInteractive()
}

func attachToParentConsole() {}
