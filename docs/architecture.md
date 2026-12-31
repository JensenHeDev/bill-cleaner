# 模块边界与阶段验收

## 数据流

文件 → parser 逐行回调 → model 校验与生成指纹 → engine 生成清洗结果和复核原因 → exporter 输出。CLI 与本地复核台共用模型和引擎，不在界面重复判定业务规则。

| 阶段 | 独占写入范围 | 交付与门禁 |
|---|---|---|
| 1 主线 | internal/model、项目配置、文档 | 分单位金额、方向、分类、校验、稳定指纹和边界测试 |
| 1 分流 A | internal/parser、testdata | 编码、说明行、微信/支付宝/银行 CSV 与 XLSX、脚本合成样本、流式及异常测试 |
| 2 分流 B | internal/exporter | 四类序列化、幂等 ID、转义、写入错误与单测。只依赖 model，可在模型契约确定后独立开发 |
| 2 主线 | internal/engine、cmd/bill-cleaner、集成测试 | 转账、±5 分钟去重、退款、JSON 规则、CLI 与十万行基准 |
| 3 主线 | internal/review、cmd/bill-cleaner、README.md、HANDOFF.md | 仅回环复核，筛选、确认、改分类、导出和单文件验收 |

主线负责集成和全量验收，分流不改共享文件。每段运行 go vet ./...、go test -count=1 ./...、go build ./cmd/bill-cleaner。阶段 2 起另跑 go test -bench=. -benchmem ./...。运行环境禁止下载模块和工具链。样本只从代码生成，禁止在错误回显中打印账单原文。

## 跨模块契约

- model.Transaction 保存正数分值 AmountCents、Time、Source、Kind、Category、Merchant、Description、Account、Reference、OriginalReference、Line、Fingerprint、Confidence（0–100）。分数用整数，未知分类为 other。原始记录与审核决定分开保存。
- parser.ParseFile(path string, emit func(model.Transaction) error) error 同步交付，支持回调终止。格式或行错误从调用方返回，CLI 遇错不发布半成品。
- exporter.Write(w io.Writer, format string, txs []model.Transaction) error 支持 json、csv、beancount、ledger。引擎与复核层负责决定哪些记录进入导出，导出器不改动输入。
- CLI 以带复核信息的 JSON 文件保存清洗结果，导出时投影成标准流水。复核页只显示疑似重复、低置信度和退款项，导出包含其余有效记录。
