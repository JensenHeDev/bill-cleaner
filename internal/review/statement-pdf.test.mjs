import {test} from "node:test";
import assert from "node:assert/strict";
import {inspectCardPage, statementIdentity} from "./web/card-pdf.mjs";
import {groupLines, readPage, scanCandidates, statementCSV, cardPage} from "./web/statement-pdf.mjs";

const line = (...values) => values.map((text, i) => ({text, x: i * 100, w: 48})).filter(cell => cell.text);

test("merchant and original IDs, venue and masked account survive PDF and scan projection", async () => {
  const rows = [line("日期","金额","交易对方","交易场所","卡号末四位","交易单号","商户单号","原交易流水号"),
    line("20260401","-10.50","张三","合成餐厅","****0012","0007","0008","0009")];
  for (const row of [readPage(rows).rows[0],scanCandidates(rows)[0]]) {
    assert.equal(row[6], "0007");
    assert.equal(row[9], "尾号 0012");
    assert.deepEqual([row[10],row[12],row[13]],["0009","合成餐厅","0008"]);
    assert.match(await statementCSV([row]).text(), /来源,交易场所,商户单号/);
  }
});

test("account, venue and notes survive PDF page changes", () => {
  const first = readPage([
    line("合成银行交易明细"), line("卡号：****0007"),
    line("交易日期", "金额", "交易对方", "摘要", "交易场所", "交易说明", "附言", "流水号", "卡号"),
    line("20260102", "-55", "张三", "无卡支付", "合成商店", "无卡支付", "李四代付", "000123", ""),
  ]);
  assert.equal(first.rows[0][9], "合成银行 尾号 0007");
  assert.deepEqual(first.rows[0].slice(4,7), ["无卡支付 · 合成商店 · 李四代付", "张三", "000123"]);
  const next = readPage([line("20260103","-90","李四","","","","","","****0008")], first.columns, "bank", first.identity);
  assert.equal(next.rows[0][9], "合成银行 尾号 0008");
  assert.deepEqual(statementIdentity([line("合成银行信用卡账单"),line("卡号后四位", "0012"),
    line("250228 250301 0007网上消费 合成商店18.75/CNY-18.75/CNY")]), {bank:"合成银行",tail:"0012"});
});

test("card page keeps both dates and both amounts, without requiring a header", () => {
  const records = cardPage([
    line("合成信用卡账单"),
    line("交易日", "记账日", "卡号后四位", "交易金额", "入账金额"),
    line("250315", "250316", "0007网上消费", "模拟商店（分店"),
    line("）"), line("8.12/CNY−8.12/CNY"),
    line("2503162503160007网上消费 合成商户9.87/CNY-9.87/CNY"),
    line("第 2 页")
  ]);
  assert.deepEqual(records, [
    "250315 250316 0007网上消费 模拟商店（分店） 8.12/CNY-8.12/CNY",
    "2503162503160007网上消费 合成商户9.87/CNY-9.87/CNY"
  ]);
  assert.equal(cardPage([line("日期", "金额"), line("20260201", "5.06")]), null);
});

test("card merchant continuation under an amount on the first baseline", () => {
  const rows = [
    line("250401", "250402", "0007", "网上消费", "合成餐", "7.10/CNY", "-7.10/CNY"),
    line("", "", "", "", "厅"),
    line("第 1 页"),
  ].map((cells,n) => cells.map(c => ({...c, y: 80 - 11*n, h: 10})));
  assert.deepEqual(cardPage(rows), ["250401 250402 0007 网上消费 合成餐厅 7.10/CNY -7.10/CNY"]);
});

test("card summary, offset amounts above dates, and split date columns", () => {
  const cell = (x, y, text, w) => ({x,y,text,w,h:10});
  const rows = [
    line("本期应还款额 200.00/CNY 最低还款额 20.00/CNY"),
    line("上期账单余额 200.00/CNY-200.00/CNY"),
    line("交易日","记账日","末四位","交易类型","交易金额","入账金额"),
    [cell(320, 96, "7.10/CNY-7.10/CNY", 130)],
    [cell(28, 90, "250501 250502 0007网上消费 合成店", 210)],
    [cell(28, 70, "250503", 35)],
    [cell(90, 65, "250504 0007网上消费 另一店 7.15/CNY-7.15/CNY", 390)],
    line("250505", "250506"),line("0007","网上消费","测试商家","4.50/CNY","-4.50/CNY"),
    line("250601 250602 0007"), line("网上消费 餐厅 3.20/CNY-3.20/CNY"),
    line("005 250701 250702 0007网上消费 商家 5.00/CNY-5.00/CNY"),
  ];
  const result = inspectCardPage(rows);
  assert.deepEqual(result.issues, []);
  assert.deepEqual(result.records, [
    "250501 250502 0007网上消费 合成店 7.10/CNY-7.10/CNY",
    "250503 250504 0007网上消费 另一店 7.15/CNY-7.15/CNY",
    "250505 250506 0007 网上消费 测试商家 4.50/CNY -4.50/CNY",
    "250601 250602 0007 网上消费 餐厅 3.20/CNY-3.20/CNY",
    "250701 250702 0007网上消费 商家 5.00/CNY-5.00/CNY"
  ]);
});

test("undated pairs are isolated for review, never silently discarded or assigned to a neighbor", () => {
  const unmatched = "6.40/CNY-6.40/CNY";
  const dated = "250401 250401 0007网上消费 模拟商户 8.50/CNY-8.50/CNY";
  const result = inspectCardPage([line(unmatched), line(dated), line(unmatched), line(dated)]);
  assert.deepEqual(result.records, [dated,dated]);
  assert.deepEqual(result.issues, [unmatched,unmatched]);
  assert.deepEqual(inspectCardPage([line(unmatched)]), {records: [], issues: [unmatched]});
  assert.equal(inspectCardPage([line("日期","金额"), line("2026-05-01","3.15/CNY")]), null);
  assert.equal(inspectCardPage([line("本期交易合计",unmatched)]), null);
});

test("no issuer marker, two pages, debit/credit and balance", () => {
  const first = readPage([
    line("合成银行"),
    line("交易日期", "借方金额（元）", "贷方金额（元）", "账户余额", "交易对方"),
    line("2026/05/01", "12.34", "", "9,999.99", "模拟商户"),
  ]);
  const next = readPage([line("20260502", "", "46.78", "10,046.77")], first.columns);
  assert.deepEqual(first.rows[0].slice(0, 6), ["2026/05/01", "", "12.34", "支出", "", "模拟商户"]);
  assert.deepEqual(next.rows[0].slice(0, 4), ["20260502", "", "46.78", "收入"]);
});

test("English, split datetime, transaction references and CSV quoting", async () => {
  const page = readPage([
    line("Transaction Date", "Amount", "Currency", "Reference", "Memo"),
    line("2026-05-01 09:15", "-1,234.56", "CNY", "123", 'a,"b"'),
  ]);
  assert.deepEqual(page.rows[0].slice(0, 3), ["2026-05-01", "09:15", "-1,234.56"]);
  assert.match(await statementCSV(page.rows).text(), /"a,""b""","","123"/);
});

test("refuse unknown, ambiguous, foreign and incomplete statements", () => {
  for (const page of [
    [],
    [line("日期","余额"),line("20260501","123")],
    [line("日期","交易金额","金额"),line("20260501","123","234")],
    [line("日期","支出","收入"),line("20260501","123","234")],
    [line("日期","金额","币种"),line("20260501","12.00","USD")],
    [line("日期","金额"),line("20260501","12.00"),line("20260502","???")],
  ]) assert.throws(() => readPage(page));
});

test("group positioned glyphs and preserve editable OCR candidates", () => {
  const items = ["日","期","金","额"].map((str,i)=>({str,width:10,height:10,transform:[1,0,0,1,(i%2)*10+Math.floor(i/2)*100,100]}));
  assert.deepEqual(groupLines(items)[0].map(c=>c.text), ["日期","金额"]);
  const rows = scanCandidates([line("日期","支出","收入","余额"),line("2026 5 1","12·34","","777.00")]);
  assert.equal(rows[0][0],"2026-5-1");
  assert.deepEqual(rows[0].slice(2,4), ["12.34","支出"]);
});

test("card installment without suffix and installment summary table", () => {
  const res = inspectCardPage([
    line("250315 250315 跨行商户分期 本期分期本金 第2/12期 100.00/CNY -100.00/CNY"),
    line("分期记录"),
    line("分期类型", "分期序号", "建立日期", "账户状态", "分期金额/币种"),
    line("跨行商户分期 3006 20250101 未结清 1,200.00/CNY 12 0 2 100.00/CNY 1,000.00/CNY"),
  ]);
  assert.deepEqual(res.issues, []);
  assert.deepEqual(res.records, ["250315 250315 跨行商户分期 本期分期本金 第2/12期 100.00/CNY -100.00/CNY"]);
});

test("rotated viewport, split header/date/time, watermark, zero-amount and mixed currency", () => {
  const vp = {rotation: 90, transform: [0, 1, -1, 0, 842, 0]};
  const items = [
    {str: "中国工商银行 12345678 2026-05-01 10:00:00 ABCDEF123456", width: 100, height: 7, transform: [0, 7, -7, 0, 96, 200]},
    {str: "收", width: 7, height: 7, transform: [0, 7, -7, 0, 75, 206]},
    {str: "支", width: 7, height: 7, transform: [0, 7, -7, 0, 82, 206]},
    {str: "交易日期", width: 28, height: 7, transform: [0, 7, -7, 0, 78, 95]},
    {str: "收入/支出金额", width: 45, height: 7, transform: [0, 7, -7, 0, 78, 300]},
    {str: "交易币种", width: 28, height: 7, transform: [0, 7, -7, 0, 78, 250]},
    {str: "2026-05-01", width: 35, height: 7, transform: [0, 7, -7, 0, 93, 95]},
    {str: "借", width: 7, height: 7, transform: [0, 7, -7, 0, 96, 206]},
    {str: "人民币", width: 21, height: 7, transform: [0, 7, -7, 0, 96, 250]},
    {str: "21.42", width: 20, height: 7, transform: [0, 7, -7, 0, 96, 305]},
    {str: "18:14:25", width: 28, height: 7, transform: [0, 7, -7, 0, 100, 95]},
    {str: "2026-05-02", width: 35, height: 7, transform: [0, 7, -7, 0, 113, 95]},
    {str: "贷", width: 7, height: 7, transform: [0, 7, -7, 0, 116, 206]},
    {str: "人民币", width: 21, height: 7, transform: [0, 7, -7, 0, 116, 250]},
    {str: "0.00", width: 20, height: 7, transform: [0, 7, -7, 0, 116, 305]},
    {str: "2026-05-03", width: 35, height: 7, transform: [0, 7, -7, 0, 133, 95]},
    {str: "借", width: 7, height: 7, transform: [0, 7, -7, 0, 136, 206]},
    {str: "日元", width: 14, height: 7, transform: [0, 7, -7, 0, 136, 250]},
    {str: "720.00", width: 24, height: 7, transform: [0, 7, -7, 0, 136, 305]},
  ];
  const lines = groupLines(items, vp);
  const page = readPage(lines);
  assert.equal(page.rows.length, 1);
  assert.deepEqual(page.rows[0].slice(0, 4), ["2026-05-01", "18:14:25", "21.42", "借"]);
});
