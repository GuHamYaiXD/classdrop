package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed web/index.html
var indexHTML string

const port = 8137

// notify shows a native notification; the platform UI replaces it.
var notify = func(title, msg string) {}

// App holds all shared state. The HTTP server mutates it; the UI reads it.
type App struct {
	mu         sync.Mutex
	ip         string
	qrToken    string
	qrBitmap   [][]bool // true = black module
	wifiSSID   string
	wifiBitmap [][]bool // "join Wi-Fi" QR; nil when no hotspot
	sessions   map[string]time.Time
	status     string
	recvDir    string
	pcName     string
	onChange   func() // set by the UI; called (unlocked) after state changes
}

func NewApp() *App {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Downloads", "ClassDrop")
	os.MkdirAll(dir, 0o755)
	name, _ := os.Hostname()
	if n := configuredName(); n != "" {
		name = n // teacher-set room name, e.g. "ห้อง ม.6/1"
	}
	a := &App{
		sessions: map[string]time.Time{},
		status:   "Ready",
		recvDir:  dir,
		pcName:   name,
		ip:       localIP(),
		onChange: func() {},
	}
	a.mu.Lock()
	a.rotateQRLocked()
	a.mu.Unlock()
	return a
}

func newToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *App) urlLocked() string {
	return fmt.Sprintf("http://%s:%d/?t=%s", a.ip, port, a.qrToken)
}

func (a *App) rotateQRLocked() {
	a.qrToken = newToken()
	q, err := qrcode.New(a.urlLocked(), qrcode.Medium)
	if err == nil {
		a.qrBitmap = q.Bitmap()
	}
}

func (a *App) setStatus(s string) {
	a.mu.Lock()
	a.status = s
	a.mu.Unlock()
	a.onChange()
}

// Snapshot returns everything the UI needs under one lock.
func (a *App) Snapshot() (bitmap, wifiBitmap [][]bool, urlStr, status, pcName, wifiSSID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.qrBitmap, a.wifiBitmap, a.urlLocked(), a.status, a.pcName, a.wifiSSID
}

// setupHotspot turns on Mobile Hotspot (Windows) and builds the Wi-Fi join QR.
// When the hotspot can't start, the widget shows which network to join instead:
// the teacher-configured name first, then what Windows reports, then generic text.
func (a *App) setupHotspot() {
	ssid, pass, netName, errMsg := startHotspot()
	if errMsg != "" {
		if junkNetName(netName) {
			netName = "" // "Ethernet", "Network 2", … — not a Wi-Fi students can join
		}
		if n := configuredNetwork(); n != "" {
			netName = n
		}
		if netName != "" {
			a.setStatus("Please connect to Wi-Fi: " + netName)
		} else {
			a.setStatus("Connect phone to this PC's network")
		}
		return
	}
	// WIFI: QR format; escape \ ; , : "
	esc := func(s string) string {
		r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
		return r.Replace(s)
	}
	payload := fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;;", esc(ssid), esc(pass))
	q, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		return
	}
	a.mu.Lock()
	a.wifiSSID = ssid
	a.wifiBitmap = q.Bitmap()
	a.mu.Unlock()
	a.setStatus("Ready")
}

// rotateLoop refreshes the QR token periodically so a photographed QR
// goes stale even if nobody scans it (spec: 60–120 s).
func (a *App) rotateLoop() {
	for range time.Tick(90 * time.Second) {
		a.mu.Lock()
		a.rotateQRLocked()
		a.mu.Unlock()
		a.onChange()
	}
}

// cleanupLoop deletes received files older than keepDays (teacher opt-in;
// 0 or unset = never delete).
func (a *App) cleanupLoop() {
	days := configKeepDays()
	if days <= 0 {
		return
	}
	for {
		cutoff := time.Now().AddDate(0, 0, -days)
		entries, _ := os.ReadDir(a.recvDir)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				os.Remove(filepath.Join(a.recvDir, e.Name()))
			}
		}
		time.Sleep(12 * time.Hour)
	}
}

// watchIP re-checks the local IP (hotspot may be turned on after launch).
func (a *App) watchIP() {
	for range time.Tick(5 * time.Second) {
		ip := localIP()
		a.mu.Lock()
		changed := ip != a.ip
		if changed {
			a.ip = ip
			a.rotateQRLocked()
		}
		a.mu.Unlock()
		if changed {
			a.onChange()
		}
	}
}

// junkNetName reports whether a Windows connection-profile name is a generic
// wired label rather than a Wi-Fi name a student could join.
func junkNetName(n string) bool {
	l := strings.ToLower(strings.TrimSpace(n))
	if l == "" || l == "network" || strings.Contains(l, "ethernet") || strings.Contains(l, "local area") {
		return true
	}
	// "Network 2", "network 14", …
	if rest, ok := strings.CutPrefix(l, "network "); ok {
		for _, r := range rest {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	return false
}

// localIP prefers the Windows Mobile Hotspot subnet, then any private IPv4.
func localIP() string {
	best := "127.0.0.1"
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ipn, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipn.IP.To4()
			if ip4 == nil || !ip4.IsPrivate() {
				continue
			}
			if strings.HasPrefix(ip4.String(), "192.168.137.") {
				return ip4.String() // hotspot wins
			}
			if best == "127.0.0.1" {
				best = ip4.String()
			}
		}
	}
	return best
}

// ---- HTTP ----

func (a *App) serve() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.handleRoot)
	mux.HandleFunc("/upload", a.handleUpload)
	mux.HandleFunc("/link", a.handleLink)
	srv := &http.Server{Addr: fmt.Sprintf(":%d", port), Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		a.setStatus("Error: " + err.Error())
	}
}

const expiredHTML = `<!doctype html><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1">
<body style="font-family:system-ui;background:#111;color:#eee;display:grid;place-items:center;height:100dvh;margin:0;text-align:center">
<div><div style="font-size:48px">⌛</div><h2>QR expired</h2><p>Scan the QR code on the computer again.</p></div>`

func (a *App) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	t := r.URL.Query().Get("t")
	a.mu.Lock()
	ok := t != "" && t == a.qrToken
	var sid string
	if ok {
		sid = newToken()
		a.sessions[sid] = time.Now().Add(10 * time.Minute)
		a.rotateQRLocked() // single-use: consume token, show a fresh QR
	}
	a.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if !ok {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, expiredHTML)
		return
	}
	a.onChange()
	page := strings.ReplaceAll(indexHTML, "{{SID}}", sid)
	page = strings.ReplaceAll(page, "{{NAME}}", a.pcName)
	io.WriteString(w, page)
}

func (a *App) checkSession(r *http.Request) bool {
	sid := r.Header.Get("X-Session")
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[sid]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(a.sessions, sid)
		return false
	}
	return true
}

// countingReader reports upload progress against Content-Length.
type countingReader struct {
	r     io.Reader
	n     int64
	total int64
	name  string
	app   *App
	last  int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.total > 0 {
		pct := int(c.n * 100 / c.total)
		if pct != c.last && pct%5 == 0 {
			c.last = pct
			c.app.setStatus(fmt.Sprintf("Receiving %s… %d%%", c.name, pct))
		}
	}
	return n, err
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	if !a.checkSession(r) {
		http.Error(w, "session expired", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<30) // 4 GB cap
	// filename arrives percent-encoded so Thai/unicode names survive HTTP headers
	rawName, _ := url.QueryUnescape(r.Header.Get("X-Filename"))
	name := sanitize(rawName)
	cr := &countingReader{r: r.Body, total: r.ContentLength, name: name, app: a}
	dst := uniquePath(a.recvDir, name)
	f, err := os.Create(dst)
	if err != nil {
		http.Error(w, "cannot create file", http.StatusInternalServerError)
		return
	}
	_, err = io.Copy(f, cr) // streams to disk; constant memory
	f.Close()
	if err != nil {
		os.Remove(dst)
		a.setStatus("Transfer failed")
		http.Error(w, "upload failed", http.StatusBadRequest)
		return
	}
	a.setStatus("Received " + filepath.Base(dst) + " ✓")
	notify("ClassDrop", "Received "+filepath.Base(dst))
	revealFile(dst)
	json.NewEncoder(w).Encode(map[string]string{"saved": filepath.Base(dst)})
}

func (a *App) handleLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	if !a.checkSession(r) {
		http.Error(w, "session expired", http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<10))
	raw := strings.TrimSpace(string(body))
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		http.Error(w, "invalid url", http.StatusBadRequest)
		return
	}
	openURL(u.String())
	a.setStatus("Opened link ✓")
	w.WriteHeader(http.StatusOK)
}

// ---- helpers ----

func sanitize(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	var b strings.Builder
	for _, r := range name {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	s := strings.Trim(b.String(), " .")
	if s == "" || s == "/" {
		s = "file"
	}
	return s
}

func uniquePath(dir, name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	p := filepath.Join(dir, name)
	for i := 1; ; i++ {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
	}
}

func openURL(u string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		exec.Command("open", u).Start()
	}
}

func revealFile(path string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("explorer", "/select,", path).Start()
	case "darwin":
		exec.Command("open", "-R", path).Start()
	}
}

func main() {
	app := NewApp()
	go app.serve()
	go app.watchIP()
	go app.setupHotspot()
	go app.rotateLoop()
	go app.cleanupLoop()
	go registerAutostart()
	RunUI(app)
}
