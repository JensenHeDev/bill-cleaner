# Development, builds and tests

[Home](../README.en.md) · [简体中文](development.md)

## Prerequisites

Use Go 1.26+, PowerShell 7 and Node.js 22 on Windows x64. See [go.mod](../go.mod) for the minimum Go version. Standard builds use the Go standard library and checked-in assets. No npm install is needed. The native EXE runs without development tools. Scan import uses Windows PowerShell, the system PDF decoder and OCR components. Run all commands at the repository root.

## Verify the code

```powershell
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:GOVCS = '*:off'
$env:GOTOOLCHAIN = 'local'
pwsh -NoProfile -File scripts/check.ps1
go test -tags cli -count=1 ./...
go test -tags desktop -count=1 ./...
go vet ./...
```

[check.ps1](../scripts/check.ps1) checks gofmt, static analysis, the Go suite, selected Windows slim-build tests and the slim build. With Node.js present it checks script syntax and runs PDF, OCR and language tests. The release gate requires Node.js. Build `cli` and `desktop` separately. Other operating systems use the command-line entry point and skip Windows-specific steps.

## Build three entry points

- **Default Windows GUI** starts in [main_windows.go](../cmd/bill-cleaner/main_windows.go). [relay-gate.ps1](../scripts/relay-gate.ps1) uses `go build -ldflags "-H=windowsgui"`. Close older copies first. `-Release` moves the previous root executable into `build/` and replaces `bill-cleaner.exe`. `-VerifyRelease` rebuilds the staging binary and checks GUI subsystem 2 and matching SHA-256 hashes. Default builds carry Go version-control metadata. Rebuild after a commit or change in working-tree state before comparing hashes.
- **Slim Windows GUI** uses [build-desktop.ps1](../scripts/build-desktop.ps1) with the `desktop` tag, VCS stamping disabled and debug data stripped. It checks for the absence of `net`, `net/http` and web resource markers. Use a separate output path to keep the default build.
- **CLI** uses the `cli` tag for local import, standalone review and offline conversions. The [full example](cli.en.md) covers three samples and all five exports.

```powershell
pwsh -NoProfile -File scripts/relay-gate.ps1 -Release
pwsh -NoProfile -File scripts/relay-gate.ps1 -VerifyRelease
```

```powershell
New-Item -ItemType Directory -Force -Path build | Out-Null
pwsh -NoProfile -File scripts/build-desktop.ps1 -Output build/check-desktop.exe
go build -tags cli -trimpath -o build/bill-cleaner-cli.exe ./cmd/bill-cleaner
```

## Benchmarks and system recognition

The first line enables the Windows image recognition test. Omit it for regular benchmarks. Tests use synthetic data and temporary directories.

```powershell
$env:BILL_CLEANER_TEST_OCR = '1'
pwsh -NoProfile -File scripts/check.ps1 -Benchmark
```

`BenchmarkNative100K` reads a synthetic 100,000-row CSV from disk, cleans it, synchronizes the report, builds indexes and queries the initial view. `BenchmarkDesktop100K/import` measures the compatible import path. `BenchmarkMerchant100K` checks individual differences and `BenchmarkMerchantGroups100K` measures bounded group searches. The benchmarks exclude window painting. B/op is cumulative allocation per operation. Measure resident memory separately.

## Regenerate fixtures

Only run these when updating the synthetic samples or GBK mapping. They use the Python 3.12 standard library and rewrite the corresponding files. Review the diff before committing. Never add real statements, credentials or local reports.

```powershell
python testdata/generate.py
python internal/parser/generate_gbk.py
```

When adding interface text, check both catalogs, format arguments, long English labels and preservation of user values. Use isolated `LOCALAPPDATA` and synthetic data for restart, fallback, review and export tests.

[Architecture](architecture.en.md) · [Technology choices](ADR-001-tech-stack.en.md) · [Privacy and security](privacy.en.md)
