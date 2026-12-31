# CLI and local HTTP API

[Home](../README.en.md) · [简体中文](cli.md)

## Build and run the sample

The default Windows entry point opens a native window. Use PowerShell at the repository root to build the separate CLI. Run `.\bill-cleaner-cli.exe ui` for the browser import page or add `-no-open` to print its local address without opening it.

```powershell
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:GOVCS = '*:off'
$env:GOTOOLCHAIN = 'local'
go build -tags cli -trimpath -o bill-cleaner-cli.exe ./cmd/bill-cleaner
New-Item -ItemType Directory -Force -Path tmp | Out-Null
.\bill-cleaner-cli.exe clean -out tmp/report.json testdata/wechat.xlsx testdata/alipay_mixed.csv testdata/bank.csv
.\bill-cleaner-cli.exe inspect tmp/report.json
.\bill-cleaner-cli.exe inspect -pending tmp/report.json
.\bill-cleaner-cli.exe export -format json -out tmp/rows.json tmp/report.json
.\bill-cleaner-cli.exe export -format csv -out tmp/rows.csv tmp/report.json
.\bill-cleaner-cli.exe export -format xlsx -out tmp/rows.xlsx tmp/report.json
.\bill-cleaner-cli.exe export -format beancount -out tmp/rows.bean tmp/report.json
.\bill-cleaner-cli.exe export -format ledger -out tmp/ledger.json tmp/report.json
```

The three statements contain seven transactions. One WeChat Pay purchase matches a bank charge, leaving six exported rows. Expenses are CNY 190.00, refunds 5.00 and net spending 185.00. Income is 1,234.56 and transfers are 200.00. Four items need review, including the excluded charge, one refund and two low-confidence entries.

Place flags before paths. `-o` is short for `-out`. Run `--help` for usage. The example directory `tmp/` is ignored by Git. Reports and exports can contain statement text.

| Command | Behavior |
|---|---|
| `ui [-no-open]` | Starts the local import page with batch history. |
| `clean -out REPORT [-rules RULES] FILE...` | Detects formats by content and writes a version 1 JSON report with transactions, links, reasons and review state. Use an import page for PDFs or images. |
| `inspect [-pending] REPORT` | Validates the report and prints a JSON summary. Pending output lists fingerprints, sources, lines, categories, confidence, reasons and exclusions without transaction text. |
| `serve [-port 0] REPORT` | Serves one validated report on IPv4 loopback. Saves confirmed edits directly to that file. |
| `export -out FILE [-format FORMAT] REPORT` | Revalidates the report and exports valid entries as `json` (default), `csv`, `xlsx`, `beancount` or `ledger`. A transaction array lacks review state. See [export formats](../internal/exporter/README.en.md). |

`clean` and `export` also print integer-cent summaries. `exported = input - repeated - duplicates + adjustments`. Treat omitted adjustments as zero. Pending counts include unconfirmed flags, even on excluded bank charges. A suggestion, low confidence or a refund flag alone does not prevent export.

Create the output directory first. The writer synchronizes and closes a temporary file in the same directory before replacing its target. Inputs, rule files and the active report are protected from output collisions. Failures return a nonzero exit code. Validation checks versions, fields, order, original fingerprints, links, reasons, refund totals and overflow. It cannot authenticate the data source.

## Custom classification rules

Use the [sample rules](../testdata/rules.json) with the CLI example above.

```powershell
.\bill-cleaner-cli.exe clean -rules testdata/rules.json -out tmp/custom.json testdata/alipay.csv testdata/bank.csv
```

## Review a CLI report

Keep a copy if you need to compare the report before and after edits.

```powershell
.\bill-cleaner-cli.exe serve tmp/report.json
```

Open the exact `http://127.0.0.1:port/` address printed in the terminal. The OS picks a free port unless you specify one, for example `serve -port 8765 tmp/report.json`. Closing the tab leaves the server running. Press Ctrl+C in the terminal to stop it.

1. **Filter the report.** Dates use UTC+8 and include both ends. The 1, 3 and 6 month shortcuts count back from the latest valid date, clamping to month end. Leave either end open if needed. Pending views include duplicates, low confidence and refunds. All details includes confirmed and high-confidence entries. Selecting a category opens all its valid entries by descending amount. Category counts cover expenses and refunds. Large expenses start at CNY 500 with alternatives of 300, 1,000 and 3,000. Pages contain up to 25 items. Progress counts a transaction once even with several reasons.
2. **Check details.** Inspect the original confidence, export status and linked accounts, references, descriptions, times and amounts. Save before switching entries. Saving alone retains pending status. Confirmation also removes the entry from the queue. A direction edit uses `review_kind` and preserves original links, confidence, reasons and fingerprint. An excluded charge cannot change direction.
3. **Apply to a merchant.** Review the count and old and new values. The action matches the exact nonempty merchant, previous category and direction across the full report, excluding confirmed and excluded rows. Check whether the merchant is actually a payment processor. Desktop history appends one record per batch. Standalone `serve` validates and replaces the full report. Failed saves roll back the batch.
4. **Export** the current dates or all valid rows, including unconfirmed ones. Only date bounds affect the scope. Repeated Ledger exports keep stable IDs and stay local.

See [transfers, offsets and lists](guide.en.md#transfers-in-the-web-interface).

## Local API

Report routes below use `/api/` in `serve` and `/review/{id}/api/` in `ui`. Application routes for settings, rules, transfer lists, history and imports stay at the root. Use `Content-Type: application/json` for JSON and `X-Bill-Cleaner: local` for local settings and application-level POST requests in `ui`.

### Application routes

- `GET /api/ui-settings` returns a version and language, for example `{"version":1,"language":"zh-CN"}`. `POST /api/ui-settings` accepts `{"language":"en-US"}` or `{"language":"zh-CN"}` and returns 204. A missing file defaults to Chinese. Malformed JSON returns 500 on the settings read while the interface still starts in Chinese.
- In `ui`, `POST /api/import` accepts multipart data. Place an optional `account_label` immediately before each `files` part. `GET /api/history` lists batches and `POST /api/open/{id}` opens one.
- `GET` and `POST /api/audit-rules` read and replace the rule array. `GET` and `POST /api/transfer-lists` use string fields `self` and `contacts`. Both require the local header.

### Read a report

- `GET /api/reviews` and `GET /api/export/{format}` accept optional `from` and `to`, for example `?from=2024-02-01&to=2024-02-29`. Empty, repeated, invalid or reversed dates return 400. Omit both for the whole report. Matching runs before date filtering. Refunds affect spending on their own date, which can produce negative daily net spending.
- `input`, `exported` and `date_bounds` cover the full batch. `period_summary` uses decimal yuan strings with two places. `valid_count` counts valid rows. `categories` sorts by descending net spending and counts expenses and refunds. `net_balance = income - net_expense`. Review progress and reason counts include excluded charges in the period. List filters leave these totals unchanged.
- Use `view=pending` (default), `all_valid`, `large`, `offsettable`, `nearby` or `duplicates`. Pending accepts `reason=duplicate|low_confidence|refund`. Large expenses use an inclusive `min_amount` in yuan with up to two decimals, default 500.
- Filter with `category`, `kind=expense|income|transfer|refund` and `q`. Search covers payees, descriptions, accounts, labels, notes, tags, file identifiers, venues and references. Sort by `time_desc`, `amount_desc` or `amount_asc`, with newer entries first for equal amounts. Try `?view=large&min_amount=300&category=shopping&sort=amount_desc`.
- `matched_count` and `total_amount` cover all matching pages. Amounts are positive, including refunds and excluded rows shown in pending. Use `period_summary.net_expense` for net spending. `GET /api/reviews/detail/{fingerprint}` supplies full details and related entries.
- For a three-day comparison, set the previous and following day as bounds and use `view=nearby&sort=closest&anchor=FINGERPRINT`. Excluded charges are visible. Return to the original list to restore filters and page.
- `view=offsettable` also accepts `reason=offsettable`. The `offset` object describes the peer, amount, time, source and evidence. `counts.offsettable` counts suggestions within the date bounds before list filters. It does not add pending items.

### Save decisions

- `POST /api/reviews/batch` takes `revision`, either an `ids` array or `same_merchant_as`, and a `category` or `kind` for classification changes. `confirm: true` confirms selected pending entries. Explicit IDs may edit confirmed entries without losing confirmation. Only one explicit ID may carry `annotation` with `note` and `tags`. The result includes `updated`. The older single pending-item route is `POST /api/reviews`.
- For an ordinary offset send both IDs with `kind=transfer`, or only the income ID with `kind=refund` and the expense category. `POST /api/reviews/duplicate` takes `revision`, `fingerprint` and a Boolean `keep`. `POST /api/reviews/rerun` takes `revision` and returns matched, updated and locked counts.
- `GET /api/reviews/suggestions` returns up to 12 suggestions. `POST /api/reviews/contacts` previews a `names` string with optional `page`. Set `exact: true` for full names. Omission uses substring matching. Apply with the same conditions plus `apply: true`, `revision` and `expected` equal to the preview's eligible `matched_count`. A changed count or revision returns 409.
- `GET` and `POST /api/merchant-aliases` use a `merchants` string and the local header. An empty string clears the list. Saving invalidates previous previews. Confirmed groups can record the matched condition.
- `POST /api/reviews/settlements?from=2026-01-01&to=2026-01-31` accepts optional dates. Send `{}` for saved conditions or `{"draft":"合成经营甲店|商户提现|M001","page":1}` for a read-only preview. The response has `groups`, `page`, `pages`, `count` and `limited`. Each page holds up to 25 groups. `conflict` includes overlap across pages.
- `POST /api/reviews/merchant` takes the selected saved-condition `decision` with `confirm: true`. Keep `revision`, `expense_ids`, `income_id`, signed `delta_cents` and the date bounds. A single `offset.type=merchant_difference` uses `expense_id`. Undo with the current revision, original IDs, difference and `undo: true`. Success returns 204. Stale or repeated decisions return 409.

Reload after stale submissions. Restart the service if another program replaces the file. File checks do not lock between processes. Only use loopback on a trusted machine. See [privacy and security](privacy.en.md).
