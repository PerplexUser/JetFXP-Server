[CmdletBinding()]
param([switch]$SkipTests,[string]$MakeNsis='makensis.exe')
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot -Parent
Set-Location $root
function Checked([scriptblock]$Command) { & $Command; if($LASTEXITCODE -ne 0){throw "Build command failed ($LASTEXITCODE)."} }
if((dotnet --version) -ne '10.0.404'){throw 'Install .NET SDK 10.0.404 (global.json).'}
if((go version) -notmatch 'go1\.27\.4 '){throw 'Install Go 1.27.4.'}
if((& $MakeNsis -VERSION) -notmatch '3\.13'){throw 'Install NSIS 3.13 with the amd64-unicode target.'}
New-Item -ItemType Directory artifacts -Force | Out-Null
Checked { dotnet restore JetFXP-Server.sln --locked-mode -m:1 }
Checked { dotnet build JetFXP-Server.sln -c Release --no-restore -m:1 }
Push-Location engine
try {
 Checked { go mod verify }
 if(-not $SkipTests){Checked { go test ./... }}
 $env:GOOS='windows';$env:GOARCH='amd64';$env:CGO_ENABLED='0'
 Checked { go build -buildvcs=false -trimpath -ldflags '-s -w' -o ../artifacts/JetFXP-Server.Engine.exe ./cmd/jetfxp-server }
} finally {Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED -ErrorAction SilentlyContinue;Pop-Location}
if(-not $SkipTests){Checked { dotnet test tests/JetFXP.Server.Contracts.Tests -c Release --no-build --no-restore -m:1 }}
Checked { dotnet publish src/JetFXP.Server.Desktop -c Release --no-restore -m:1 -o artifacts/portable }
Checked { python scripts/package.py --nsis $MakeNsis }
Write-Host 'Version 1.0.0 packages created; see the release test report for executed checks and Windows assumptions.'
