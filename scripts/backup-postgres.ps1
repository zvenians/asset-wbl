#Requires -Version 7.0
[CmdletBinding()]
param([string]$OutputPath)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'postgres-tools.ps1')
$connection = Get-WblPostgresConnection
if (-not $OutputPath) {
    $base = if ($env:LOCALAPPDATA) { $env:LOCALAPPDATA } else { [IO.Path]::GetTempPath() }
    $OutputPath = Join-Path $base ('WBL/backups/wbl-' + [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ') + '.dump')
}
$target = [IO.Path]::GetFullPath($OutputPath)
$repository = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..')) + [IO.Path]::DirectorySeparatorChar
if ($target.StartsWith($repository, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Simpan backup di luar repository agar data privat tidak ikut di-commit.'
}
if (Test-Path -LiteralPath $target) { throw 'File tujuan sudah ada; gunakan nama backup baru.' }
[IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($target)) | Out-Null
$temporary = $target + '.' + [Guid]::NewGuid().ToString('N') + '.partial'
try {
    Invoke-WblPostgres -Tool pg_dump -Connection $connection -Arguments @('--format=custom', '--no-owner', '--no-privileges', '--file', $temporary) | Out-Null
    if (-not $IsWindows) { [IO.File]::SetUnixFileMode($temporary, [IO.UnixFileMode]::UserRead -bor [IO.UnixFileMode]::UserWrite) }
    [IO.File]::Move($temporary, $target)
    Write-Output "Backup tersimpan: $target"
} finally {
    if (Test-Path -LiteralPath $temporary) { Remove-Item -LiteralPath $temporary }
}
