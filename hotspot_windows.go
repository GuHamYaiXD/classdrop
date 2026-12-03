//go:build windows

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Starts Windows Mobile Hotspot via WinRT (through PowerShell — no extra Go deps)
// and returns its SSID + passphrase so we can render a WIFI: join QR.
const psScript = `
$ErrorActionPreference = 'Stop'
try {
  Add-Type -AssemblyName System.Runtime.WindowsRuntime
  $asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
  function Await($t, $rt) { $m = $asTaskGeneric.MakeGenericMethod($rt); $task = $m.Invoke($null, @($t)); $task.Wait(-1) | Out-Null; $task.Result }
  [Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] | Out-Null
  [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] | Out-Null
  $netName = ''
  $connProfile = [Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
  if ($null -eq $connProfile) { Write-Output '{"error":"PC has no internet connection"}'; exit }
  $netName = ($connProfile.ProfileName -replace '[\"\\]',' ')
  $tm = [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($connProfile)
  $cfg = $tm.GetCurrentAccessPointConfiguration()
  if ($tm.TetheringOperationalState -ne 1) {
    $r = Await ($tm.StartTetheringAsync()) ([Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult])
    if ($r.Status -ne 0) {
      $msg = $r.AdditionalErrorMessage
      Write-Output ('{"error":"start refused: status ' + $r.Status + ' ' + ($msg -replace '[\"\\]',' ') + '","net":"' + $netName + '"}'); exit
    }
  }
  Write-Output ('{"ssid":"' + $cfg.Ssid + '","pass":"' + $cfg.Passphrase + '"}')
} catch {
  Write-Output ('{"error":"' + ($_.Exception.Message -replace '[\"\\]',' ' -replace "[\r\n]",' ') + '","net":"' + $netName + '"}')
}
`

// startHotspot returns the hotspot credentials, or a human-readable reason it
// failed plus the name of the network the PC is on (when known).
func startHotspot() (ssid, pass, netName, errMsg string) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	logHotspot(out, err)
	if err != nil && len(out) == 0 {
		return "", "", "", "PowerShell failed: " + err.Error()
	}
	// take the last JSON-looking line; PS may emit noise before it
	var jsonLine string
	for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "{") {
			jsonLine = ln
		}
	}
	if jsonLine == "" {
		return "", "", "", "no output (see hotspot.log)"
	}
	var v struct{ Ssid, Pass, Net, Error string }
	// shortcut: SSID/passphrase containing a double quote breaks this JSON; rename the hotspot if so
	if json.Unmarshal([]byte(jsonLine), &v) != nil {
		return "", "", "", "unreadable output (see hotspot.log)"
	}
	if v.Error != "" {
		return "", "", strings.TrimSpace(v.Net), v.Error
	}
	if v.Ssid == "" {
		return "", "", strings.TrimSpace(v.Net), "empty hotspot config"
	}
	return v.Ssid, v.Pass, "", ""
}

// logHotspot writes the raw PowerShell output next to config.json for debugging.
func logHotspot(out []byte, err error) {
	dir, e := os.UserConfigDir()
	if e != nil {
		return
	}
	p := filepath.Join(dir, "ClassDrop")
	os.MkdirAll(p, 0o755)
	body := "exit: <nil>\n"
	if err != nil {
		body = "exit: " + err.Error() + "\n"
	}
	os.WriteFile(filepath.Join(p, "hotspot.log"), append([]byte(body), out...), 0o644)
}
