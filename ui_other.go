//go:build !windows

package main

import "fmt"

// Dev/test stub: no window, just print the QR URL and status changes.
func RunUI(app *App) {
	_, _, urlStr, _, name, _ := app.Snapshot()
	fmt.Printf("ClassDrop dev mode — %s\nScan URL: %s\n", name, urlStr)
	app.onChange = func() {
		_, _, u, status, _, ssid := app.Snapshot()
		fmt.Printf("[status] %-40s  wifi: %-20s qr: %s\n", status, ssid, u)
	}
	select {}
}
