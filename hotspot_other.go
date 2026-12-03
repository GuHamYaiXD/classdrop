//go:build !windows

package main

// Dev stub: no Mobile Hotspot outside Windows.
func startHotspot() (ssid, pass string, ok bool) { return "", "", false }
