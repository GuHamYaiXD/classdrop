//go:build !windows

package main

// Dev stub: no Mobile Hotspot outside Windows.
func startHotspot() (ssid, pass, errMsg string) { return "", "", "not Windows" }
