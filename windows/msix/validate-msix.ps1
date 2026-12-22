param([Parameter(Mandatory)][string]$Msix)
$ErrorActionPreference = 'Stop'
$t = Join-Path $env:TEMP ('vx-' + [guid]::NewGuid()); New-Item -ItemType Directory $t | Out-Null
$makeappx = (Get-Command makeappx.exe -ErrorAction SilentlyContinue).Source
if (-not $makeappx) { $makeappx = (Get-ChildItem 'C:\Program Files (x86)\Windows Kits\10\bin\*\x64\makeappx.exe' | Sort-Object FullName -Descending | Select-Object -First 1).FullName }
& $makeappx unpack /p $Msix /d $t /o | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'unpack failed' }
$bad = @()
[xml]$m = Get-Content "$t\AppxManifest.xml"
$ns = New-Object Xml.XmlNamespaceManager $m.NameTable; $ns.AddNamespace('a', 'http://schemas.microsoft.com/appx/manifest/foundation/windows10'); $ns.AddNamespace('u', 'http://schemas.microsoft.com/appx/manifest/uap/windows10')
foreach ($attr in $m.SelectNodes('//@*')) { if ($attr.Value -like 'Assets\*') { if (-not (Test-Path (Join-Path $t $attr.Value)) -and -not (Get-ChildItem (Join-Path $t (Split-Path $attr.Value)) -Filter ((Split-Path $attr.Value -Leaf) -replace '\.png$', '*.png') -ErrorAction SilentlyContinue)) { $bad += "missing asset $($attr.Value)" } } }
if ($m.Package.Identity.Version -notmatch '^\d+\.\d+\.\d+\.\d+$') { $bad += 'version is not 4-part' }
if ($m.OuterXml -match '@@') { $bad += 'unfilled placeholder in manifest' }
foreach ($need in 'Vaidyantra.exe', 'server\front-desk.exe', 'server\web\staff\index.html', 'postgres\bin\pg_ctl.exe', 'postgres\bin\vcruntime140.dll') { if (-not (Test-Path (Join-Path $t $need))) { $bad += "missing $need" } }
$secret = Get-ChildItem $t -Recurse -Force -File | Where-Object { $_.Name -match '^\.env|\.pfx$|\.pem$|db-secret|setup-token' }
if ($secret) { $bad += ('secret-like files: ' + ($secret.Name -join ', ')) }
if ((Get-ChildItem $t -Recurse -File | Select-String -SimpleMatch 'FRONT_DESK_DEMO=1' -List -ErrorAction SilentlyContinue | Where-Object { $_.Path -like '*.cmd' -or $_.Path -like '*.ps1' })) { $bad += 'demo flag found in scripts' }
Remove-Item $t -Recurse -Force
if ($bad) { $bad | ForEach-Object { Write-Host "FAIL: $_" -ForegroundColor Red }; exit 1 }
Write-Host 'validate-msix: OK'
