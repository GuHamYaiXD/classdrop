# ClassDrop — prototype

Send files and links from a phone to the classroom PC by scanning a QR code.
No app install, no login, no server — the PC itself serves everything over local Wi-Fi.

## Run it at school (Windows)

1. Copy `ClassDrop.exe` to the PC (flash drive is fine).
2. Run it. **Windows Firewall will ask — click Allow (private networks).**
3. The app turns on Mobile Hotspot by itself and shows two QR codes:
   **1 · Join Wi-Fi** (phone camera joins the hotspot from the scan), then
   **2 · Scan to send**.
4. Pick files or paste a link on the phone. Files land in `Downloads\ClassDrop`,
   links open in the PC's browser.

If the hotspot can't start (no Wi-Fi adapter, group policy), the window falls
back to a single QR and tells students which network to join. On a LAN-only PC
Windows can't know which Wi-Fi reaches it, so set it yourself in
`%APPDATA%\ClassDrop\config.json`:

```json
{ "network": "NMRSW2" }
```

The widget then shows "Please connect to Wi-Fi: NMRSW2".

## Optional settings (`%APPDATA%\ClassDrop\config.json`)

```json
{
  "name": "ห้อง ม.6/1",
  "network": "NMRSW2",
  "keepDays": 7
}
```

- `name` — display name on the widget instead of the PC hostname
- `network` — Wi-Fi to tell students to join when the hotspot is unavailable
- `keepDays` — delete received files older than this many days (unset = keep forever)

The QR also refreshes itself every 90 seconds, so a photographed QR goes stale. Explorer pops open on each received file.

**Hide from the projector:** hover over the top of the widget and click the tab
to hide it from screen shares and casting (Meet, Zoom, OBS, wireless display) —
it stays visible on the PC's own monitor. Click again to show. Note: a plain
HDMI "Duplicate" output mirrors the GPU directly, so there use tray → Hide QR
instead.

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
