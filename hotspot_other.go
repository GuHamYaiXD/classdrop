//go:build !windows

package main

// Dev stubs: no Mobile Hotspot or config outside Windows.
func startHotspot() (ssid, pass, netName, errMsg string) { return "", "", "", "not Windows" }

func configuredNetwork() string { return "" }
