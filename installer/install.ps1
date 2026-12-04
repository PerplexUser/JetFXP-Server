# Transactional installer. The engine remains the only configuration writer.
[CmdletBinding()]
param([Parameter(Mandatory)][string]$InstallDir,[Parameter(Mandatory)][string]$Payload,[int]$Service=1,[int]$AutoStart=0,[int]$Firewall=0,[int]$PublicProfile=0,[string]$OperatorSid)
$ErrorActionPreference='Stop'
$installPath=[IO.Path]::GetFullPath($InstallDir).TrimEnd('\')
$dataPath=Join-Path $env:ProgramData 'JetFXP-Server'
$enginePath=Join-Path $installPath 'JetFXP-Server.Engine.exe'
$serviceName='JetFXP-Server'
if(-not $OperatorSid -and (Test-Path -LiteralPath (Join-Path $installPath 'installation.json'))){$OperatorSid=(Get-Content -LiteralPath (Join-Path $installPath 'installation.json') -Raw | ConvertFrom-Json).operatorSid}
if(-not $OperatorSid){$OperatorSid=[Security.Principal.WindowsIdentity]::GetCurrent().User.Value}
$operator=[Security.Principal.SecurityIdentifier]::new($OperatorSid)
$account=$operator.Translate([Security.Principal.NTAccount]).Value
if($account -notlike ($env:COMPUTERNAME+'\*')){throw 'Choose a local Windows operator account.'}
function Invoke-Sc([string[]]$Arguments){& "$env:SystemRoot\System32\sc.exe" @Arguments | Out-Null;if($LASTEXITCODE -ne 0){throw "Service operation failed ($LASTEXITCODE)."}}
function Assert-NoReparse([string]$Path){
 $probe=$Path
 while($probe){if(Test-Path -LiteralPath $probe){$item=Get-Item -LiteralPath $probe -Force;if($item.Attributes -band [IO.FileAttributes]::ReparsePoint){throw 'Installation and application data paths must not contain reparse points.'}};$next=Split-Path $probe -Parent;if($next -eq $probe){break};$probe=$next}
}
function Protect-Folder([string]$Path,[bool]$WithService){
 $acl=[Security.AccessControl.DirectorySecurity]::new();$acl.SetAccessRuleProtection($true,$false)
 $sids=@('S-1-5-18','S-1-5-32-544',$OperatorSid)
 if($WithService){$sids+=([Security.Principal.NTAccount]::new('NT SERVICE\JetFXP-Server')).Translate([Security.Principal.SecurityIdentifier]).Value}
 foreach($sid in $sids){$acl.AddAccessRule([Security.AccessControl.FileSystemAccessRule]::new([Security.Principal.SecurityIdentifier]::new($sid),'FullControl','ContainerInherit,ObjectInherit','None','Allow'))}
 Set-Acl -LiteralPath $Path -AclObject $acl
}
Assert-NoReparse $installPath;Assert-NoReparse $dataPath
$manifest=Get-Content -LiteralPath (Join-Path $Payload 'package-manifest.json') -Raw | ConvertFrom-Json
foreach($file in $manifest.files){if($file -match '[\\/:]' -or $file -in @('.','..') -or -not (Test-Path -LiteralPath (Join-Path $Payload $file) -PathType Leaf)){throw 'Invalid package manifest.'}}
foreach($line in Get-Content -LiteralPath (Join-Path $Payload 'SHA256SUMS.txt')){
 if($line -notmatch '^([0-9a-f]{64})  ([^\\/:]+)$'){throw 'Invalid payload checksum manifest.'}
 if((Get-FileHash -LiteralPath (Join-Path $Payload $Matches[2]) -Algorithm SHA256).Hash -ne $Matches[1]){throw 'Payload checksum mismatch.'}
}
$oldService=Get-CimInstance Win32_Service -Filter "Name='JetFXP-Server'"
$wasRunning=$oldService -and $oldService.State -eq 'Running'
$oldImage=if($oldService){$oldService.PathName}else{$null}
if($oldService -and $oldImage -notmatch ('^"'+[regex]::Escape($enginePath)+'"(?:\s|$)')){throw 'An unrelated service owns the JetFXP-Server name.'}
$gui=Get-Process -Name 'JetFXP-Server' -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq (Join-Path $installPath 'JetFXP-Server.exe')}
if($gui){throw 'Close the JetFXP-Server administration window before installing.'}
$backup=Join-Path $installPath ('.upgrade-'+[guid]::NewGuid().ToString('N'))
$newService=$false;$createdFiles=[Collections.Generic.List[string]]::new();$firewallChanged=$false
$oldDataAcl=if(Test-Path -LiteralPath $dataPath){Get-Acl -LiteralPath $dataPath}else{$null}
$oldRule=Get-NetFirewallRule -Name 'JetFXP-Server-Inbound' -ErrorAction SilentlyContinue
$oldPorts=if($oldRule){@(($oldRule | Get-NetFirewallPortFilter).LocalPort)}else{@()}
$oldProgram=if($oldRule){($oldRule | Get-NetFirewallApplicationFilter).Program}else{$null}
try{
 if($oldService){Stop-Service $serviceName;(Get-Service $serviceName).WaitForStatus('Stopped',[TimeSpan]::FromSeconds(60))}
 $left=Get-Process -Name 'JetFXP-Server.Engine' -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq $enginePath}
 if($left){throw 'Stop the existing portable engine before installing.'}
 New-Item -ItemType Directory -Path $installPath,$backup,$dataPath -Force | Out-Null
 # Back up all overwritten product files, including the old inventory and mode marker.
 $names=@($manifest.files)+@('package-manifest.json','JetFXP-Server.service','installation.json')
 foreach($file in $names){$target=Join-Path $installPath $file;if(Test-Path -LiteralPath $target){Copy-Item -LiteralPath $target -Destination $backup -Force}else{$createdFiles.Add($target)}}
 $configPath=Join-Path $dataPath 'config.json'
 if(Test-Path -LiteralPath $configPath){Copy-Item -LiteralPath $configPath -Destination (Join-Path $dataPath ('config.pre-upgrade-'+[DateTime]::UtcNow.ToString('yyyyMMdd-HHmmss')+'.json'))}
 foreach($file in @($manifest.files)+@('package-manifest.json')){Copy-Item -LiteralPath (Join-Path $Payload $file) -Destination (Join-Path $installPath $file) -Force}
 if($Service -eq 1 -or $oldService){
  $image='"'+$enginePath+'" --data "'+$dataPath+'" --operator-sid '+$OperatorSid
  if(-not $oldService){Invoke-Sc -Arguments @('create',$serviceName,'binPath=',$image,'start=','demand','obj=','NT SERVICE\JetFXP-Server','DisplayName=','JetFXP-Server');$newService=$true}else{Invoke-Sc -Arguments @('config',$serviceName,'binPath=',$image)}
  if($newService){
   Invoke-Sc -Arguments @('sidtype',$serviceName,'unrestricted')
   Invoke-Sc -Arguments @('failure',$serviceName,'reset=','86400','actions=','restart/15000/restart/60000//0')
  }
  if($newService -and $AutoStart -eq 1){Invoke-Sc -Arguments @('config',$serviceName,'start=','delayed-auto')}
  Protect-Folder $dataPath $true
  Set-Content -LiteralPath (Join-Path $installPath 'JetFXP-Server.service') -Value '' -Encoding ASCII
  if($newService -and -not (Test-Path -LiteralPath $configPath)){
   @{autoStart=($AutoStart -eq 1)} | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $dataPath 'installation-startup.json') -Encoding UTF8
  }
 }else{Protect-Folder $dataPath $false}
 @{operatorSid=$OperatorSid;dataPath=$dataPath;product='JetFXP-Server'} | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $installPath 'installation.json') -Encoding UTF8
 if($Firewall -eq 1){
  $ports=@(22)
  if(Test-Path -LiteralPath $configPath){$c=Get-Content -LiteralPath $configPath -Raw | ConvertFrom-Json;$ports=@($c.listeners | Where-Object enabled | ForEach-Object port);if($c.listeners | Where-Object {$_.enabled -and $_.type -ne 'Sftp'}){$ports+=([string]$c.passiveRange.first+'-'+$c.passiveRange.last)}}
  if($ports.Count -eq 0){throw 'No enabled listener ports for firewall configuration.'}
  $profiles=if($PublicProfile -eq 1){@('Private','Public')}else{@('Private')}
  $firewallChanged=$true
  if($oldRule){$oldRule | Remove-NetFirewallRule}
  New-NetFirewallRule -Name 'JetFXP-Server-Inbound' -DisplayName 'JetFXP-Server configured listeners' -Direction Inbound -Action Allow -Protocol TCP -LocalPort $ports -Program $enginePath -Profile $profiles | Out-Null
 }
 if($wasRunning -or $newService){Start-Service $serviceName;(Get-Service $serviceName).WaitForStatus('Running',[TimeSpan]::FromSeconds(30))}
 Remove-Item -LiteralPath $backup -Recurse -Force
}catch{
 $message=$_.Exception.Message
 if($newService){Stop-Service $serviceName -ErrorAction SilentlyContinue;& "$env:SystemRoot\System32\sc.exe" delete $serviceName | Out-Null;Remove-Item -LiteralPath (Join-Path $dataPath 'installation-startup.json') -Force -ErrorAction SilentlyContinue}
 if($oldService){Stop-Service $serviceName -ErrorAction SilentlyContinue}
 foreach($file in $createdFiles){Remove-Item -LiteralPath $file -Force -ErrorAction SilentlyContinue}
 if(Test-Path -LiteralPath $backup){Get-ChildItem -LiteralPath $backup -File | ForEach-Object {Copy-Item -LiteralPath $_.FullName -Destination $installPath -Force}}
 if($oldDataAcl){Set-Acl -LiteralPath $dataPath -AclObject $oldDataAcl}
 if($firewallChanged){Get-NetFirewallRule -Name 'JetFXP-Server-Inbound' -ErrorAction SilentlyContinue | Remove-NetFirewallRule;if($oldRule){New-NetFirewallRule -Name 'JetFXP-Server-Inbound' -DisplayName $oldRule.DisplayName -Direction $oldRule.Direction -Action $oldRule.Action -Enabled $oldRule.Enabled -Protocol TCP -LocalPort $oldPorts -Program $oldProgram -Profile $oldRule.Profile | Out-Null}}
 if($oldService){& "$env:SystemRoot\System32\sc.exe" config $serviceName binPath= $oldImage | Out-Null;if($wasRunning){Start-Service $serviceName -ErrorAction SilentlyContinue}}
 Write-Error $message
 exit 1
}
