param([string]$Version = '3.1.0-rc1')
$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^[0-9A-Za-z.-]+$') { throw 'Invalid version' }
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') { throw 'Use a Windows amd64 Go toolchain' }
    $root = New-Item -ItemType Directory -Path 'dist' -Force
    $folder = New-Item -ItemType Directory -Path (Join-Path $root.FullName ("EasyWMS-$Version-" + [guid]::NewGuid().ToString('N').Substring(0,8)))
    $stage = $folder.FullName
    foreach ($cmd in 'server','create-admin') {
        $name = if ($cmd -eq 'server') { 'easywms' } else { $cmd }
        & go build -trimpath -buildvcs=false -o (Join-Path $stage "$name.exe") "./cmd/$cmd"
        if ($LASTEXITCODE -ne 0) { throw "Build failed for $name" }
    }
    Copy-Item -LiteralPath 'web' -Destination $stage -Recurse
    Copy-Item -LiteralPath 'docs' -Destination $stage -Recurse
    Copy-Item -LiteralPath 'PILOT.md','.env.production.example' -Destination $stage
    $scripts = New-Item -ItemType Directory -Path (Join-Path $stage 'scripts')
    foreach ($script in 'Load-Env.ps1','Backup.ps1','Restore-Test.ps1','Register-Backup.ps1','Stage-Update.ps1') {
        Copy-Item -LiteralPath (Join-Path 'scripts' $script) -Destination $scripts.FullName
    }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = Join-Path $root.FullName "EasyWMS-$Version-windows-x64.zip"
    if (Test-Path -LiteralPath $zip) { $zip = "$stage.zip" }
    [IO.Compression.ZipFile]::CreateFromDirectory($stage,$zip)
    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
    [IO.File]::WriteAllText($zip+'.sha256',$hash)
    Write-Output $zip
    Write-Output $hash
} finally { Pop-Location }
