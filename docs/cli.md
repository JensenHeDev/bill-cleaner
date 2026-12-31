# 命令行与本机 HTTP 接口

[中文首页](../README.md) · [English](cli.en.md)

## 构建与演示

Windows 默认入口打开原生窗口。以下命令在仓库根目录通过 PowerShell 执行，生成独立的 `cli` 构建。单独运行 `.\bill-cleaner-cli.exe ui` 可打开导入页。加 `-no-open` 可只打印本机地址。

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

这组样本导入 7 笔，银行与微信有 1 笔匹配，导出 6 笔。支出 190.00 元，退款 5.00 元，净支出 185.00 元。收入 1234.56 元和内部转账 200.00 元单列。待复核的 4 笔包括 1 条重复银行扣款、1 笔退款和 2 条低置信度记录。

参数放在输入路径前，`-o` 是 `-out` 的简写。运行 `--help` 查看用法。报告和导出文件可能含账单原文，请妥善保管。示例输出目录 `tmp/` 已被 Git 忽略。

| 命令 | 约定 |
|---|---|
| `bill-cleaner-cli ui` | 仅兼容构建会启动本机网页服务。加 `ui -no-open` 仅打印地址。 |
| `clean -out REPORT [-rules RULES] FILE...` | 按内容读取一份或多份账单，保存版本 1 JSON 报告。PDF 和图片请用导入页。保留交易字段、重复与退款关联、复核原因和确认状态。 |
| `inspect REPORT` | 校验报告并打印 JSON 摘要。加 `-pending` 列出待复核项的指纹、来源、行号、分类、置信度、原因及是否排除，不打印交易原文。 |
| `serve [-port 0] REPORT` | 校验并打开一个清洗报告，只监听 IPv4 回环地址。修改和确认会直接保存至这个报告。 |
| `export -out FILE [-format FORMAT] REPORT` | 重新校验报告并导出全部有效记录。默认 `json`，另支持 `csv`、`xlsx`、`beancount`、`ledger`。格式细节见[导出约定](../internal/exporter/README.md)。标准 JSON 数组不含复核元数据，不能代替报告。 |

`clean` 和 `export` 成功后也输出摘要。金额字段以整数分表示。导出行数满足 `exported = input - repeated - duplicates + adjustments`，依次从输入数中扣除同源重导和排除的银行扣款，再加上非零商户差额行。缺省的 `adjustments` 按零处理。待复核数 `pending` 覆盖全部未确认的标记项，包括已排除的银行行。仅有候选关系、低置信度或退款标记的流水仍可导出。

输出目录须已存在。写入先在同目录创建临时文件，写完同步、关闭后用重命名替换已有目标。拒绝覆盖输入账单、规则或报告本身。输入、校验或写入失败会返回非零退出码。报告回读会检查版本、字段、排序、原始指纹、匹配关系、复核原因、退款累计和统计溢出。校验用于发现数据不一致，不提供来源认证。

## 自定义分类规则

[示例规则](../testdata/rules.json)可直接用于以下命令。

```powershell
.\bill-cleaner-cli.exe clean -rules testdata/rules.json -out tmp/custom.json testdata/alipay.csv testdata/bank.csv
```

## 在浏览器中复核命令行报告

先用上面的 `clean` 生成报告，再运行以下命令。保留原始报告有助于回看已确认项，需要时可先复制一份，在副本上复核。

```powershell
.\bill-cleaner-cli.exe serve tmp/report.json
```

浏览器打开终端打印的完整 `http://127.0.0.1:端口/` 地址。默认由系统分配空闲端口，可用 `serve -port 8765 tmp/report.json` 固定端口。关闭网页后服务仍在运行，回到终端按 Ctrl+C 停止。

1. **筛选和核对**。默认显示全部日期。近 1、3、6 个月从最晚有效交易日往前推算，目标月份没有同一日时取月末。也可单独设置开始日期、结束日期或同时设置，按 UTC+8 包含首尾两天。「待复核」保留疑似重复、低置信度与退款筛选。「全部明细」包含高置信度和已确认的有效交易。点击分类切到该分类全部明细，按金额从高到低排列。卡片的笔数只含支出和退款，下钻列表还包括该分类的收入和转账。「大额消费」只看有效支出，默认门槛 500 元，可切换到 300、1000 或 3000 元。每页最多 25 笔。一笔可有多种原因，进度按交易计数。详情显示原置信度、UTC+8 时间与导出状态，重复与退款卡片能展开查看另一笔的账户、单号、时间、说明和金额差。
2. **改分类和收支类型**。下拉选择只在当前详情暂存，切换交易前请点保存。「仅保存修改」保留待复核状态，「确认此笔」保存并移出队列。其他有效交易也可在详情里「保存此笔」。修改收支类型会更新统计和导出，报告用 `review_kind` 单独记录手动方向，保留指纹、原置信度、复核原因和原始匹配关系。已排除的扣款不能改类型。
3. **应用到同商户**。选中有多笔同类交易的商户，在详情里修改后点击「确认并应用到同商户」。弹窗会列出笔数和修改前后值。范围是整份报告，按非空商户名、修改前的分类和收支类型完全相同匹配，跳过已确认与已排除项。银行若只提供收单渠道名，请先核实这些交易是否属于同一商户。桌面版一次操作仅追加一行复核记录，兼容旧的单笔记录。命令行服务每次校验并替换整份报告。保存失败时整批回滚。
4. **导出结果**。选择「仅导出当前时间段」或「导出全部有效交易」，弹窗显示日期范围和有效笔数。两种范围都包含尚未确认的有效交易和无需复核的交易。分类、门槛、搜索、排序、复核原因和分页都不改变导出范围。Personal Ledger JSON 使用稳定的 `transaction_id`，相同报告重复导出内容一致。没有主动推送或远端服务配置。

[互转、抵消和名单](guide.md#在兼容-web-中识别互转和抵消收支)

## 本机接口

在 `serve` 中，报告接口以 `/api/` 开头。在 `ui` 中，报告接口在 `/review/{id}/api/` 下。导入、历史、语言、整理规则和互转名单属于根路径下的应用接口。请求本机配置或在 `ui` 下提交应用级 POST 时请带 `X-Bill-Cleaner: local`，JSON 写请求使用 `Content-Type: application/json`。

- `GET /api/ui-settings` 返回版本和语言，例如 `{"version":1,"language":"zh-CN"}`。`POST /api/ui-settings` 接受 `{"language":"en-US"}` 或 `{"language":"zh-CN"}`，成功返回 204。设置缺失时使用简体中文。损坏的配置会使设置读取返回 500，页面仍可按默认语言启动。
- `ui` 还可用 `GET /api/history` 查看历史，`POST /api/open/{id}` 打开批次。`serve` 仅处理指定报告。

**看板与接口**　`GET /api/reviews` 和 `GET /api/export/{format}` 均可传入 `from` 和 `to`，例如 `?from=2024-02-01&to=2024-02-29`。日期须为 `YYYY-MM-DD`，空值、重复参数、无效日期或起止颠倒会返回 400。省略日期参数则覆盖整份报告。报告先全量去重和配对，再按每笔交易的实际发生日统计。跨月退款只在退款日冲减消费，单日净消费可以为负。

复核响应中的 `input`、`exported` 和 `date_bounds` 表示全量导入笔数、有效笔数和有效交易起止日期。`period_summary` 的金额为保留两位小数的元字符串，`valid_count` 为区间有效笔数，`categories` 按净消费降序列出分类、净额和支出及退款合计笔数。`net_balance` 为 `income - net_expense`。收入、内部转账单独汇总。复核进度和原有三类原因计数仅覆盖区间内的复核项，包括已排除的重复扣款。列表筛选不会改变区间看板与复核进度。

- `GET /api/reviews` 的 `view` 可选 `pending`（默认）、`all_valid`、`large`、`offsettable`。待复核视图还可传 `reason=duplicate|low_confidence|refund`。大额视图用 `min_amount` 指定最低支出金额，单位元，允许两位小数，默认 500，包含等值交易。
- 列表支持 `category`、`kind=expense|income|transfer|refund`、`q`（商户、说明、账号的子串，忽略大小写），以及 `sort=time_desc|amount_desc|amount_asc`。接口默认时间倒序，金额相同时较新的在前。列表显示账户标签、平台、卡尾和账单编号，原始账户和单号单独从详情读取。搜索还覆盖备注、标签、文件标识、交易场所和单号。打开详情时，`GET /api/reviews/detail/{fingerprint}` 单独读取账户、交易单号、商户、完整说明及疑似重复和退款的原交易摘要。例子为 `?view=large&min_amount=300&category=shopping&sort=amount_desc`。
- `matched_count` 和 `total_amount` 是全部匹配页的笔数及正金额之和，金额为两位小数的元字符串。退款不冲减此合计，待复核视图中已排除的行仍计入匹配合计。核算净消费请用 `period_summary.net_expense`。
- 「同日及近额对照」把日期设为交易日前后各一天，按 UTC+8 共三个自然日。对照使用 `view=nearby`，展示日期内所有渠道和金额，含已排除的重复扣款。点「返回原列表」恢复日期、筛选、排序和页码。自动排除的银行流水可先恢复计入，有效交易可在详情中反复修改分类与收支类型，包含已确认及内部转账。
- `view=offsettable` 也可写为 `reason=offsettable`。每行的 `offset` 返回候选指纹、收支、分类、交易对方、说明、时间、金额、来源和提示。区间角标为 `counts.offsettable`，不增加待复核数。先按日期计算候选，再按关键词、分类、方向筛选行。普通候选可将两笔指纹和 `kind=transfer` 或仅收入指纹、支出分类和 `kind=refund` 传入批量接口。商户差额使用下方专用提交接口。
- 兼容版 `ui` 的 `POST /api/import` 接受 multipart 表单。每份 `files` 前可紧邻一项 `account_label`，只作用于这一份文件。下列商户接口以当前报告为基准，`ui` 使用 `/review/{id}/` 前缀，`serve` 使用根路径。
- `GET api/merchant-aliases` 与 `POST api/merchant-aliases` 读写 JSON 字符串字段 `merchants`，均需 `X-Bill-Cleaner: local`。空串表示清空。保存后旧预览失效。完整名单留在本机，已确认组可在复核记录中保留命中的条件。
- `POST api/reviews/settlements?from=2026-01-01&to=2026-01-31` 使用可选的日期参数。JSON 请求体 `{}` 按已保存名单查询，也可传 `{"draft":"合成经营甲店|商户提现|M001","page":1}` 只读预览。每页最多 25 组，返回 `groups`、`page`、`pages`、`count` 和 `limited`。每组的 `conflict` 包含跨页共用流水。
- `POST api/reviews/merchant` 提交已保存条件下选中组的 `decision` 并显式设 `confirm` 为 true。保留 `revision`、`expense_ids`、`income_id`、带符号整数分 `delta_cents` 和日期范围。原列表中 `offset.type=merchant_difference` 的单对单改传 `expense_id`。撤销用当前版本和原组指纹、差额，另设 `undo` 为 true。成功返回 204，过期或重复提交返回 409。
- `GET /api/audit-rules` 和 `POST /api/audit-rules` 读写本机规则数组，需带 `X-Bill-Cleaner: local`。报告下的 `POST api/reviews/rerun` 接收 revision，返回命中、更新和人工锁定数。批量接口仅在单笔 ids 模式下接受 annotation 对象，内含 note 文本和 tags 数组。重复记录可用 `view=duplicates` 查看，`POST api/reviews/duplicate` 需要 revision、fingerprint 和 keep 布尔值。近额排序使用 `view=nearby&sort=closest&anchor=指纹`。
- `GET api/reviews/suggestions` 提供最多 12 个候选。名单 API 的 exact 为 true 时按完整对方名匹配，省略则兼容旧版子串匹配。matched_count 仍表示待处理数。
- `POST /api/reviews/contacts` 用 JSON 请求体传 `names` 字符串和可选的 `page`，返回整份报告的匹配笔数、收支、净额、分页明细和版本。应用时传相同的 `names`、`apply: true`、`revision` 和 `expected`（预览的 `matched_count`），版本或笔数变化返回 409。本机名单读写为 `GET /api/transfer-lists` 和 `POST /api/transfer-lists`，均需请求头 `X-Bill-Cleaner: local`，字段 `self` 和 `contacts` 均为字符串。
- `POST /api/reviews/batch` 使用 JSON，传入当前 `revision` 和 `ids`（有效交易指纹数组）或 `same_merchant_as`（一笔交易的指纹），至少指定 `category` 或 `kind` 之一。`confirm: true` 同时确认选中的待复核项。返回 `updated` 笔数，过期版本返回 409。显式 ID 可编辑已确认项，原确认状态保留。旧的 `POST /api/reviews` 继续支持待复核单笔操作。

复核台不开放局域网访问，不加载外部资源。它会校验 Host 和浏览器请求来源，响应设置为不缓存。回环访问没有用户登录，本机其他进程也可能访问该端口，请在可信设备上使用，完成后及时停服。每份报告建议只运行一个服务。过期页面提交会被拒绝，重新读取再操作。若外部程序更换或改写报告，请重启服务。文件变动检查不提供跨进程互斥。
