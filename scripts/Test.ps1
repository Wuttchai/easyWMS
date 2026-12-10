param([switch]$Integration)
$ErrorActionPreference = 'Stop'
if ($Integration -and !$env:TEST_DATABASE_DSN) { throw 'Set TEST_DATABASE_DSN to a disposable PostgreSQL test database. Integration tests must not be skipped.' }
$env:GOCACHE = Join-Path $env:TEMP 'easywms-go-cache'
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    & go test ./... -count=1 -v
    if ($LASTEXITCODE -ne 0) { throw 'Go tests failed' }
    & go vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'Go vet failed' }
    if (Get-Command node -ErrorAction SilentlyContinue) {
        foreach ($file in Get-ChildItem -LiteralPath web/js -Filter '*.js') {
            & node --check $file.FullName
            if ($LASTEXITCODE -ne 0) { throw "JavaScript syntax check failed: $($file.Name)" }
        }
        foreach ($test in Get-ChildItem -LiteralPath tests -Filter '*.test.cjs') {
            & node $test.FullName
            if ($LASTEXITCODE -ne 0) { throw "UI tests failed: $($test.Name)" }
        }
    }
} finally { Pop-Location }
