# Offline, single-file Windows release. Do not overwrite a running copy or a backup.
[CmdletBinding()]
param([string]$Output = 'bill-cleaner.exe')
$ErrorActionPreference = 'Stop'
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:GOVCS = '*:off'
$env:GOTOOLCHAIN = 'local'
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $target = [IO.Path]::GetFullPath($Output, (Get-Location).Path)
    $stage = Join-Path (Split-Path -Parent $target) ('.desktop-' + [guid]::NewGuid().ToString('N') + '.exe')
    $dependencies = @(go list -tags desktop -deps ./cmd/bill-cleaner)
    if ($LASTEXITCODE -ne 0 -or $dependencies -contains 'net/http' -or $dependencies -contains 'net') {
        throw 'Desktop release must build without the network stack'
    }
    go build -tags desktop -trimpath -buildvcs=false -ldflags '-H=windowsgui -s -w' -o $stage ./cmd/bill-cleaner
    if ($LASTEXITCODE -ne 0) { throw 'Windows desktop build failed' }
    $bytes = [IO.File]::ReadAllBytes($stage)
    $pe = [BitConverter]::ToInt32($bytes, 0x3c)
    if ([BitConverter]::ToUInt16($bytes, $pe + 24 + 68) -ne 2) { throw 'Expected Windows GUI subsystem' }
    $data = [Text.Encoding]::ASCII.GetString($bytes)
    foreach ($marker in @('web/home.html','WebView2Loader.dll','pdf.worker.min.mjs','/api/history/clear','url.dll,FileProtocolHandler')) {
        if ($data.Contains($marker)) { throw "Unexpected web component $marker" }
    }
    try {
        [IO.File]::Move($stage, $target, $true)
    } catch [System.IO.IOException], [System.UnauthorizedAccessException] {
        if (!(Test-Path -LiteralPath $target -PathType Leaf)) { throw }
        # A running Windows executable can be renamed but cannot be overwritten.
        $backupDir = Join-Path (Get-Location).Path 'tmp'
        [IO.Directory]::CreateDirectory($backupDir) | Out-Null
        $backup = Join-Path $backupDir ('previous-desktop-' + [guid]::NewGuid().ToString('N') + '.exe')
        [IO.File]::Move($target, $backup)
        try { [IO.File]::Move($stage, $target) }
        catch { [IO.File]::Move($backup, $target); throw }
        Write-Output ('Previous running build preserved in tmp/' + [IO.Path]::GetFileName($backup))
    }
    Write-Output ("Windows GUI build verified, {0:N0} bytes" -f $bytes.Length)
} finally {
    if ($stage -and (Test-Path -LiteralPath $stage -PathType Leaf)) { Remove-Item -LiteralPath $stage }
    Pop-Location
}
