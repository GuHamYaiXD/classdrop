# ClassDrop — prototype

Send files and links from a phone to the classroom PC by scanning a QR code.
No app install, no login, no server — the PC itself serves everything over local Wi-Fi.

## Run it at school (Windows)

1. Copy `ClassDrop.exe` to the PC (flash drive is fine).
2. Turn on **Settings → Network & internet → Mobile hotspot** (or make sure the
   phone and PC are on the same Wi-Fi network).
3. Run `ClassDrop.exe`. **Windows Firewall will ask — click Allow (private networks).**
4. A window shows a QR code. Scan it with the phone camera.
5. Pick files or paste a link on the phone. Files land in `Downloads\ClassDrop`,
   links open in the PC's browser. Explorer pops open on each received file.

If the phone is on the PC's mobile hotspot, the URL is `http://192.168.137.1:8137`.
The app re-detects its IP every 5 s, so it is fine to turn the hotspot on after launching.

## Security model (prototype)

- QR token is **single use**: the first phone that opens it gets a 10-minute
  session, and the window immediately shows a fresh QR for the next person.
- Filenames are sanitized (no path traversal); uploads capped at 4 GB;
  only `http`/`https` links are opened; nothing received is ever executed.

## Build (any OS with Go ≥1.22)

```
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui -s -w" -o ClassDrop.exe .
```

`go build .` alone gives a dev build for the current OS (no window; prints the
scan URL and status to the terminal).

## Known prototype limits

- QR window is a plain window, not yet the always-on-bottom desktop widget;
  no system tray, no auto-start, no toast notifications, no DPI scaling.
- QR only rotates when consumed, not on a 60–120 s timer yet.
- Plain HTTP on the local network (WPA2 encrypts the radio link).
- Hotspot must be enabled by hand (`ms-settings:network-mobilehotspot`).
