//go:build !windows

package main

import "fmt"

// Dev/test stub: no window, just print the QR URL and status changes.
func RunUI(app *App) {
	_, urlStr, _, name := app.Snapshot()
	fmt.Printf("ClassDrop dev mode — %s\nScan URL: %s\n", name, urlStr)
	app.onChange = func() {
		_, u, status, _ := app.Snapshot()
		fmt.Printf("[status] %-40s  qr: %s\n", status, u)
	}
	select {}
}
