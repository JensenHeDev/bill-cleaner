# 术语与统计口径

[中文首页](../README.md) · [English](glossary.en.md)

| 中文 | English | 字段 | 口径 |
|---|---|---|---|
| 导入笔数 | Imported | `input` | 解析后进入清洗的源流水数。 |
| 同源重导 | Repeated imports | `repeated` | 有凭据的同源重复导入，只保留一笔。 |
| 重复扣款 | Duplicate charges | `duplicates` | 当前排除的银行扣款，仍可复核和恢复。 |
| 差额行 | Adjustments | `adjustments` | 商户抵消中非零差额生成的额外行。 |
| 有效导出 | Exported | `exported` | 有效交易含待复核的有效记录。 |
| 待复核 | Pending | `pending` | 未确认的标记项，含已排除的扣款。多种原因只计一笔。 |
| 关联退款 | Linked refunds | `matched_refunds` | 找到原支出的退款笔数。 |
| 区间净消费 | Net spending | `net_expense` | 支出减退款，含未关联的退款。 |
| 区间净结余 | Net balance | `net_balance` | 收入减净消费。转账单列。 |
| 账户标签 | Account label | `account_label` | 区分账户的自定义简称，参与指纹。 |
| 交易指纹 | Fingerprint | `fingerprint` | 识别源流水。分类和备注编辑保留标识。 |
| 版本 | Revision | `revision` | 提交修改时检查报告是否变化。 |
| 抵消差额 | Settlement difference | `pair_delta_cents` | 到账减实付合计，整组只计一次。 |

整份报告的有效行数为 `input - repeated - duplicates + adjustments`。待复核数与有效数有交集。日期按 UTC+8 包含首尾两天，跨期退款和差额按各自发生日计入。

CLI 汇总中以 `_cents` 结尾的金额为整数分。Web 的 `period_summary` 使用保留两位小数的元字符串。方向由 `expense`（支出）、`income`（收入）、`transfer`（转账）、`refund`（退款）表示。

八类为餐饮 `dining`、购物 `shopping`、交通 `transport`、居住 `housing`、娱乐 `entertainment`、医疗 `medical`、人情 `social`、其他 `other`。

[使用手册](guide.md) · [导出约定](../internal/exporter/README.md)
