param([Parameter(Mandatory=$true)][string]$Path)
$ErrorActionPreference = 'Stop'
foreach ($line in Get-Content -LiteralPath $Path) {
    $value = $line.Trim()
    if (!$value -or $value.StartsWith('#')) { continue }
    if ($value -notmatch '^([A-Za-z_][A-Za-z0-9_]*)=(.*)$') { throw 'Invalid environment file entry' }
    [Environment]::SetEnvironmentVariable($Matches[1], $Matches[2], 'Process')
}
