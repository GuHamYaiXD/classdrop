//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// registerAutostart makes ClassDrop launch at Windows login (current user).
// Idempotent; remove with: reg delete HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v ClassDrop /f
func registerAutostart() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
		"/v", "ClassDrop", "/t", "REG_SZ", "/d", `"`+exe+`"`, "/f")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Run()
}
