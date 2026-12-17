[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory=$true)][string]$Package,
    [Parameter(Mandatory=$true)][ValidatePattern('^[A-Fa-f0-9]{64}$')][string]$ExpectedSHA256,
    [Parameter(Mandatory=$true)][string]$Destination
)
$ErrorActionPreference = 'Stop'
$zip = (Resolve-Path -LiteralPath $Package).Path
$target = [IO.Path]::GetFullPath($Destination)
if (Test-Path -LiteralPath $target) { throw 'Use a new version directory. The existing installation must remain intact.' }
if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $ExpectedSHA256) { throw 'Package hash mismatch' }
Add-Type -AssemblyName System.IO.Compression.FileSystem
$archive = [IO.Compression.ZipFile]::OpenRead($zip)
try {
    foreach ($name in 'easywms.exe','create-admin.exe','web/index.html','web/app.js','web/js/workspace.js') {
        if (!$archive.GetEntry($name)) { throw "Missing file $name" }
    }
    foreach ($entry in $archive.Entries) {
        $path = [IO.Path]::GetFullPath((Join-Path $target $entry.FullName))
        if (!$path.StartsWith($target.TrimEnd('\')+'\',[StringComparison]::OrdinalIgnoreCase) -or $entry.FullName.Contains(':')) { throw 'Invalid archive path' }
    }
} finally { $archive.Dispose() }
if ($PSCmdlet.ShouldProcess($target,'Stage the verified EasyWMS release in a new directory')) {
    [IO.Compression.ZipFile]::ExtractToDirectory($zip,$target)
    Write-Output "Staged at $target. No service was restarted. Test on a restored database before switching."
}
