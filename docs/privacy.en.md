# Privacy and security

[Home](../README.en.md) · [简体中文](privacy.md)

## What stays on the device

Bill Cleaner processes statements offline without registration. The native Windows window opens no listening port. Originals stay unchanged. Imports do not keep a separate uploaded copy. Native scanning passes file contents to local system components through standard input. Previews and recognition text are not saved separately. Confirmed transactions go into the report.

**The app does not encrypt local files.** Reports, logs and exports can contain payees, account identifiers, references, card digits, descriptions, filenames, notes and tags. These may survive deletion of the source file. Restrict folder access to your account. Check shared drives and sync settings before saving.

| Location or file | Contents |
|---|---|
| `%LOCALAPPDATA%\BillCleaner\reports` | Shared Windows directory. Other platforms use `BillCleaner/reports` under the OS user configuration directory. |
| Matching `.json` and `.jsonl` | Initial batch and later decisions, including manual changes and potentially matched merchant conditions. |
| `audit-rules.json`, `transfer-lists.json`, `merchant-aliases.json` | Classification rules, self and contact names, merchant conditions. |
| `ui-settings.json` | Version and interface language. |
| Paths you choose | CLI reports, exports and browser downloads need separate care. |

## Back up, restore and delete

- Exit the app and stop local services. Copy each report with its matching log and keep their names. Copy settings if you need rules and language preferences. Before restoring, back up the existing directory to protect more recent decisions.
- Reopen the batch in the app to export the final result. Standalone `serve` rewrites its input report. Use a separate CLI report to avoid bypassing a batch log. Avoid concurrent writers.
- Clearing reports requires confirmation and permanently removes local batches and their review logs. Originals, exports, settings and backups elsewhere remain. Check these copies before handing over a device.

## Web access and exchange files

`ui` and `serve` bind only to `127.0.0.1`, validate request host and origin and serve bundled scripts, styles and PDF assets. Loopback has no user login. Other processes on the same machine may reach the port. Use a trusted device and keep ports local. Select **Exit** in `ui` or press Ctrl+C in the terminal. Closing a browser tab leaves the server running.

CSV prefixes potential spreadsheet formulas in free text with an apostrophe. XLSX uses text cells. Use JSON when exact original text matters. Check amounts, directions, scan results and merchant suggestions against originals. Report checks can detect inconsistencies but cannot authenticate a source.

When reporting problems, share reproducible synthetic examples, versions, steps and redacted errors. Keep private statements, settings, logs and personal details in screenshots out of public issues.

[User guide](guide.en.md) · [CLI and API](cli.en.md) · [Export formats](../internal/exporter/README.en.md)
