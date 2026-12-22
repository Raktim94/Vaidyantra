<#
.SYNOPSIS
  Builds the Vaidyantra Windows MSIX (Go server + static web + PostgreSQL 18 + WebView2 launcher).
.PARAMETER Mode
  Sideload: self-signed test package + Install script. Store: unsigned package for Partner Center upload.
.PARAMETER Version
  4-part version, must increase for every Store upload (the last part should stay 0 for Store).
#>
param(
  [string]$Version = '1.0.0.0',
  [ValidateSet('Sideload', 'Store')][string]$Mode = 'Sideload',
  [string]$Name = 'NodeDR.Vaidyantra',
  [string]$Publisher = 'CN=NodeDR Vaidyantra Test',
  [string]$PublisherDisplayName = 'NodeDR',
  [string]$OutDir = '',
  [string]$PfxPassword = 'vaidyantra-test'
)
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$repo = Resolve-Path (Join-Path $here '..\..')
if (-not $OutDir) { $OutDir = Join-Path $repo 'windows\out' }
$stage = Join-Path $repo 'windows\stage'
$cache = Join-Path $repo 'windows\cache'
New-Item -ItemType Directory -Force $OutDir, $cache | Out-Null
Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force "$stage\server", "$stage\Assets" | Out-Null

# --- pinned PostgreSQL (theseus-rs portable build), verified by SHA-256 -------
$pgVersion = '18.7.0'
$pgSha256 = '64948bd862b2f9c253067d3476e971b8b31291376fb004c5c7d5d016509401f7'
$pgUrl = "https://github.com/theseus-rs/postgresql-binaries/releases/download/$pgVersion/postgresql-$pgVersion-x86_64-pc-windows-msvc.zip"

Write-Host '-- Visual assets' -ForegroundColor Cyan
& (Join-Path $here 'make-assets.ps1') -OutDir "$stage\Assets" -IconPath (Join-Path $here 'Launcher\app.ico')

Write-Host '-- Go server (windows/amd64)' -ForegroundColor Cyan
Push-Location (Join-Path $repo 'api')
$env:CGO_ENABLED = '0'; $env:GOOS = 'windows'; $env:GOARCH = 'amd64'
go build -trimpath -ldflags '-s -w' -o "$stage\server\front-desk.exe" .
if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
Remove-Item Env:GOOS, Env:GOARCH
Pop-Location

Write-Host '-- Web export' -ForegroundColor Cyan
Push-Location (Join-Path $repo 'web')
npm ci --no-audit --no-fund
if ($LASTEXITCODE -ne 0) { throw 'npm ci failed' }
npm run build
if ($LASTEXITCODE -ne 0) { throw 'web build failed' }
Pop-Location
Copy-Item (Join-Path $repo 'web\out') "$stage\server\web" -Recurse

Write-Host "-- PostgreSQL $pgVersion" -ForegroundColor Cyan
$pgZip = Join-Path $cache "postgresql-$pgVersion.zip"
if (-not (Test-Path $pgZip)) { Invoke-WebRequest -Uri $pgUrl -OutFile $pgZip }
$actual = (Get-FileHash $pgZip -Algorithm SHA256).Hash.ToLowerInvariant()
if ($actual -ne $pgSha256) { throw "PostgreSQL archive hash mismatch: $actual" }
$ex = Join-Path $cache 'pg-extract'
Remove-Item -Recurse -Force $ex -ErrorAction SilentlyContinue
Expand-Archive $pgZip $ex
$inner = Get-ChildItem $ex -Directory | Select-Object -First 1
New-Item -ItemType Directory "$stage\postgres" | Out-Null
foreach ($d in 'bin', 'lib', 'share') {
  if (Test-Path (Join-Path $inner.FullName $d)) { Copy-Item (Join-Path $inner.FullName $d) "$stage\postgres\$d" -Recurse }
}
if (-not (Test-Path "$stage\postgres\bin\pg_ctl.exe")) { throw 'pg_ctl.exe missing from the PostgreSQL archive' }
# Drop development-only binaries to keep the package small.
foreach ($x in 'pg_regress.exe', 'pg_test_fsync.exe', 'pg_test_timing.exe', 'ecpg.exe', 'pgbench.exe') { Remove-Item "$stage\postgres\bin\$x" -ErrorAction SilentlyContinue }
Remove-Item -Recurse -Force "$stage\postgres\include", "$stage\postgres\share\doc" -ErrorAction SilentlyContinue
Copy-Item (Join-Path $inner.FullName 'LICENSE*') "$stage\postgres" -ErrorAction SilentlyContinue

# Visual C++ runtime next to postgres.exe (app-local deployment): a clean PC may not have it.
$crt = 'vcruntime140.dll', 'vcruntime140_1.dll', 'msvcp140.dll', 'msvcp140_1.dll', 'msvcp140_2.dll', 'concrt140.dll'
$dirs = @()
$vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
if (Test-Path $vswhere) {
  $vs = & $vswhere -latest -products * -property installationPath
  if ($vs) {
    $dirs += Get-ChildItem (Join-Path $vs 'VC\Redist\MSVC') -Recurse -Directory -Filter 'Microsoft.VC*.CRT' -ErrorAction SilentlyContinue |
      Where-Object { $_.FullName -match '\\x64\\' -and $_.FullName -notmatch 'onecore|debug' } | Sort-Object FullName -Descending | ForEach-Object { $_.FullName }
  }
}
$dirs += (Join-Path $env:SystemRoot 'System32')
foreach ($n in $crt) { foreach ($d in $dirs) { $s = Join-Path $d $n; if (Test-Path $s) { Copy-Item $s "$stage\postgres\bin\$n" -Force; break } } }
foreach ($need in 'vcruntime140.dll', 'msvcp140.dll') { if (-not (Test-Path "$stage\postgres\bin\$need")) { throw "$need not found to bundle" } }

Write-Host '-- Launcher (.NET 8, self-contained)' -ForegroundColor Cyan
dotnet publish (Join-Path $here 'Launcher\Launcher.csproj') -c Release -r win-x64 --self-contained true -p:PublishSingleFile=false -p:DebugType=none -o $stage
if ($LASTEXITCODE -ne 0) { throw 'dotnet publish failed' }

Write-Host '-- Manifest' -ForegroundColor Cyan
$m = Get-Content (Join-Path $here 'AppxManifest.xml') -Raw
$m = $m.Replace('@@NAME@@', $Name).Replace('@@PUBLISHER@@', $Publisher).Replace('@@VERSION@@', $Version).Replace('@@PUBLISHER_DISPLAY@@', $PublisherDisplayName)
[IO.File]::WriteAllText("$stage\AppxManifest.xml", $m, (New-Object Text.UTF8Encoding $false))
Copy-Item (Join-Path $repo 'LICENSE*') $stage -ErrorAction SilentlyContinue

$suffix = if ($Mode -eq 'Store') { 'Store' } else { 'Sideload' }
$msix = Join-Path $OutDir "Vaidyantra-$Version-$suffix.msix"
Remove-Item $msix -ErrorAction SilentlyContinue
$makeappx = (Get-Command makeappx.exe -ErrorAction SilentlyContinue).Source
if (-not $makeappx) { $makeappx = (Get-ChildItem 'C:\Program Files (x86)\Windows Kits\10\bin\*\x64\makeappx.exe' | Sort-Object FullName -Descending | Select-Object -First 1).FullName }
& $makeappx pack /d $stage /p $msix /o
if ($LASTEXITCODE -ne 0) { throw 'makeappx pack failed' }

if ($Mode -eq 'Sideload') {
  Write-Host '-- Self-signed test certificate' -ForegroundColor Cyan
  $cert = New-SelfSignedCertificate -Type Custom -Subject $Publisher -KeyUsage DigitalSignature -FriendlyName 'Vaidyantra test signing' `
    -CertStoreLocation 'Cert:\CurrentUser\My' -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}')
  $pfx = Join-Path $OutDir 'Vaidyantra-test.pfx'
  Export-PfxCertificate -Cert $cert -FilePath $pfx -Password (ConvertTo-SecureString $PfxPassword -AsPlainText -Force) | Out-Null
  Export-Certificate -Cert $cert -FilePath (Join-Path $OutDir 'Vaidyantra-test.cer') | Out-Null
  $signtool = (Get-Command signtool.exe -ErrorAction SilentlyContinue).Source
  if (-not $signtool) { $signtool = (Get-ChildItem 'C:\Program Files (x86)\Windows Kits\10\bin\*\x64\signtool.exe' | Sort-Object FullName -Descending | Select-Object -First 1).FullName }
  & $signtool sign /fd SHA256 /f $pfx /p $PfxPassword $msix
  if ($LASTEXITCODE -ne 0) { throw 'signtool failed' }
  Remove-Item $pfx   # the private key must not ship; the .cer is public
  Copy-Item (Join-Path $here 'Install-Vaidyantra.ps1') $OutDir
  Copy-Item (Join-Path $here 'Repair-Vaidyantra.ps1') $OutDir
}
Get-FileHash (Join-Path $OutDir '*') -Algorithm SHA256 | ForEach-Object { '{0}  {1}' -f $_.Hash.ToLower(), (Split-Path $_.Path -Leaf) } | Set-Content (Join-Path $OutDir 'SHA256SUMS')
Write-Host "Built $msix ($([math]::Round((Get-Item $msix).Length/1MB,1)) MB)" -ForegroundColor Green
