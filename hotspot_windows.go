//go:build windows

package main

import (
	"encoding/json"
	"os/exec"
	"syscall"
)

// Starts Windows Mobile Hotspot via WinRT (through PowerShell — no extra Go deps)
// and returns its SSID + passphrase so we can render a WIFI: join QR.
const psScript = `
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
function Await($t, $rt) { $m = $asTaskGeneric.MakeGenericMethod($rt); $task = $m.Invoke($null, @($t)); $task.Wait(-1) | Out-Null; $task.Result }
[Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] | Out-Null
[Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] | Out-Null
$profile = [Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
if ($null -eq $profile) { Write-Output '{"error":"no internet connection"}'; exit }
$tm = [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($profile)
$cfg = $tm.GetCurrentAccessPointConfiguration()
if ($tm.TetheringOperationalState -ne 1) {
  $r = Await ($tm.StartTetheringAsync()) ([Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult])
  if ($r.Status -ne 0) { Write-Output ('{"error":"start failed ' + $r.Status + '"}'); exit }
}
Write-Output ('{"ssid":"' + $cfg.Ssid + '","pass":"' + $cfg.Passphrase + '"}')
`

func startHotspot() (ssid, pass string, ok bool) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return "", "", false
	}
	var v struct{ Ssid, Pass, Error string }
	// shortcut: SSID/passphrase containing a double quote breaks this JSON; rename the hotspot if so
	if json.Unmarshal(out, &v) != nil || v.Error != "" || v.Ssid == "" {
		return "", "", false
	}
	return v.Ssid, v.Pass, true
}
