# Export formats

[Home](../../README.en.md) · [简体中文](README.md)

All five formats include notes and tags. Standard JSON and Ledger use a `note` string and a `tags` array. CSV and XLSX retain the original 13 columns, followed by `statement`, `card_tail`, `venue`, `merchant_reference`, `platform`, `note` and `tags`. The last four columns are `account_label`, `pair_role`, `pair_peer` and `pair_delta_cents`. The table separator between tags is `、`. XLSX freezes the header and enables filtering. Beancount uses escaped metadata including `bill_note` and `bill_tags`.

`exporter.Write(w, format, txs)` keeps the supplied order and leaves input untouched. The engine selects rows. Existing fingerprints require 64 lowercase hexadecimal characters. Missing ones are normalized on a copy. Ledger rejects duplicate IDs in a batch. Beancount requires a UTC+8 year from 1 to 9999. Discard partial output on writer errors.

| Format | Contents |
|---|---|
| `json` | Array of standard transactions, empty as `[]`. Account, reference, note and tags remain explicit even when empty. |
| `csv` | UTF-8 without BOM, header row and RFC 3339 timestamps including zone and fractional seconds. Standard quoting covers commas, quotes and line breaks. Free text beginning with `=`, `+`, `-` or `@` after whitespace gets a leading apostrophe for spreadsheet safety. Use JSON to preserve exact text. |
| `xlsx` | Same columns as CSV. Splits sheets at capacity. References, merchants and descriptions use text cells to keep leading zeros and prevent formula interpretation. Integers longer than 15 digits use text to avoid rounding. |
| `ledger` | Local Personal Ledger JSON with `transaction_id`, `time`, `kind`, `category`, `amount_cents`, `currency` (CNY), `merchant`, `description` and `source`. Includes account, references, venue, platform, card digits, line and confidence. Omits `statement`. No HTTP delivery. |
| `beancount` | UTC+8 dates, account openings, `transaction_id` metadata and two opposite CNY postings. Quotes and backslashes are escaped and control characters become spaces. |

Amounts use positive integer cents. Read `kind` for direction and support 64-bit integers. Ledger IDs are stable on repeat exports and category edits. Consumers can use `transaction_id` for idempotent imports.

Beancount maps sources to `Assets:WeChat`, `Assets:Alipay` or `Assets:Bank`, combining accounts from the same source. Expenses debit and refunds credit `Expenses:<category>`. Income credits `Income:<category>`. Ordinary transfers use `Assets:Transfers` as a clearing account. Check the destination and actual direction separately.

## Account labels and merchant offsets

`account_label` is separate from `account` and `card_tail`. A nonempty label affects the fingerprint, so keep it consistent over time. The merchant order number is `merchant_reference`. Check merchant ownership clues in the payee and description. Beancount uses metadata prefixed with `bill_`. JSON and Ledger omit empty optional pair fields and zero differences. Tables leave unpaired differences blank and use 0 for equal confirmed pairs.

| `pair_role` | Amount and direction | `pair_peer` points to |
|---|---|---|
| `payment` | Each original payment or outgoing withdrawal becomes a transfer at its full amount | Receipt fingerprint |
| `receipt` | Original amount received becomes a transfer | First payment fingerprint |
| `benefit` | Positive difference becomes income | Receipt fingerprint |
| `fee` | Absolute negative difference becomes an expense | Receipt fingerprint |

Group payments and the adjustment by receipt fingerprint. **Do not add up `pair_delta_cents` across rows.** Each member carries the same signed receipt minus total payments. Compute totals from `kind` and `amount_cents`. For payments of 1,950 and 2,950 cents against a 5,000-cent receipt, the three transfer amounts sum to 9,900 cents and the one income entry adds 100 cents. Equal amounts add no adjustment.

The adjustment uses the receipt date and account, category `other` and a distinct reproducible fingerprint. Filtering by date can leave the other side outside the export. Full row count equals `input - repeated - duplicates + adjustments`. Income includes `benefit_cents` and expenses include `fee_cents`. Net balance equals income minus expenses plus refunds. Undo the group and re-export to remove adjustment and pair metadata.

Beancount records decreases for payments and increases for receipts against `Assets:Transfers`. The adjustment balances that clearing account against `Income:MerchantBenefit` or `Expenses:MerchantFee` without changing the actual account twice.

[CLI examples](../../docs/cli.en.md) · [Glossary](../../docs/glossary.en.md)
