[CmdletBinding(SupportsShouldProcess)]param([string]$DataDir="$env:ProgramData\JetFXP-Server",[string]$EnginePath="$env:ProgramFiles\JetFXP-Server\JetFXP-Server.Engine.exe",[switch]$PublicProfile)
$ErrorActionPreference='Stop'
$c=Get-Content -LiteralPath (Join-Path $DataDir 'config.json') -Raw | ConvertFrom-Json
$profiles=if($PublicProfile){@('Private','Public')}else{@('Private')}
$ports=@($c.listeners | Where-Object enabled | ForEach-Object port)
if($c.listeners | Where-Object {$_.enabled -and $_.type -ne 'Sftp'}){$ports+=([string]$c.passiveRange.first+'-'+$c.passiveRange.last)}
if($ports.Count -eq 0){throw 'No enabled listeners.'}
if($PSCmdlet.ShouldProcess(($ports -join ', '),'Replace only JetFXP-Server firewall rules')){
 Get-NetFirewallRule -Name 'JetFXP-Server-*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
 New-NetFirewallRule -Name 'JetFXP-Server-Inbound' -DisplayName 'JetFXP-Server configured listeners' -Direction Inbound -Action Allow -Protocol TCP -LocalPort $ports -Program ([IO.Path]::GetFullPath($EnginePath)) -Profile $profiles | Out-Null
}
