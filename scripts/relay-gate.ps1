# Local release gate for the default Windows GUI and its embedded review UI.
[CmdletBinding()]
param([switch]$Release, [switch]$VerifyRelease)

$ErrorActionPreference = 'Stop'
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:GOTOOLCHAIN = 'local'
$env:GOVCS = '*:off'
$env:CGO_ENABLED = '0'

function Assert-WindowsGui([string]$Path) {
    $file = [System.IO.BinaryReader]::new([System.IO.File]::OpenRead($Path))
    try {
        if ($file.ReadUInt16() -ne 0x5a4d) { throw 'Missing DOS header' }
        $file.BaseStream.Position = 60
        $offset = $file.ReadUInt32()
        $file.BaseStream.Position = $offset
        if ($file.ReadUInt32() -ne 0x4550) { throw 'Missing PE header' }
        $file.BaseStream.Position = $offset + 24 + 68
        if ($file.ReadUInt16() -ne 2) { throw 'Expected Windows GUI subsystem' }
    } finally { $file.Dispose() }
}

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $fmt = @(gofmt -l .)
    if ($LASTEXITCODE -or $fmt.Count) { $fmt; throw 'gofmt failed' }
    Write-Output 'gofmt clean'
    go vet ./...
    if ($LASTEXITCODE) { throw 'go vet failed' }
    go test -count=1 ./...
    if ($LASTEXITCODE) { throw 'go test failed' }
    foreach ($file in (Get-ChildItem -Path internal/review/web/* -File -Include *.js,*.mjs)) {
        node --check $file.FullName
        if ($LASTEXITCODE) { throw 'frontend script syntax error' }
    }
    node --test internal/review/statement-pdf.test.mjs internal/review/i18n.test.mjs
    if ($LASTEXITCODE) { throw 'frontend tests failed' }

    $stage = 'build/relay-gui.exe'
    go build -ldflags "-H=windowsgui" -o $stage ./cmd/bill-cleaner
    if ($LASTEXITCODE) { throw 'staging build failed' }
    Assert-WindowsGui $stage
    if ($Release) {
        # Avoid Go replacing the user's .exe~ fallback when a previous build is open.
        $previous = $null
        if (Test-Path -LiteralPath 'bill-cleaner.exe') {
            $previous = 'build/before-release-' + [guid]::NewGuid().ToString('N') + '.exe'
            [IO.File]::Move((Join-Path $PWD 'bill-cleaner.exe'), (Join-Path $PWD $previous))
        }
        try {
            go build -ldflags "-H=windowsgui" -o bill-cleaner.exe ./cmd/bill-cleaner
            if ($LASTEXITCODE) { throw 'release build failed' }
            Assert-WindowsGui 'bill-cleaner.exe'
            if ((Get-FileHash $stage).Hash -ne (Get-FileHash 'bill-cleaner.exe').Hash) { throw 'staged and published hashes differ' }
        } catch {
            if ($previous) { [IO.File]::Move((Join-Path $PWD $previous), (Join-Path $PWD 'bill-cleaner.exe'), $true) }
            throw
        }
    }
    if ($Release -or $VerifyRelease) {
        Assert-WindowsGui 'bill-cleaner.exe'
        $hash = (Get-FileHash -LiteralPath 'bill-cleaner.exe').Hash
        if ($hash -ne (Get-FileHash $stage).Hash) { throw 'Published GUI differs from current source' }
        Write-Output "Windows GUI subsystem 2, SHA-256 $hash"
    }
} finally { Pop-Location }
