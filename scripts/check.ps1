# Run from any directory. No module/toolchain downloads or VCS lookups.
[CmdletBinding()]
param([switch]$Benchmark)

$ErrorActionPreference = 'Stop'
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:GOVCS = '*:off'
$env:GOTOOLCHAIN = 'local'
$env:CGO_ENABLED = '0'

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $unformatted = @(gofmt -l cmd internal testdata)
    if ($LASTEXITCODE -ne 0 -or $unformatted.Count) {
        throw "gofmt check failed $unformatted"
    }
    if (Get-Command node -ErrorAction SilentlyContinue) {
        foreach ($file in (Get-ChildItem -File -Include *.js,*.mjs -Path internal/review/web/*)) {
            node --check $file.FullName
            if ($LASTEXITCODE -ne 0) { throw 'JavaScript syntax check failed' }
        }
        node --test internal/review/statement-pdf.test.mjs internal/review/i18n.test.mjs
        if ($LASTEXITCODE -ne 0) { throw 'Frontend tests failed' }
    }
    go vet ./... ./testdata
    if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
    go test -count=1 ./...
    if ($LASTEXITCODE -ne 0) { throw 'go test failed' }
    if ($IsWindows -or $env:OS -eq 'Windows_NT') {
        go test -tags desktop -count=1 ./cmd/bill-cleaner ./internal/review
        if ($LASTEXITCODE -ne 0) { throw 'desktop-only test failed' }
        # Verification must not replace the default GUI published by relay-gate.
        [IO.Directory]::CreateDirectory((Join-Path (Get-Location).Path 'build')) | Out-Null
        & (Join-Path $PSScriptRoot 'build-desktop.ps1') -Output 'build/check-desktop.exe'
    } else {
        go build -trimpath ./cmd/bill-cleaner
        if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
    }
    if ($Benchmark) {
        go test '-run=^$' '-bench=.' -benchmem ./...
        if ($LASTEXITCODE -ne 0) { throw 'benchmark failed' }
    }
} finally {
    Pop-Location
}
