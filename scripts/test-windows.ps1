[CmdletBinding()]
param([string]$ClientSourceRoot,[switch]$Race)
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot -Parent
Set-Location $root
if($env:OS -ne 'Windows_NT'){throw 'Run on a controlled native Windows 11 x64 NTFS test machine.'}
$evidence=Join-Path $root ('artifacts/windows-'+(Get-Date -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory $evidence -Force | Out-Null
Start-Transcript -Path (Join-Path $evidence 'transcript.txt')
$failed=$false
function Checked([scriptblock]$Command) { & $Command; if($LASTEXITCODE -ne 0){throw "Test failed ($LASTEXITCODE)."} }
try {
 Get-ComputerInfo | Select-Object WindowsProductName,WindowsVersion,OsBuildNumber,CsTotalPhysicalMemory
 git rev-parse HEAD;go version;dotnet --info;python --version
 Checked { dotnet restore JetFXP-Server.sln --locked-mode -m:1 }
 Checked { dotnet test tests/JetFXP.Server.Contracts.Tests -c Release --no-restore -m:1 --logger "trx;LogFileName=contracts.trx" --results-directory $evidence }
 Push-Location engine
 try {
  Checked { go mod verify }
  Checked { go test -count=1 -v ./... }
  if($Race){Checked { go test -race -count=1 ./... }} # Requires a supported Windows C compiler.
  Checked { go build -trimpath -o ../artifacts/JetFXP-Server.Engine.exe ./cmd/jetfxp-server }
 } finally {Pop-Location}
 if($ClientSourceRoot){
  $client=[IO.Path]::GetFullPath($ClientSourceRoot)
  Checked { dotnet restore tests/ClientCompatibility --locked-mode -m:1 "-p:ClientSourceRoot=$client" }
  Checked { dotnet build tests/ClientCompatibility -c Release --no-restore -m:1 "-p:ClientSourceRoot=$client" -o artifacts/compat }
  $env:JETFXP_COMPAT_COMMAND=ConvertTo-Json -Compress -InputObject @('dotnet',(Join-Path $root 'artifacts/compat/ClientCompatibility.dll'))
 }
 Checked { python tests/protocol_integration.py (Join-Path $root 'artifacts/JetFXP-Server.Engine.exe') }
 if(-not $ClientSourceRoot){Write-Warning 'Exact JetFXP adapter tests NOT RUN: supply -ClientSourceRoot.'}
 Write-Warning 'T-01 to T-18 manual/VM gates remain separate. See docs/WINDOWS_ACCEPTANCE.md.'
} catch {$failed=$true;Write-Host $_ -ForegroundColor Red}
finally {Remove-Item Env:JETFXP_COMPAT_COMMAND -ErrorAction SilentlyContinue;Stop-Transcript}
if($failed){exit 1}
