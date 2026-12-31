# Glossary and totals

[Home](../README.en.md) · [简体中文](glossary.md)

| English | 中文 | Field | Meaning |
|---|---|---|---|
| Imported | 导入笔数 | `input` | Source transactions entering the cleaner. |
| Repeated imports | 同源重导 | `repeated` | Same-source reimports identified by reference. One copy remains. |
| Duplicate charges | 重复扣款 | `duplicates` | Bank charges currently excluded. They can be reviewed and restored. |
| Adjustments | 差额行 | `adjustments` | Extra entries created by nonzero merchant differences. |
| Exported | 有效导出 | `exported` | Valid transactions, including eligible pending entries. |
| Pending | 待复核 | `pending` | Flagged, unconfirmed entries including excluded charges. Multiple reasons count once. |
| Linked refunds | 关联退款 | `matched_refunds` | Refunds linked to an original expense. |
| Net spending | 区间净消费 | `net_expense` | Expenses less all refunds, including unlinked refunds. |
| Net balance | 区间净结余 | `net_balance` | Income less net spending. Transfers are separate. |
| Account label | 账户标签 | `account_label` | Short account name included in the fingerprint. |
| Fingerprint | 交易指纹 | `fingerprint` | Identifies a source transaction across category or note edits. |
| Revision | 版本 | `revision` | Detects report changes before a decision is saved. |
| Settlement difference | 抵消差额 | `pair_delta_cents` | Receipt less total payments. Count it once per group. |

The full export contains `input - repeated - duplicates + adjustments` rows. Pending and valid counts overlap. Date bounds include both days in UTC+8. Refunds and adjustments count on their own dates even when the original payment falls in another period.

CLI summary amounts ending in `_cents` are integer cents. The web `period_summary` uses decimal yuan strings with two places. Directions are `expense`, `income`, `transfer` and `refund`.

Categories are `dining`, `shopping`, `transport`, `housing`, `entertainment`, `medical`, `social` and `other`.

[User guide](guide.en.md) · [Export formats](../internal/exporter/README.en.md)
