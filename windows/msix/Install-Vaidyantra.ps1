<#
.SYNOPSIS  Installs the sideload (test-signed) Vaidyantra MSIX. Run from an elevated PowerShell.
           Microsoft Store installs do not need this script.
#>
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$msix = Get-ChildItem $here -Filter 'Vaidyantra-*-Sideload.msix' | Sort-Object Name -Descending | Select-Object -First 1
$cer = Join-Path $here 'Vaidyantra-test.cer'
if (-not $msix) { throw 'No Vaidyantra-*-Sideload.msix next to this script.' }
if (-not (Test-Path $cer)) { throw 'Vaidyantra-test.cer is missing.' }
$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { throw 'Run this script as Administrator (it trusts the test certificate once).' }
Import-Certificate -FilePath $cer -CertStoreLocation 'Cert:\LocalMachine\TrustedPeople' | Out-Null
Add-AppxPackage -Path $msix.FullName
Write-Host 'Installed. Start "Vaidyantra" from the Start menu.'
Write-Host 'Uninstall: Settings > Apps, or  Get-AppxPackage *Vaidyantra* | Remove-AppxPackage'
