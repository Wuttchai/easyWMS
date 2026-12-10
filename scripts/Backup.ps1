param([string]$Directory = (Join-Path (Split-Path $PSScriptRoot -Parent) 'backups'))
$ErrorActionPreference = 'Stop'
# Uses PostgreSQL client PGHOST/PGPORT/PGDATABASE/PGUSER and .pgpass/PGPASSFILE.
# Pass files directly to pg_dump; PowerShell binary redirection can corrupt dumps.
if (!$env:PGDATABASE -or !$env:PGUSER) { throw 'Set PGDATABASE and PGUSER (plus PGHOST/PGPORT and PGPASSFILE as needed)' }
New-Item -ItemType Directory -Path $Directory -Force | Out-Null
$target = Join-Path (Resolve-Path -LiteralPath $Directory).Path ("easywms-{0}-{1}.dump" -f (Get-Date -Format 'yyyyMMdd-HHmmss'), ([guid]::NewGuid().ToString('N')))
& pg_dump --no-password --format=custom --file=$target
if ($LASTEXITCODE -ne 0) { throw "Backup failed; incomplete file may exist: $target" }
& pg_restore --list $target | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Backup archive validation failed' }
$hash = (Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash
[IO.File]::WriteAllText($target + '.sha256', $hash)
Write-Output "Backup created: $target"
