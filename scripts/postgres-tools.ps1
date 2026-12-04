Set-StrictMode -Version Latest

function Get-WblPostgresConnection {
    if (-not $env:DATABASE_URL) { throw 'Tetapkan DATABASE_URL melalui environment.' }
    try { $uri = [Uri]::new($env:DATABASE_URL) } catch { throw 'DATABASE_URL tidak valid.' }
    if ($uri.Scheme -notin @('postgres', 'postgresql') -or -not $uri.Host -or -not $uri.UserInfo) {
        throw 'DATABASE_URL harus berupa koneksi PostgreSQL dengan pengguna dan database.'
    }
    $identity = $uri.UserInfo.Split(':', 2)
    $database = [Uri]::UnescapeDataString($uri.AbsolutePath.TrimStart('/'))
    if (-not $database) { throw 'Nama database wajib tersedia pada DATABASE_URL.' }
    $local = $uri.Host -in @('localhost', '127.0.0.1', '::1')
    $ssl = if ($local) { 'disable' } else { 'verify-full' }
    foreach ($part in $uri.Query.TrimStart('?').Split('&')) {
        if ($part.StartsWith('sslmode=')) { $ssl = $part.Substring(8) }
    }
    if ($ssl -notin @('disable', 'allow', 'prefer', 'require', 'verify-ca', 'verify-full')) {
        throw 'sslmode tidak dikenali.'
    }
    if (-not $local -and $ssl -in @('disable', 'allow', 'prefer')) {
        throw 'Koneksi backup jarak jauh memerlukan TLS.'
    }
    $connection = [pscustomobject]@{
        Database = $database
        Local = $local
        Environment = @{
            PGHOST = $uri.Host
            PGPORT = if ($uri.Port -gt 0) { [string]$uri.Port } else { '5432' }
            PGUSER = [Uri]::UnescapeDataString($identity[0])
            PGPASSWORD = if ($identity.Length -gt 1) { [Uri]::UnescapeDataString($identity[1]) } else { '' }
            PGDATABASE = $database
            PGSSLMODE = $ssl
            PGCLIENTENCODING = 'UTF8'
            PGCONNECT_TIMEOUT = '15'
        }
    }
    $supported = @{ channel_binding = 'PGCHANNELBINDING'; sslrootcert = 'PGSSLROOTCERT'; sslcert = 'PGSSLCERT'; sslkey = 'PGSSLKEY' }
    foreach ($part in $uri.Query.TrimStart('?').Split('&')) {
        $pair = $part.Split('=', 2)
        if ($pair.Length -eq 2 -and $supported.ContainsKey($pair[0])) {
            $connection.Environment[$supported[$pair[0]]] = [Uri]::UnescapeDataString($pair[1])
        }
    }
    return $connection
}

function Invoke-WblPostgres {
    param(
        [Parameter(Mandatory)][ValidateSet('pg_dump', 'pg_restore', 'psql')][string]$Tool,
        [Parameter(Mandatory)][object]$Connection,
        [Parameter(Mandatory)][string[]]$Arguments
    )
    $binary = if ($env:PG_BIN_DIR) { Join-Path $env:PG_BIN_DIR $Tool } else { $Tool }
    if ($IsWindows -and $env:PG_BIN_DIR) { $binary += '.exe' }
    $start = [Diagnostics.ProcessStartInfo]::new()
    $start.FileName = $binary
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    foreach ($argument in $Arguments) { $start.ArgumentList.Add($argument) }
    foreach ($entry in $Connection.Environment.GetEnumerator()) { $start.Environment[$entry.Key] = $entry.Value }
    $process = [Diagnostics.Process]::new()
    $process.StartInfo = $start
    try {
        if (-not $process.Start()) { throw 'Proses PostgreSQL tidak dapat dimulai.' }
        $stdout = $process.StandardOutput.ReadToEndAsync()
        $stderr = $process.StandardError.ReadToEndAsync()
        $process.WaitForExit()
        $message = $stderr.GetAwaiter().GetResult()
        if ($process.ExitCode -ne 0) {
            $secret = $Connection.Environment.PGPASSWORD
            if ($secret) { $message = $message.Replace($secret, '[redacted]') }
            throw "$Tool gagal: $message"
        }
        return $stdout.GetAwaiter().GetResult()
    } finally { $process.Dispose() }
}
