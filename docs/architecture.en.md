# Architecture and data flow

[Home](../README.en.md) · [简体中文](architecture.md)

## From statements to a report

1. The [entry point](../cmd/bill-cleaner) checks batch size and file count. The [parser](../internal/parser/README.en.md) recognizes tables and text by content. Native PDF and image input goes through Windows recognition and a manual check. The browser uses embedded PDF.js for text layers.
2. The [model](../internal/model) normalizes times, integer cents, directions, sources, labels and fingerprints. Parsing delivers rows synchronously. Callers discard partial results on failure.
3. The [engine](../internal/engine) indexes entries in memory by time, amount and other keys. It handles duplicates, refunds, categories, transfers and merchant candidates while retaining source evidence and review reasons. Model and engine checks validate reports. Streaming input still requires memory for the report and indexes.
4. [Review sessions](../internal/review) share queries and decisions across Win32 and web views. Dates determine summaries and period exports. Search, sort and paging leave totals intact. Merchant groups require a preview and a current revision for confirmation. Failed persistence rolls back the decision.
5. The [exporter](../internal/exporter/README.en.md) writes valid transactions in the supplied order as JSON, CSV, XLSX, Beancount or Personal Ledger JSON. The business layer produces adjustment rows and handles classification and deduplication.

## Entry points and ownership

| Entry point | Interaction and storage |
|---|---|
| Default Windows build | `main_windows.go` creates native controls. Background work posts results to the window thread. The app calls review sessions directly without starting HTTP. |
| Windows `desktop` tag | Same native entry point with web and networking code excluded. The build script checks dependencies and embedded resource markers. |
| CLI `ui` | Serves embedded pages on `127.0.0.1` using the desktop batch directory. One report is active at a time. |
| CLI `clean / inspect / export` | Explicit paths and versioned JSON reports. `clean` uses CLI rules and ignores desktop lists. |
| CLI `serve` | Reviews a standalone file. Before replacing the complete validated report it checks for external replacement or modification. |

Desktop and `ui` publish `<batch>.json` and a matching `.jsonl` log. Opening a batch replays the log. The initial report alone omits later decisions. Standalone `serve` writes directly to its supplied report. Keep these storage models separate. Settings use a temporary file and replacement in the same directory. There is no cross-process write lock.

## Interface language

[internal/i18n](../internal/i18n) handles locale values, native templates, diagnostics and generated statement numbers. The [web catalog](../internal/review/web/i18n.js) loads before application scripts. It translates static markup and templates once. Dynamic views pass values as arguments. Both interfaces use `ui-settings.json`, defaulting to `zh-CN` with `en-US` available. Language has no role in fingerprints, report versions, calculations or export fields.

[Technology choices](ADR-001-tech-stack.en.md) · [Build and test](development.en.md) · [Privacy and security](privacy.en.md)
