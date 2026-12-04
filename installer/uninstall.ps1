[CmdletBinding()]param([Parameter(Mandatory)][string]$InstallDir,[int]$DeleteData=0)
$ErrorActionPreference='Stop'
$installPath=[IO.Path]::GetFullPath($InstallDir).TrimEnd('\')
$enginePath=Join-Path $installPath 'JetFXP-Server.Engine.exe'
$dataPath=Join-Path $env:ProgramData 'JetFXP-Server'
$metadata=Get-Content -LiteralPath (Join-Path $installPath 'installation.json') -Raw | ConvertFrom-Json
if($metadata.product -ne 'JetFXP-Server' -or [IO.Path]::GetFullPath($metadata.dataPath).TrimEnd('\') -ne $dataPath){throw 'Installation identity mismatch; no data removed.'}
$gui=Get-Process -Name 'JetFXP-Server' -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq (Join-Path $installPath 'JetFXP-Server.exe')}
if($gui){throw 'Close the administration window before uninstalling.'}
$service=Get-CimInstance Win32_Service -Filter "Name='JetFXP-Server'"
if($service){
 if($service.PathName -notmatch ('^"'+[regex]::Escape($enginePath)+'"(?:\s|$)')){throw 'Service identity mismatch.'}
 Stop-Service 'JetFXP-Server';(Get-Service 'JetFXP-Server').WaitForStatus('Stopped',[TimeSpan]::FromSeconds(60))
 & "$env:SystemRoot\System32\sc.exe" delete 'JetFXP-Server' | Out-Null;if($LASTEXITCODE -ne 0){throw 'Service deletion failed.'}
}
$engines=Get-Process -Name 'JetFXP-Server.Engine' -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq $enginePath}
if($engines){
 $connection=Get-Content -LiteralPath (Join-Path $dataPath 'connection.json') -Raw | ConvertFrom-Json
 $instance=[guid]::Parse($connection.instanceId).ToString()
 $pipe=[IO.Pipes.NamedPipeClientStream]::new('.',('JetFXP-Server.'+$instance+'.v1'),[IO.Pipes.PipeDirection]::InOut)
 try{
  $pipe.Connect(3000);$request=@{version=1;id=[guid]::NewGuid().ToString();method='Shutdown';payload=@{}} | ConvertTo-Json -Compress
  $bytes=[Text.Encoding]::UTF8.GetBytes($request);$pipe.Write([BitConverter]::GetBytes([int]$bytes.Length),0,4);$pipe.Write($bytes,0,$bytes.Length);$pipe.Flush()
  $reader=[IO.BinaryReader]::new($pipe);$length=$reader.ReadInt32();if($length -lt 1 -or $length -gt 1048576){throw 'Invalid shutdown response.'}
  $response=[Text.Encoding]::UTF8.GetString($reader.ReadBytes($length)) | ConvertFrom-Json;if($response.error){throw $response.error.message}
 }finally{$pipe.Dispose()}
 foreach($engine in $engines){if(-not $engine.WaitForExit(90000)){throw 'Engine shutdown timed out.'}}
}
Get-NetFirewallRule -Name 'JetFXP-Server-Inbound' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
# Only remove our exact startup value in the current/operator loaded hive.
$hives=@('Registry::HKEY_CURRENT_USER',('Registry::HKEY_USERS\'+$metadata.operatorSid)) | Select-Object -Unique
foreach($hive in $hives){$key=$hive+'\Software\Microsoft\Windows\CurrentVersion\Run';$startup=(Get-ItemProperty -LiteralPath $key -Name 'JetFXP-Server' -ErrorAction SilentlyContinue).'JetFXP-Server';if($startup -and $startup.StartsWith('"'+$enginePath+'"',[StringComparison]::OrdinalIgnoreCase)){Remove-ItemProperty -LiteralPath $key -Name 'JetFXP-Server'}}
if($DeleteData -eq 1 -and (Test-Path -LiteralPath $dataPath)){
 # Reject every reparse point without following it, before any deletion occurs.
 $stack=[Collections.Generic.Stack[string]]::new();$stack.Push($dataPath)
 while($stack.Count){$item=Get-Item -LiteralPath $stack.Pop() -Force;if($item.Attributes -band [IO.FileAttributes]::ReparsePoint){throw 'Application data contains a reparse point; remove it manually. No data deleted.'};if($item.PSIsContainer){foreach($child in Get-ChildItem -LiteralPath $item.FullName -Force){$stack.Push($child.FullName)}}}
 Remove-Item -LiteralPath $dataPath -Recurse -Force
}
# Share roots are never enumerated or deleted by uninstall.
