# 账单读取约定

- `ParseFile(path, emit)` 和 `ParseUpload(ext, reader, emit)` 共用内容检测，忽略扩展名，按说明和中英文表头识别来源。格式与限制见[使用说明](../../README.md#支持哪些账单)。回调逐行同步触发，错误会停止导入，可用 `errors.Is` 检查回调错误。调用方应在整次导入成功后再发布结果。
- 可用 `WeChatParser{}`、`AlipayParser{}`、`GenericBankCSVParser{}` 的 `Parse(reader, emit)` 指定 CSV 来源。银行表头可在 `GenericBankCSVParser{Columns: Columns{Date: "记账日", Debit: "支出列", Credit: "收入列"}}` 中逐项指定，也可调用其 `ParseFile` 读取 XLSX。
- 分隔文本从开头 32 KiB 查找交易表头并选择逗号、制表符、分号或竖线，可含引号、多行字段、UTF-8 BOM。遇到非 UTF-8 字节后按 GBK 读取，兼容文件开头误加 UTF-8 BOM 的 GBK。不能可靠判定任意混合编码，GB18030 四字节扩展不在范围内。
- 农行信用卡特殊行按两列 YYMMDD、卡号末四位、交易类型、商户名、两列“金额/币种”组合识别，允许日期和金额之间没有分隔符、商户跨行。交易日与记账日均须有效，用交易日生成流水，最后一列带符号的入账金额仅计一次。仅在这一版式中把六位日期解释为 20YYMMDD。浏览器对文字 PDF 先按位置拼行，再交给同一解析器。
- 方向列优先于金额符号。无方向列时，单金额列按负支出、正收入解释，借贷两列要求仅一列非零。无时区时间按 UTC+8 解释。关闭、失败和未完成的已知状态跳过，原消费行上的已退款状态不生成额外退款。
- XLSX 使用常规 `xl/worksheets/*.xml` 路径，逐工作表逐行读取，支持稀疏列、共享和内联文本。共享字符串驻留内存。时间列允许 Excel 1900/1904 日期序号，十进制日小数按秒取整。不执行公式，公式仅取缓存值，缺缓存时报错。
- XLSX 最多 2048 个 ZIP 成员，单成员解压后不超过 128 MiB，总计 256 MiB，最多 100 万个共享字符串、每表 1,048,576 行、每行 1024 列、单元格文本 128 KiB。同样的解压预算覆盖 ODS、DOCX 和 ZIP 账单包及其中的工作簿。XLS 只解析 BIFF8 工作簿内的数据，不运行宏。
- 文字 PDF 和图片先在本机导入页转换为交易表。图片和扫描页必须核对后确认。命令行遇到 PDF 会提示改用导入页。JSON 和 CSV 可按 amount_cents 读取整数分，不能同时指定元和分。

在仓库根目录用 `python testdata/generate.py` 重建纯合成测试文件，用 `python internal/parser/generate_gbk.py` 重建 GBK 映射。两个脚本都只依赖 Python 标准库，Go 构建无需下载模块。
