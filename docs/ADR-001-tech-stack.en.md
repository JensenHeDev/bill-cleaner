# ADR-001 · Technology choices for offline reconciliation

[Home](../README.en.md) · [简体中文](ADR-001-tech-stack.md)

Accepted 2026-12-30. Updated to cover the current native Windows and compatibility entry points.

## Goals

Process CNY statements locally with cent-level precision, explain duplicate and refund links, and reproduce a 100,000-entry workload with synthetic data. Ordinary builds must work without fetching dependencies.

| Option | Strengths | Costs |
|---|---|---|
| Go 1.26+ | Standard CSV, XML, ZIP, JSON, tests and benchmarks. Native single-file distribution. | Maintain GBK mappings, spreadsheet subsets and Win32 bindings. |
| Python | Broad encoding and spreadsheet support and quick prototyping. | Ship the interpreter and packages. Measure memory for large object sets. |
| Node.js | Mature streams, HTTP and browser tooling. | Large integers need extra care across JSON boundaries. Bundle the runtime and spreadsheet libraries offline. |
| Rust | Native delivery and fine control over memory and types. | Maintain an offline dependency set for encodings, tables and serialization. |

## Decisions and consequences

- Use Go's standard library and Win32. `go.mod` specifies Go 1.26. Regular release builds disable CGO. Python's standard library generates maps and synthetic fixtures during development. Node.js runs frontend checks. The optional browser interface embeds [PDF.js](../internal/review/web/pdfjs/LICENSE) and [CMaps](../internal/review/web/pdfjs/cmaps/LICENSE).
- Native windows call the review layer directly. The `desktop` tag excludes web code. A separate `cli` build retains commands and a loopback interface. Native PDF and image import depends on Windows components and a manual check. Legacy XLS support is limited to BIFF8. The parser reads cached results and never executes macros or follows external links.
- Store positive `int64` cents and a separate direction. Assume UTC+8 for unzoned time. Preserve references, source and row numbers. Keep ambiguous matches for review. Sort by time, use indexes and bound the merchant combination search.
- All five outputs are files. Ledger uses stable IDs. No login or remote endpoint is required. Plain-text storage makes backup and inspection straightforward and requires local access controls.

[Architecture](architecture.en.md) · [Verification and benchmarks](development.en.md)
