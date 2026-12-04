[CmdletBinding()]
param([Parameter(Mandatory)][string]$PackageDirectory)
$ErrorActionPreference='Stop'
$package=[IO.Path]::GetFullPath($PackageDirectory)
$engine=Join-Path $package 'JetFXP-Server.Engine.exe'
foreach($name in @('JetFXP-Server.exe','JetFXP-Server.Engine.exe','LICENSE','README.md','THIRD_PARTY_NOTICES.txt','RELEASE_TEST_REPORT.md','SHA256SUMS.txt')){
 if(-not (Test-Path -LiteralPath (Join-Path $package $name))){throw "Missing package file: $name"}
}
foreach($line in Get-Content -LiteralPath (Join-Path $package 'SHA256SUMS.txt')){
 if($line -notmatch '^([a-f0-9]{64})  (.+)$'){throw 'Invalid checksum manifest.'}
 $expected=$Matches[1];$name=$Matches[2]
 if($name -match '[\\/]' -or $name -in @('.','..')){throw 'Unsafe checksum path.'}
 if((Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $package $name)).Hash -ne $expected){throw "Checksum mismatch: $name"}
}
& $engine --version;if($LASTEXITCODE -ne 0){throw 'Native engine could not start.'}
$temporary=Join-Path $env:TEMP ('JetFXP-smoke-'+[guid]::NewGuid().ToString('N'))
try {
 & $engine --data $temporary --init;if($LASTEXITCODE -ne 0){throw 'Stopped first-run configuration failed.'}
 $config=Get-Content -LiteralPath (Join-Path $temporary 'config.json') -Raw | ConvertFrom-Json
 if($config.autoStart -or $config.setupCompleted -or $config.fxp.enabled -or $config.users.Count -ne 0){throw 'Unsafe defaults.'}
 Write-Host 'PASS package hashes, native engine execution and stopped defaults. GUI/installer not covered.'
} finally {if(Test-Path -LiteralPath $temporary){Remove-Item -LiteralPath $temporary -Recurse -Force}}
