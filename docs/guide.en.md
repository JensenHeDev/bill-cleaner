# From import to review

[Home](../README.en.md) · [简体中文](guide.md)

## First run

Copy `bill-cleaner.exe` to a Windows x64 computer and double-click it. The Win32 window has no console, browser, WebView2 or listening port. Exit older copies before opening a report. [Build from source](development.en.md) if you only have the repository.

1. Drag in files or select **Choose files…**. Double-click a file to remove it. A batch can mix formats up to 32 files, 64 MiB and 500,000 transactions. Check each PDF or image against the original. Select **Start cleaning**.
2. The native list opens on all valid entries. Pick a view, dates, direction, category or search term, then **Filter**. Double-click or press Enter for details. Ctrl and Shift select multiple rows for batch edits.
3. **Categories** summarizes spending for the date range. **Export…** offers the current dates or the full report. Other filters and search terms do not restrict exports.
4. **Reports** releases the active report and returns home. Choose a batch and **Open report** to resume. Clearing reports rechecks the batch list and asks for confirmation. It permanently removes the local reports and their review logs. It keeps original files, exports, lists, rules and settings.
5. Esc returns from a subpage and discards unsaved edits. Let writes finish before closing the main window.

Under `%LOCALAPPDATA%\BillCleaner\reports`, the initial `.json` and matching `.jsonl` log form a pair. Back them up together after exiting. Export from the open review window to include saved decisions. Reading the initial report alone misses later edits. Only one process should edit a batch at a time.

Try the [three synthetic statements](../README.en.md#try-three-sample-statements) first.

## Switch languages

The default is Simplified Chinese. Select **应用设置 → English → 保存语言** on the native home screen. To switch back, select **App settings → 简体中文 → Save language**. In the web interface, use **App settings** on the top bar. Save your work first. Reloading discards unsaved edits and selected files. A failed save keeps the dialog open for another attempt.

Both interfaces read `ui-settings.json` in the report directory when they start or reload. The setting only changes interface text. Payees, account labels, notes, filenames, stored reports, export fields and CLI flags keep their original values.

## Review and organize

- **Rules** supports up to 128 ordered entries. Match the exact payee or a substring of the payee, description or either field. Optionally restrict the original direction. Change the category, direction or both. A rule saved from a detail view takes first place, replaces an identical condition and defaults to the imported direction. Save the transaction edit separately.
- New desktop imports apply local rules. A rerun starts from imported values and uses the first matching rule, then exact self or contact names for remaining expenses and income. Unmatched entries return to their imported values. Manual edits, confirmations, locks and exclusions are protected. A rule can resolve low confidence. Original duplicate and refund links stay in place for review.
- The report folder holds `audit-rules.json`, `transfer-lists.json` and `merchant-aliases.json`. CLI `clean -rules` uses its own classification schema and does not load desktop lists.
- Add a private note of up to 1,000 characters and up to 16 tags of 32 characters each. Saved notes and tags are searchable and exported in every format. Reports and exports contain plain text. Reimport originals to recover fields missing from old reports.
- Check the last four card digits and the statement number in details. Compare nearby amounts across the previous, current and next calendar day in UTC+8. The comparison leaves out the anchor and prioritizes amount difference, a different channel and time proximity. An original expense can show its three most recent related entries. Include reviewed duplicates to restore or re-exclude a bank charge. Bank fingerprints can now include card digits when a reference is present. Check IDs before combining exports across versions.

## Multiple accounts and merchant offsets

### Label accounts

Select a file and choose **Account label…** or enter a label next to the file on the web import page. Labels are searchable and appear in all five exports. Original account details, card digits, filenames and references remain available.

The first nonempty value wins.

1. A manual label of up to 32 characters applies to the entire file, including ZIP members.
2. A row may supply `账户标签`, `账号标签` or `account_label`.
3. One pair of square brackets in the filename supplies a fallback, as in `WeChat[Main].csv`. ZIP entries take precedence over the archive name. Folder names, bare dates and card digits do not create labels.

Keep the same label across months. Labels affect fingerprints, reimports and refund links. Bank and wallet labels must match for automatic duplicate exclusion. If one is blank and the other is set, both entries stay. Merchant offsets can span accounts, so check ownership on both sides. Older unlabeled reports still open.

### Confirm a merchant group

1. In **Transfers**, open the merchant list. Enter one full name per line, such as `合成经营甲店`. To constrain receipts, use `合成经营甲店|商户提现|M001`. The payout keyword and an identifier in the merchant number, recipient or a separate note marker must match. Keep one condition per name. Names allow up to 64 characters, identifiers 2–64, and the list 256 entries. Merchant IDs differ from merchant order references.
2. You can prepare a draft from a payout in native transaction details. A payment processor name or generic “withdrawal” text alone does not establish ownership. Preview matches for the applied dates and save the list. Clear and save to disable it. Missing files mean an empty list. Saving, importing and rerunning only suggest candidates.
3. To change one entry, mark it as an internal transfer in details. To account for a fee or discount, use **Offsets** or **Merchant offsets…**. The list counts transactions and the panel counts groups. The group search uses the applied dates.
4. Check times, accounts, amounts, parties and evidence. A merchant withdrawal matches one bank receipt. A payment to your own merchant can combine one to four payments into one receipt. Each payment must precede the receipt by 0–72 hours inclusive. Unrelated rows can fall between them. Conflicting merchant IDs, salaries, ordinary transfers and refunds rule out a group.
5. Compare overlapping groups, then check the confirmation box. Selecting another group clears it. Canceling leaves the report unchanged. An outdated revision, repeated submission or occupied transaction rejects the whole group. Confirmed members are locked. Undo from any member under **All details** to restore the original directions and review states. Editing the list does not undo previous decisions.

Each receipt considers the 16 most recent relevant payments and up to 32 groups. A search checks at most 400,000 combinations and returns up to 2,000 groups. If the limit is reached, narrow the dates while retaining both sides.

### Understand the difference

Subtract total payments from the receipt in integer cents. A positive candidate is capped at both 5% of payments and CNY 20. A negative candidate estimates fees of 0.38%–0.60%, with boundaries rounded to cents. Check your settlement details. One-cent differences use the ordinary near-amount rule. Equal withdrawals can also be confirmed.

| Paid (CNY) | Received (CNY) | After confirmation |
|---|---:|---|
| 19.50 + 29.50 | 50.00 | 1.00 discount income |
| 100.00 | 99.50 | 0.50 fee expense |
| 50.00 | 50.00 | No adjustment |

Principal amounts stay on separate transfer rows. A nonzero difference adds one Other entry on the receipt date. This preserves the group's net balance. It adds to valid and exported rows without increasing imported or pending counts. A date filter may include only one side. See [export details](../internal/exporter/README.en.md).

## Transfers in the web interface

- Net spending is expenses minus refunds. Net balance is income minus net spending. Transfers are separate. Each entry counts on its actual date, so a later receipt does not change an earlier period.
- Only valid income and expenses participate. The first preference is an equal amount or a gap of at most one cent within 14 × 24 hours. Next come merchant differences and then the same nonempty counterparty in both directions without a time or amount limit. Generic processor names are ignored for the latter. The closest time wins within a rule. Candidates may overlap.
- Check the other side in details. Convert both entries to transfers or convert only income to a refund using the expense category. Batch selection affects checked rows only and retains their categories. Paging or filtering clears selection. Manual refunds do not rewrite original links.
- Choose self and contact names from suggestions, paste a column or enter individual names. Exact matching is the default. You can extend a preview to substrings in payees or descriptions. Check the total, existing transfers, eligible and reviewed counts. Explicit application covers all preview pages, including eligible reviewed entries. Automatic reruns protect manual locks. Clear and save both lists to remove them.

## Cleaning rules

- Reimporting the same source fingerprint with a reference keeps one entry. Without a reference, collisions retain all rows and assign distinct occurrence IDs to later entries for review.
- Bank and wallet expenses must match to the cent within five minutes inclusive. Channel hints narrow the search. A unique match on both sides with a clear channel or exact merchant name keeps the wallet row and records `duplicate_of` on the bank charge. Ambiguous evidence keeps both.
- Refund clues take precedence. Card and credit repayments, ordinary withdrawals, bank transfers and investment movements can become internal transfers at confidence 100. Merchant payouts keep their original direction for review. Fingerprint validation uses the original direction.
- Refunds use a same-source original reference. Only a missing reference permits a fallback to a unique same-merchant expense within 90 days. Merged bank references lead to the wallet purchase. Cumulative linked refunds cannot exceed the original. Unmatched and excess refunds stay unlinked. Every refund is exported and flagged. `matched_refunds` counts links. `refunded_cents` on the original is informational and never deducted again.
- Classification uses payee and description. Built-in rules distinguish services on Meituan, Taobao and JD, such as grocery shopping versus food delivery. Clear salary or interest clues increase confidence. Generic payment channels alone warrant review. Earlier reports keep their classifications. Reimport to run new import rules.
- The [CLI rule array](cli.en.md#custom-classification-rules) tries case-insensitive nonempty keywords in order before built-ins. Confidence is an integer from 1 to 100. Unmatched refunds can inherit the original classification. Unknown entries default to `other` at 30. Non-excluded entries below 70 require review. Reclassification preserves the Ledger `transaction_id`.

[Input formats](../internal/parser/README.en.md) · [Glossary](glossary.en.md) · [Privacy and security](privacy.en.md)
