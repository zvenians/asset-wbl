#Requires -Version 7.0
[CmdletBinding()]
param([Parameter(Mandatory)][string]$BackupPath, [switch]$AllowRemoteDemo)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'postgres-tools.ps1')
$connection = Get-WblPostgresConnection
if ($env:WBL_APP_ENV -notin @('local', 'preview') -or $connection.Database -notmatch '^wbl_(demo|preview|restore|test)(_|[0-9]|$)') {
    throw 'Restore hanya diizinkan ke database demo bernama wbl_demo, wbl_preview, wbl_restore, atau wbl_test pada environment local/preview.'
}
if (-not $connection.Local -and -not $AllowRemoteDemo) { throw 'Gunakan -AllowRemoteDemo secara eksplisit untuk target demo jarak jauh.' }
$source = [IO.Path]::GetFullPath($BackupPath)
if (-not (Test-Path -LiteralPath $source -PathType Leaf)) { throw 'File backup tidak ditemukan.' }
$file = [IO.File]::OpenRead($source)
try {
    $header = [byte[]]::new(5)
    if ($file.Read($header, 0, 5) -ne 5 -or [Text.Encoding]::ASCII.GetString($header) -ne 'PGDMP') { throw 'Gunakan backup PostgreSQL custom-format yang valid.' }
} finally { $file.Dispose() }
$tables = Invoke-WblPostgres -Tool psql -Connection $connection -Arguments @('-X', '-A', '-t', '-v', 'ON_ERROR_STOP=1', '-c', "SELECT count(*) FROM information_schema.tables WHERE table_schema='public'")
if ($tables.Trim() -ne '0') { throw 'Database tujuan tidak kosong. Restore dibatalkan tanpa menimpa tabel.' }
Invoke-WblPostgres -Tool pg_restore -Connection $connection -Arguments @('--exit-on-error', '--single-transaction', '--no-owner', '--no-privileges', '--dbname', $connection.Database, $source) | Out-Null
Write-Output 'Restore demo selesai. Periksa login, relasi data, dan storage privat sebelum memakai hasilnya.'
