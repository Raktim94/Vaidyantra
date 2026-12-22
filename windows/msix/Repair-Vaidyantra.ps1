<#
.SYNOPSIS  Stops a stuck Vaidyantra (app, server, database) and clears the browser cache. Patient data is kept.
#>
Get-Process Vaidyantra, front-desk, postgres -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep 2
$d = Join-Path $env:LOCALAPPDATA 'Vaidyantra'
foreach ($f in 'webview') { $p = Join-Path $d $f; if (Test-Path $p) { Remove-Item $p -Recurse -Force -ErrorAction SilentlyContinue } }
$pm = Join-Path $d 'pgdata\postmaster.pid'; if (Test-Path $pm) { Remove-Item $pm -Force }
Write-Host 'Repaired. Start Vaidyantra again. If the problem remains, send the files in:' (Join-Path $d 'logs')
