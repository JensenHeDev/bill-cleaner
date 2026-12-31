<p align="center">
  <a href="https://github.com/JensenHeDev/bill-cleaner"><img src="https://img.shields.io/github/stars/JensenHeDev/bill-cleaner?style=flat&amp;logo=github&amp;label=Stars&amp;labelColor=243b49&amp;color=b7790e" height="20" alt="GitHub Stars"></a>
  <a href="https://github.com/JensenHeDev/bill-cleaner/commits/main/"><img src="docs/assets/branch.svg" height="20" alt="Commit history on main"></a>
  <a href="docs/development.en.md#build-three-entry-points"><img src="docs/assets/build-info.svg" height="20" alt="Windows x64 build"></a>
  <a href="go.mod"><img src="docs/assets/go.svg" height="20" alt="Go 1.26+"></a>
  <a href="docs/guide.en.md#switch-languages"><img src="docs/assets/languages.svg" height="20" alt="Interface languages: Simplified Chinese and English"></a>
  <a href="LICENSE"><img src="docs/assets/license.svg" height="20" alt="MIT license"></a>
</p>

<p align="center">
  <img src="docs/assets/bc-hero-banner-en.jpg" width="100%" alt="Bill Cleaner · Reconcile WeChat Pay, Alipay and bank statements locally">
</p>

<h1 align="center">Bill Cleaner</h1>

<p align="center">Combine CNY statements, check duplicate charges and refunds, and see what you actually spent.</p>

<p align="center">
  <a href="README.md">简体中文</a> · <strong>English</strong>
</p>

<p align="center"><a href="#quick-start">Quick start</a> · <a href="#try-three-sample-statements">Sample data</a> · <a href="docs/guide.en.md">User guide</a> · <a href="docs/development.en.md">Build guide</a> · <a href="docs/privacy.en.md">Privacy and security</a></p>

## Why does one purchase show up twice?

Pay with a bank card linked to WeChat Pay and the purchase may appear on both statements. Bill Cleaner compares the amount, time, account label and payment channel. When a unique match has enough evidence, the wallet entry counts toward spending. You can still inspect and restore the bank charge. Ambiguous matches stay in the report for review.

- **Combine accounts.** Label each account and import spreadsheets, CSV files, bank records and orders together. Check [supported formats and limits](internal/parser/README.en.md).
- **Reconcile payments.** Trace partial refunds to the original purchase, identify repayments and review internal transfers. Merchant offsets need confirmation. Each fee or discount counts once.
- **Organize your records.** Save rules, notes and tags. Check net spending by date and category. Export XLSX, CSV, JSON, Beancount or Personal Ledger JSON.

## Quick start

If you already have `bill-cleaner.exe`, double-click it. The native Windows app runs without a browser or a local server. It starts in Simplified Chinese. Choose **应用设置 → English → 保存语言** to switch the interface.

To build from source on Windows x64, install Go 1.26+, PowerShell 7 and Node.js 22. Run these commands at the repository root. The script checks the code and runs the tests before producing the executable.

```powershell
pwsh -NoProfile -File scripts/relay-gate.ps1 -Release
.\bill-cleaner.exe
```

1. Drop your statements into the window or select **Choose files…**. Add an **Account label…** if needed. Each batch can contain up to 32 files, 64 MiB and 500,000 transactions.
2. Select **Start cleaning** and check pending items and possible duplicates. Double-click an entry to inspect the evidence, change its category or restore an excluded charge.
3. Open **Categories** for net spending. Select **Export…** for the current date range or the full report. Search and category filters do not narrow the export.

## Try three sample statements

Import these synthetic files together with empty rules and lists. Leave the account labels blank.

[wechat.xlsx](testdata/wechat.xlsx) · [alipay_mixed.csv](testdata/alipay_mixed.csv) · [bank.csv](testdata/bank.csv)

| Imported | Duplicate charges excluded | Pending review | Exported |
|---:|---:|---:|---:|
| 7 | 1 | 4 | 6 |

CNY 190.00 in expenses minus CNY 5.00 in refunds gives **CNY 185.00 in net spending**. Income is CNY 1,234.56, transfers are CNY 200.00 and the net balance is CNY 1,049.56. The four pending items include one excluded bank charge, one refund and two low-confidence entries. [Reproduce the example in the CLI](docs/cli.en.md).

## Where does the data go?

Source files stay unchanged. Windows stores reports and review history under `%LOCALAPPDATA%\BillCleaner\reports`. **Reports, logs, settings and exports can contain personal information in plain text.** Exit the app and back up each `.json` report with its matching `.jsonl` log. Clearing reports keeps originals, exports and settings. See [privacy and security](docs/privacy.en.md).

## Documentation

| Task | Resources |
|---|---|
| Work with statements | [User guide](docs/guide.en.md) · [Glossary and totals](docs/glossary.en.md) |
| Exchange data | [Input formats](internal/parser/README.en.md) · [Five export formats](internal/exporter/README.en.md) |
| Automate and review | [CLI, web interface and local HTTP API](docs/cli.en.md) |
| Contribute | [Build and test](docs/development.en.md) · [Architecture](docs/architecture.en.md) · [Technology choices](docs/ADR-001-tech-stack.en.md) |

[MIT license](LICENSE) · [English sharing image](docs/assets/bc-social-preview-en.png) · [简体中文](README.md)
