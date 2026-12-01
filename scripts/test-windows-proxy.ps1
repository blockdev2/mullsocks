# Real test of the Windows proxy mode: on -> check -> off -> check restored.
# Uses .NET's default proxy (the Windows setting), like most system-proxy apps.
$exe = "$PSScriptRoot\..\mullsocks.exe"
function Show($t) { Write-Host "`n== $t" }
function Reg { Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' | Select-Object ProxyEnable, ProxyServer, AutoConfigURL | Format-List | Out-String }
function ExitIP {
  $wc = New-Object System.Net.WebClient
  $wc.Proxy = [System.Net.WebRequest]::GetSystemWebProxy()
  try { ($wc.DownloadString('https://am.i.mullvad.net/json') | ConvertFrom-Json) | ForEach-Object { "$($_.ip)  $($_.city), $($_.country)  $($_.mullvad_exit_ip_hostname)" } } catch { "request failed: $_" }
}
Show "BEFORE"; Reg; ExitIP
Show "system on --exit de"; & $exe system on --exit de
Start-Sleep 2
Show "WHILE ON"; Reg; ExitIP
& $exe verify system
Show "system off"; & $exe system off
Show "AFTER (must equal BEFORE)"; Reg; ExitIP
