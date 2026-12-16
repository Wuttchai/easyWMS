[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory=$true)][string]$Directory,
    [string]$TaskName = 'EasyWMS-Daily-Backup',
    [ValidatePattern('^([01][0-9]|2[0-3]):[0-5][0-9]$')][string]$At = '02:00'
)
$ErrorActionPreference = 'Stop'
# Run under the current Windows service account. PG* must be persistent for this account.
foreach ($name in 'PGHOST','PGPORT','PGUSER','PGDATABASE','PGPASSFILE') {
    $value = [Environment]::GetEnvironmentVariable($name,'User')
    if (!$value) { $value = [Environment]::GetEnvironmentVariable($name,'Machine') }
    if (!$value -or $value -ne [Environment]::GetEnvironmentVariable($name)) {
        throw "Set persistent $name for the backup account, then start a new session"
    }
}
if (!(Test-Path -LiteralPath $env:PGPASSFILE -PathType Leaf)) { throw 'PGPASSFILE is missing' }
if ($env:PGPASSWORD) { throw 'Use PGPASSFILE instead of PGPASSWORD' }
$target = [IO.Path]::GetFullPath($Directory)
if ($target.StartsWith('\\') -or $target.Contains('"')) { throw 'Use a local backup path' }
$script = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot 'Backup.ps1')).Path
$account = [Security.Principal.WindowsIdentity]::GetCurrent().Name
$action = New-ScheduledTaskAction -Execute (Join-Path $PSHOME 'powershell.exe') -Argument ('-NoProfile -NonInteractive -File "{0}" -Directory "{1}"' -f $script,$target.TrimEnd('\'))
$trigger = New-ScheduledTaskTrigger -Daily -At $At
$principal = New-ScheduledTaskPrincipal -UserId $account -LogonType S4U -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -MultipleInstances IgnoreNew -RestartCount 2 -RestartInterval (New-TimeSpan -Minutes 15)
if ($PSCmdlet.ShouldProcess($TaskName,"Test backup and register a daily local task for $account at $At")) {
    if (Get-ScheduledTask -TaskName $TaskName -ErrorAction SilentlyContinue) { throw 'Task exists, choose another task name' }
    & $script -Directory $target
    Register-ScheduledTask -TaskName $TaskName -Trigger $trigger -Action $action -Settings $settings -Principal $principal
}
