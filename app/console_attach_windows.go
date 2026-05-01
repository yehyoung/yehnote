//go:build windows

package main

// attachToParentConsole — currently a no-op. With `-H windowsgui`, when the
// binary is launched from a terminal (cmd / PowerShell), Go's runtime still
// inherits the parent's stdio handles, so writes via fmt.Println reach the
// terminal pipe correctly. Calling AttachConsole here turned out to confuse
// PowerShell's pipe redirection (output disappeared), so we leave it alone.
func attachToParentConsole() {}
