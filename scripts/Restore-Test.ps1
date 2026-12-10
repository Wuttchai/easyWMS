param([Parameter(Mandatory=$true)][string]$Archive, [Parameter(Mandatory=$true)][string]$TargetDatabase)
$ErrorActionPreference = 'Stop'
if ($TargetDatabase -notmatch '^easywms_restore_[a-z0-9_]+$') { throw 'Target must be a separate database named easywms_restore_*' }
$archivePath = (Resolve-Path -LiteralPath $Archive).Path
$expected = (Get-Content -LiteralPath ($archivePath + '.sha256') -Raw).Trim()
if ((Get-FileHash -LiteralPath $archivePath -Algorithm SHA256).Hash -ne $expected) { throw 'Backup checksum mismatch' }
# Refuse nonempty targets. Never drop databases or overwrite existing tables.
$count = & psql --no-password --dbname=$TargetDatabase --tuples-only --no-align --set=ON_ERROR_STOP=1 --command="SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_toast%' AND c.relkind IN ('r','p','v','m','S','f');"
if ($LASTEXITCODE -ne 0 -or ($count -join '').Trim() -ne '0') { throw 'Restore target is unavailable or not empty' }
& pg_restore --no-password --dbname=$TargetDatabase --single-transaction --exit-on-error --no-owner --no-privileges $archivePath
if ($LASTEXITCODE -ne 0) { throw 'Restore failed; transaction rolled back' }
& psql --no-password --dbname=$TargetDatabase --set=ON_ERROR_STOP=1 --command='SELECT count(*) AS products FROM products; SELECT count(*) AS movements FROM stock_movements; SELECT count(*) AS balances FROM inventories;'
if ($LASTEXITCODE -ne 0) { throw 'Restored database verification failed' }
Write-Output 'Restore completed in the separate test database. Compare counts and run application acceptance checks before recovery.'
