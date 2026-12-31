# 导出约定

[中文首页](../../README.md) · [English](README.en.md)

五种格式均输出个人备注和标签。标准 JSON / Ledger 使用 `note` 字符串与 `tags` 数组。CSV / XLSX 保持原 13 列顺序，后接 statement、card_tail、venue、merchant_reference、platform、note、tags，多个标签用顿号分开。末尾再追加 account_label、pair_role、pair_peer、pair_delta_cents，前 20 列位置不变。XLSX 冻结标题行并开启筛选。Beancount 使用 bill_note、bill_tags 等逐行转义的元数据，保留原始分录和单号。Ledger 另含账户、交易单号、商户单号、原单号、交易场所、卡尾、平台、行号和置信度，不另写 statement 列。

`exporter.Write(w, format, txs)` 保留调用者传入的记录及顺序。引擎负责去重和复核选择。导出前逐项校验，已存在的指纹必须是 64 位小写十六进制字符串，缺失指纹时在副本上执行模型标准化。Ledger 同批 ID 重复时拒绝写入。Beancount 要求换算到 UTC+8 后的年份仍在 1 到 9999 之间。写入失败会返回错误，调用方应丢弃已写出的前缀。

| format | 文件内容 |
|---|---|
| `json` | 标准流水数组，字段与 `model.Transaction` 的 JSON 标签一致。空输入输出 `[]`。 |
| `csv` | UTF-8，无 BOM，首行列名。时间为 RFC 3339，含时区，保留小数秒。文本由标准库处理引号、逗号和换行。首个非空白字符为 `=`、`+`、`-` 或 `@` 的自由文本增加前导单引号，降低表格软件把文本当作公式的风险。需保留原始文本时使用 JSON。 |
| `xlsx` | 原生 Excel 工作簿，列与 CSV 相同，按工作表容量自动分表。单号、商户和描述等以文本单元格保存，防止前导零丢失或被当作公式。超过 15 位的整数以文本保存，避免 Excel 舍入。 |
| `ledger` | 本地 Personal Ledger 交换数组。每项包含 `transaction_id`（源流水或差额行的指纹）、`time`、`kind`、`category`、`amount_cents`、`currency`（CNY）、`merchant`、`description`、`source`。未假定远端服务契约，不发送 HTTP 请求。 |
| `beancount` | 按 UTC+8 记账，输出账户开户声明、交易、`transaction_id` 元数据和两条金额相反的 CNY 分录。转义引号和反斜线，控制字符转为空格。 |

JSON、CSV 与 XLSX 的 `amount_cents` 均为正整数分，方向由 `kind` 表示。接收方需支持 64 位整数。Ledger 接收方可按 `transaction_id` 幂等写入。同一笔重跑或复核改分类后仍沿用同一 ID。

Beancount 以来源归入 `Assets:WeChat`、`Assets:Alipay` 或 `Assets:Bank`，同一来源下的多个账户合并展示。消费与退款分别借记和贷记 `Expenses:<分类>`，收入贷记 `Income:<分类>`。未做商户配对的普通转账仅有一条记录，从来源资产转入 `Assets:Transfers` 过渡户，对方账户与实际转入方向需另行核对。

## 多账户与商户抵消

账户标签 `account_label` 与原账户 `account`、卡尾 `card_tail` 分开保存。非空标签参与流水指纹，跨批次请使用一致的简称。商户号和收款主体线索可在交易对方或摘要中查到，`merchant_reference` 是商户订单号。五种格式均保留下表的信息。Beancount 用带 `bill_` 前缀的元数据，JSON 和 Ledger 省略空值和零差额，表格中未配对的差额留空、已配对等额填 0。

| `pair_role` | 方向和金额 | `pair_peer` 指向 |
|---|---|---|
| `payment` | 每笔原实付或商户提现出账，按原金额转为 `transfer` | 到账指纹 |
| `receipt` | 原到账金额，转为 `transfer` | 组内第一笔付款指纹 |
| `benefit` | 正差额，新增一笔 `income` | 到账指纹 |
| `fee` | 负差额的绝对值，新增一笔 `expense` | 到账指纹 |

按到账指纹汇集所有指向它的付款和差额行。每条关联记录的 `pair_delta_cents` 都是同一组的「到账分值 − 实付合计分值」，**不要把该字段逐行求和**。只按 `kind` 和正数 `amount_cents` 计算收支。比如 1950 分、2950 分两笔付款对应 5000 分到账，三笔转账合计 9900 分，另有一条 100 分收入。等额时没有差额行。

差额沿用到账时间与账户，分类为 `other`，拥有独立且可复现的指纹。区间导出按各行时间筛选，跨期的另一端可能在文件外。全量行数为 `input - repeated - duplicates + adjustments`。汇总中的 `benefit_cents` 已计入收入，`fee_cents` 已计入支出，净结余为收入减支出加退款。撤销整组后重新导出，差额行和配对标记一起消失。

Beancount 将付款记为来源资产减少，到账记为来源资产增加，另一侧均为 `Assets:Transfers`。收益或手续费通过该过渡户与 `Income:MerchantBenefit` 或 `Expenses:MerchantFee` 对记，避免重复增减实际账户。

[命令行导出示例](../../docs/cli.md) · [统计口径](../../docs/glossary.md)
