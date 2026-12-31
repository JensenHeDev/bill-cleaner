# Statement parsing

[Home](../../README.en.md) · [简体中文](README.md)

## Supported inputs

Bill Cleaner examines content before validating fields. Ordinary tables need a transaction date or time and an amount or separate debit and credit columns. A direction column overrides the sign. Otherwise, negative means expense and positive means income. Only CNY is supported and assumed if unspecified. A failed file stops the batch.

| Entry point | Input | Scope |
|---|---|---|
| Desktop and CLI | Excel and compatible WPS exports | XLSX, XML sheets from XLSM, Excel 97–2003 XLS (BIFF8), Excel 2003 XML and ODS. Files named .xls may also contain HTML or delimited text. |
| Desktop and CLI | CSV, TSV, TXT, pipe-delimited text | Comma, tab, semicolon or pipe. UTF-8, GBK and BOM-marked UTF-16. |
| Desktop and CLI | HTML, DOCX | Tables with headers. Paragraphs and pictures do not become transactions. |
| Desktop and CLI | JSON, JSONL, NDJSON | Objects, arrays, consecutive objects or arrays under fields such as data, transactions and records. Use amount in yuan or amount_cents in integer cents. Reimporting JSON or CSV creates a new report without the original decisions. |
| Desktop and CLI | OFX, QFX, QIF | Posted bank and card entries with local or UTC+8 time. QIF supports Bank, Cash and CCard, with year-first dates or month/day/four-digit year. |
| Desktop and CLI | Unencrypted ZIP | Up to 32 statements including workbooks and subdirectories. Extract nested or encrypted archives first. Select images and PDFs separately. |
| Native Windows | PDF | Windows renders each page for local OCR, including text PDFs. Up to 500 pages. Unlock encrypted files first. Check or explicitly skip each page. |
| Native Windows | PNG, JPEG, BMP, TIFF, GIF and other images | Depends on installed decoders. Verify date, direction, amount and merchant and add missing transactions. |

For scans, the native app invokes Windows PowerShell without a console and uses system PDF and OCR components. File contents travel over standard input. The preview and recognized text are not saved separately. Check proposed dates, amounts and directions, fill in payees and enter rows manually if needed. Native PDF import has no password prompt. Prefer original tables when references, card digits or merchant details matter.

The compatible web import page uses bundled PDF.js for text layers. Images and scanned pages require local recognition or manual entry and confirmation. CLI `clean` does not directly import PDF or image files.

### Agricultural Bank of China credit card statements

The web import page accepts supported text PDFs with cover pages, repeated or missing headers and wrapped merchant names. You can also copy the rows to TXT or keep the same fields in CSV or XLSX. This synthetic example uses the original Chinese layout.

```text
250228 250301 0007网上消费 合成商店（测试
）
9.60/CNY-9.60/CNY
```

The two dates are transaction and posting dates. Only in this layout, YYMMDD uses a 20YY year. The example records one CNY 9.60 expense at midnight UTC+8 on 2025-02-28. Both dates must be valid. The final signed posted amount determines direction. The two CNY amounts must agree in absolute value and count once. Check incomplete or inconsistent rows. Native PDF and image imports require visual confirmation.

### Generic table

Save the following as a text file. The headers mean date, description, expense and income.

```text
日期;摘要;支出;收入
2026-01-02;午餐;12.34;
2026-01-03;报销;;68.00
```

## Input contract

| Source | Tested synthetic inputs | Handling |
|---|---|---|
| WeChat Pay | UTF-8 BOM CSV, XLSX | Skips introductory and total lines. Reads type, status, reference and original reference. |
| Alipay | GBK CSV with and without an erroneous UTF-8 BOM | Detects header notes and categories and preserves quoted commas. |
| Meituan, Taobao, JD and other orders | CSV, XLSX | Reads order, payment or creation time and title, product or merchant. Prefers actual payment. Positive order amounts default to expenses. Canceled, closed or refunded snapshots are skipped. Separate refunds remain. Generic bank source is used without a wallet indication. |
| Generic bank | UTF-8 CSV, XLSX | Signed amount or debit and credit columns, custom names and split date/time. |

Amounts are positive signed 64-bit integer cents with `expense`, `income`, `transfer` or `refund` as direction. Currency symbols, thousands separators and up to two decimals are accepted. Zero, overflow and rounding are rejected. Missing zones use UTC+8. Default category is `other`. Confidence ranges from 0 to 100.

Fingerprints use the source, original direction, reference, UTC instant, cents and any account label. Missing references add account, merchant, description and original reference. Bank card digits can also participate. Line numbers and subsequent categories do not. A fallback account beginning with `来源文件：` uses the filename stem and is excluded from the fingerprint. Check filenames for private information. Venue, summary, description and remarks are combined without duplicates. Reimport originals to recover fields absent from old batches.

## Parser interface and limits

- `ParseFile(path, emit)` and `ParseUpload(name, reader, emit)` share detection. `ParseUploadWithLabel` accepts a file label. Callbacks are synchronous and can stop processing with an error. Use `errors.Is` for callback errors. Discard partial results on failure.
- `WeChatParser{}`, `AlipayParser{}` and `GenericBankCSVParser{}` expose `Parse(reader, emit)`. A bank mapping can use `parser.GenericBankCSVParser{Columns: parser.Columns{Date: "入账日", Amount: "本次金额"}}.ParseFile(path, emit)`. Custom debit and credit columns are also supported.
- The first 32 KiB help locate headers and delimiters. Quoted fields can span lines. GBK fallback does not guarantee mixed encodings or four-byte GB18030 extensions. Only one debit or credit column may be nonzero. Recognized failed and unfinished states are skipped. A refunded status on the purchase does not generate a second refund.
- XLSX reads `xl/worksheets/*.xml` by row with sparse columns, inline and shared strings. Shared strings stay in memory. Excel 1900 and 1904 serial dates are supported with fractional days rounded to seconds. Formulas only supply cached values. Missing caches fail. Macros and external links do not run.
- Limits include 2,048 archive members, 128 MiB per decompressed member, 256 MiB total, one million shared strings, 1,048,576 rows per sheet, 1,024 columns per row and 128 KiB of text per cell. ODS, DOCX and ZIP contents share decompression budgets. Convert encrypted sheets, BIFF5, XLSB and native ET files to CSV or XLSX first.

[Generate synthetic samples and the GBK mapping](../../docs/development.en.md)
