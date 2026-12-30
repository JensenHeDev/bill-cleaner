# Bill Cleaner

A fast, local-first personal bill parser, deduplicator, and normalizer written in Go.

## Features (Planned & In Progress)

- **Multi-Source Parsing**: WeChat Pay, Alipay, and mainstream bank statement exports (auto-detecting UTF-8/GBK encodings and skipping summary headers).
- **Cross-Channel Deduplication**: Detects duplicate entries between third-party wallets and linked bank/credit cards, internal transfers, and refund pairs.
- **Rule-Based Categorization**: Maps merchants and descriptions into clean, standardized categories (including `dining`, `shopping`, `transport`, `housing`, `entertainment`, `medical`, `social`, `other`).
- **Local Review UI**: Embedded lightweight web UI for reviewing only low-confidence, duplicate, or uncategorized rows.
- **Flexible Export**: Standard JSON / CSV, Beancount, and idempotent export compatible with Personal Ledger (`personal-wealth`).

## Privacy & Security

All parsing, deduplication, and review happen 100% locally. No financial data is ever uploaded to external servers.

## Development

```powershell
go test ./...
go vet ./...
go build ./cmd/bill-cleaner
```

## License

[MIT](LICENSE)
