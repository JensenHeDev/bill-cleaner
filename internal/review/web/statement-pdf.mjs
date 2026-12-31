const tr = globalThis.tr ?? (value => value);

// Printed statements contain absolute-positioned text. Build rows from
// baselines and use the printed column labels, never the last number on a row.
const fields = [
  ["date", /^(交易日期时间|交易日期及时间|交易日期\/时间|交易日期|交易年月日|发生日期|记账日期|入账日期|交易日|记账日|日期|date|postingdate|transactiondate|datetime)$/i],
  ["time", /^(交易时间|交易时刻|付款时间|支付时间|发生时间|时间|time|transactiontime|timestamp)$/i],
  ["amount", /^(交易金额|发生金额|收支金额|收入\/支出金额|交易发生额|发生额|金额|交易额|本币金额|人民币金额|交易金额人民币|交易金额人民币元|amount|transactionamount)$/i],
  ["debit", /^(支出金额|支出|支出借方|支出发生额|借方金额|借方发生额|借方发生金额|借方|取款金额|支取金额|消费金额|debit|debitamount|withdrawal)$/i],
  ["credit", /^(收入金额|收入|收入贷方|收入发生额|贷方金额|贷方发生额|贷方发生金额|贷方|存入金额|存款金额|credit|creditamount|deposit)$/i],
  ["direction", /^(借贷标志|借贷标识|借贷方向|收支方向|收支|收\/支|收支类型|交易方向|借\/贷|方向|direction|kind)$/i],
  ["summary", /^(交易摘要|交易说明|商品|商品说明|交易描述|摘要|用途|附言|交易附言|备注|description|memo|details)$/i],
  ["type", /^(交易类型|交易分类|业务类型|type)$/i],
  ["merchant", /^(交易对方|对方户名|对方姓名|交易对手|交易对方名称|对方名称|对方账户名称|交易对方户名|交易对手名称|交易对方姓名|对方账号及户名|对方户名及账号|merchant|payee|counterparty)$/i],
  ["place", /^(交易场所|交易地点|消费地点|商户地点|商户名称|商户)$/],
  ["ref", /^(交易流水号|流水号|交易单号|交易订单号|交易号|凭证号|reference|transactionid)$/i],
  ["merchantRef", /^(商户单号|商户订单号|商家订单号|商家单号|merchantreference)$/i],
  ["original", /^(原交易单号|原交易订单号|原交易号|原订单号|原交易流水号|原流水号|originalreference)$/i],
  ["status", /^(当前状态|交易状态|状态|status)$/i],
  ["account", /^(支付方式|收\/付款方式|付款方式|交易账户|支付账户|账号|账户|account)$/i],
  ["bank", /^(银行名称|银行|发卡行|开户行|bank|bankname)$/i],
  ["card", /^(交易卡号|卡号|银行卡号|卡号末四位|账户尾号|卡号后四位|卡号尾号|末四位|尾号|cardnumber|last4)$/i],
  ["currency", /^(交易币种|币种|币别|currency)$/i],
  ["balance", /^(交易余额|账户余额|交易后余额|余额|帐户余额|本次余额)$/],
];
const title = "交易日期,交易时间,交易金额,借贷方向,摘要,对方户名,交易流水号,交易类型,状态,账户,原交易单号,来源,交易场所,商户单号";
const datePattern = /^(?:\d{4}[-./年]\d{1,2}[-./月]\d{1,2}日?|\d{8})(?:\d{1,2}:\d{2}(?::\d{2})?|\d{6})?$/;
const cash = /^(?:[+\-]?[¥￥]?|[¥￥][+\-]?)(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d{1,2})?$/;
const clean = value => value.normalize("NFKC").replace(/[\s\u200b]/g, "").replace(/[−–]/g, "-");
const quote = value => '"' + value.replaceAll('"', '""') + '"';

export function groupLines(items, viewport) {
  const [a, b, c, d, e, f] = viewport?.rotation ? viewport.transform : [1, 0, 0, -1, 0, 0];
  const parts = items.filter(i => i.str?.trim() && i.width > 0 && i.height > 0 && !watermark.test(i.str.trim()))
    .map(i => {
      const tx = i.transform[4], ty = i.transform[5];
      return {x: a * tx + c * ty + e, y: -(b * tx + d * ty + f), w: i.width, h: i.height, text: i.str.trim()};
    })
    .sort((a, b) => b.y - a.y || a.x - b.x);
  const lines = [];
  for (const part of parts) {
    let line = lines.at(-1);
    if (!line || Math.abs(line[0].y - part.y) > Math.max(1.5, part.h * .34)) {
      line = [];
      lines.push(line);
    }
    line.push(part);
  }
  return lines.map(line => {
    const cells = [];
    for (const part of line.sort((a, b) => a.x - b.x)) {
      const prev = cells.at(-1);
      const gap = prev ? part.x - prev.x - prev.w : Infinity;
      if (prev && gap < Math.min(prev.h, part.h) * .45 && gap > -part.h * .3) {
        prev.text += part.text;
        prev.w = part.x + part.w - prev.x;
      } else {
        cells.push({...part});
      }
    }
    return cells;
  });
}

function heading(line) {
  const columns = line.map(cell => {
    const label = clean(cell.text).replace(/\(元\)|\(人民币元\)|\(人民币\)|\[元\]|\(CNY\)|\(¥\)|[()_]/gi, "");
    return {x: cell.x + cell.w / 2, key: fields.find(([, pattern]) => pattern.test(label))?.[0]};
  });
  const keys = columns.map(c => c.key);
  const hasDate = keys.includes("date") || keys.includes("time");
  if (!hasDate || !(keys.includes("amount") || (keys.includes("debit") && keys.includes("credit")))) return null;
  for (const key of ["amount", "date", "time", "debit", "credit", "direction", "currency"]) {
    if (keys.filter(k => k === key).length > 1) throw new Error("存在重名的日期或金额列。");
  }
  return columns;
}

function extract(line, columns, forReview = false) {
  const row = Object.create(null);
  const details = new Map();
  for (const part of line) {
    const center = part.x + part.w / 2;
    let col = columns[0];
    for (const next of columns) {
      if (Math.abs(center - next.x) < Math.abs(center - col.x)) col = next;
    }
    if (col.key === "summary" || col.key === "place") {
      details.set(col, (details.get(col) || "") + part.text);
    }
    if (col.key) {
      const gap = forReview && row[col.key] && col.key === "date" ? " " : "";
      row[col.key] = (row[col.key] || "") + gap + part.text;
    }
  }
  row.summary = [...new Set([...details.values()].map(v => v.trim()).filter(v => v && !/^[-/]+$/.test(v)))].join(" · ");
  return row;
}

// Scans often contain imperfect fragments. Use column geometry to propose
// editable values, never to bypass the normal statement/amount validation.
export function scanCandidates(lines) {
  const rows = [];
  let columns;
  for (const line of lines) {
    const header = heading(line);
    if (header) { columns = header; continue; }
    if (!columns) continue;
    const row = extract(line, columns, true);
    const date = (row.date || row.time || "").trim().normalize("NFKC");
    if (!/\d{4}/.test(date)) continue;
    if (row.currency && !/^(人民币|人民币元|CNY|RMB|元|156|￥|¥)$/i.test(clean(row.currency))) continue;
    const corrected = date.replace(/^(\d{4}) +(\d{1,2}) +(\d{1,2})$/, "$1-$2-$3");
    const debit = clean(row.debit || "").replace(/^(?:--?|0(?:\.00?)?)$/, "");
    const credit = clean(row.credit || "").replace(/^(?:--?|0(?:\.00?)?)$/, "");
    if (debit && credit) continue;
    const amount = clean(row.amount || debit || credit || "").replace(/(\d)·(\d)/g, "$1.$2");
    rows.push([corrected, row.date ? row.time || "" : "", amount, row.direction || (debit ? "支出" : credit ? "收入" : ""),
      row.summary || "", row.merchant || row.place || "", row.ref || "", "", "", paymentAccount(row, {}, "bank"), row.original || "", "", row.place || "", row.merchantRef || ""]);
  }
  return rows;
}

function number(text) {
  const value = clean(text || "").replace(/元$/, "");
  if (/^(?:|-|--|0(?:\.0{1,2})?)$/.test(value)) return "";
  if (!cash.test(value)) throw new Error("金额格式无法确定。");
  return value;
}

const watermark = /^中国工商银行\s+\d+\s+\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}\s+[0-9A-Fa-f]+$/;
const isSummaryLine = text => /^(?:本页合计|小计|总计|合计|本页支出|本页收入|本页交易|下单时间|共\d+页|第\d+页|打印时间|打印日期|温馨提示|说明[:：]|注[:：]|请扫描二维码|识别明细真伪)/.test(text);

function rowHasMoney(row) {
  return [row.amount, row.debit, row.credit].some(v => v && cash.test(clean(v)) && /\./.test(v));
}

function mergeHeaderNeighbors(lines, idx, cols) {
  const baseY = lines[idx][0]?.y;
  const baseH = lines[idx][0]?.h || 7;
  if (baseY == null) return cols;
  const extra = [];
  for (const offset of [-1, 1]) {
    const neighbor = lines[idx + offset];
    if (!neighbor?.length || Math.abs(neighbor[0].y - baseY) > baseH * 1.6) continue;
    for (const cell of neighbor) {
      const cx = cell.x + cell.w / 2;
      if (cols.some(col => Math.abs(cx - col.x) < baseH * 2)) continue;
      let bucket = extra.find(b => Math.abs(b.x - cx) < baseH * 2);
      if (!bucket) { bucket = {x: cx, parts: []}; extra.push(bucket); }
      bucket.parts.push(cell.text);
    }
  }
  for (const b of extra) {
    const label = clean(b.parts.join("")).replace(/\(元\)|\(人民币元\)|\(人民币\)|\[元\]|\(CNY\)|\(¥\)|[()_]/gi, "");
    const key = fields.find(([, pattern]) => pattern.test(label))?.[0];
    if (key && !cols.some(c => c.key === key)) cols.push({x: b.x, key});
  }
  return cols;
}

function paymentAccount(row, identity, source) {
  let account = row.account || "";
  if (source !== "bank") return account;
  const bank = row.bank || identity.bank || "";
  const tail = clean(row.card || "").match(/\d{4}$/)?.[0] || (!/\d{4}/.test(account) && identity.tail);
  if (tail && !account.includes(tail)) account = (account + " 尾号 " + tail).trim();
  return (bank && !account.includes(bank) ? bank + " " + account : account).trim();
}

export function readPage(lines, previous, source = "bank", priorIdentity) {
  const identity = statementIdentity(lines, priorIdentity);
  let columns = previous;
  const rows = [];
  let started = false;
  let foreignCount = 0;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const header = heading(line);
    if (header) { columns = mergeHeaderNeighbors(lines, i, header); started = true; continue; }
    const text = line.map(item => clean(item.text)).join("");
    if (isSummaryLine(text)) continue;
    const hasDate = line.some(cell => datePattern.test(clean(cell.text)));
    if (!columns || (!started && !hasDate)) continue;
    let combined = line;
    if (hasDate) {
      let curRow = extract(combined, columns);
      while (i + 1 < lines.length) {
        const next = lines[i + 1];
        if (heading(next)) break;
        const nextText = next.map(item => clean(item.text)).join("");
        if (isSummaryLine(nextText)) break;
        if (next.some(cell => datePattern.test(clean(cell.text)))) break;
        const nextRow = extract(next, columns);
        if (rowHasMoney(curRow) && rowHasMoney(nextRow)) break;
        combined = combined.concat(next);
        curRow = extract(combined, columns);
        i++;
      }
    }
    const row = extract(combined, columns);
    let date = clean(row.date || "");
    let time = clean(row.time || "");
    if (!date && datePattern.test(time)) { date = time; time = ""; }
    if (!datePattern.test(date)) {
      if (hasDate || (started && rowHasMoney(row))) {
        throw new Error("有交易行缺少可识别的日期或金额，请核对表格列。");
      }
      continue;
    }
    started = true;
    const dateTime = date.match(/^(\d{4}[-./年]\d{1,2}[-./月]\d{1,2}日?|\d{8})(\d{1,2}:\d{2}(?::\d{2})?|\d{6})$/);
    if (dateTime && !time) [,date,time] = dateTime;
    if (time && !/^(?:\d{1,2}:\d{2}(?::\d{2})?|\d{6})$/.test(time)) throw new Error("无法识别交易时间。");
    if (row.currency && !/^(?:人民币|人民币元|CNY|RMB|元|156|￥|¥)$/i.test(clean(row.currency))) {
      foreignCount++;
      continue;
    }
    const rawAmount = clean(row.amount || "").replace(/元$/, "");
    if (rawAmount && /^0(?:\.0{1,2})?$/.test(rawAmount) && !row.debit && !row.credit) continue;
    let amount = number(row.amount);
    let direction = clean(row.direction || "");
    if (!amount) {
      const debit = number(row.debit);
      const credit = number(row.credit);
      if (!!debit === !!credit || credit.includes("-")) throw new Error("无法区分收入和支出。");
      amount = debit || credit;
      direction = debit ? "支出" : "收入";
    }
    if (amount.includes("-") && /^(收入|贷|贷方|收)$/.test(direction)) throw new Error("金额符号与收支方向冲突。");
    rows.push([date, time, amount, direction, row.summary || "", row.merchant || row.place || "", row.ref || "",
      row.type || "", row.status || "", paymentAccount(row, identity, source), row.original || "", source, row.place || "", row.merchantRef || ""]);
  }
  if (!rows.length && foreignCount > 0) throw new Error("仅支持人民币流水，请核对币种。");
  if (!rows.length) throw new Error("未找到完整的交易表。请导出含日期和金额列的表格，或把这一页另存为图片导入。");
  return {rows, columns, identity};
}

function csvRows(rows) {
  return rows.map(row => row.map(quote).join(",") + "\n").join("");
}

export function statementCSV(rows) {
  return new File([title + "\n", csvRows(rows)], "statement.csv", {type: "text/csv"});
}

import {inspectCardPage, reviewCardRows, statementIdentity} from "./card-pdf.mjs";
export {cardPage} from "./card-pdf.mjs";

async function cardDocument(doc, firstLines, progress, firstResult, index) {
  const chunks = [];
  const {bank, tail} = statementIdentity(firstLines);
  if (bank || tail) chunks.push([bank, tail && "尾号 " + tail].filter(Boolean).join(" ") + "\n");
  let count = 0;
  let recognized = false;
  for (let n = 1; n <= doc.numPages; n++) {
    progress(n, doc.numPages);
    const page = await doc.getPage(n);
    try {
      const lines = n === 1 ? firstLines : groupLines((await page.getTextContent()).items, page.getViewport({ scale: 1 }));
      const result = n === 1 ? firstResult : inspectCardPage(lines);
      if (!result) {
        const looksLikeData = !lines.length || lines.some(line =>
          line.some(cell => datePattern.test(clean(cell.text))) &&
          line.some(cell => cash.test(clean(cell.text)) && cell.text.includes(".")));
        if (n === 1 && lines.length && !lines.some(line => {
          const names = line.map(cell => clean(cell.text));
          return names.some(name => /^(?:日期|交易日|交易日期|时间|交易时间|date|time)$/i.test(name)) &&
                 names.some(name => /金额|支出|收入|amount|debit|credit/i.test(name));
        })) continue;
        if (looksLikeData) {
          if (!recognized) return null;
          throw new Error("还有无法识别的交易，请单独检查该页。");
        }
        continue;
      }
      recognized = true;
      const records = result.issues.length
        ? await reviewCardRows(page, lines, tr("第 {0} 个文件 · PDF 第 {1} 页", index, n), result)
        : result.records;
      count += records.length;
      if (count > 500000) throw new Error("每批最多处理 50 万笔交易。");
      if (records.length) chunks.push(records.join("\n") + "\n");
    } finally {
      if (n > 1) page.cleanup();
    }
  }
  if (recognized && !count) throw new Error("核对后没有可导入的信用卡明细。");
  return count ? new File(chunks, "card.txt", {type: "text/plain"}) : null;
}

export async function pdfStatement(file, askPassword, progress, index) {
  const pdf = await import("/pdfjs/pdf.min.mjs");
  pdf.GlobalWorkerOptions.workerSrc = "/pdfjs/pdf.worker.min.mjs";
  const task = pdf.getDocument({
    data: new Uint8Array(await file.arrayBuffer()), cMapUrl: location.origin + "/pdfjs/cmaps/",
    cMapPacked: true, isEvalSupported: false, useWasm: false, stopAtErrors: true,
    disableFontFace: true, useSystemFonts: false, verbosity: 0
  });
  let cancelled = false;
  task.onPassword = async (submit, reason) => {
    const value = await askPassword(reason === pdf.PasswordResponses.INCORRECT_PASSWORD);
    if (!value) {
      cancelled = true;
      submit(new Error("cancelled"));
    } else submit(value);
  };
  let pageNumber = 0;
  try {
    const doc = await task.promise;
    if (doc.numPages > 500) throw new Error("单份 PDF 最多 500 页，请分批导入。");
    const chunks = [title + "\n"];
    let columns, identity, count = 0, source = "bank";
    for (pageNumber = 1; pageNumber <= doc.numPages; pageNumber++) {
      progress(pageNumber, doc.numPages);
      const page = await doc.getPage(pageNumber);
      const content = await page.getTextContent();
      const lines = groupLines(content.items, page.getViewport({ scale: 1 }));
      if (pageNumber === 1) {
        const heading = lines.slice(0, 6).map(line => line.map(p => clean(p.text)).join("")).join("\n");
        const possibleCover = doc.numPages > 1 && lines.length &&
          (/农业银行|金穗|信用卡.*账单/.test(heading) || !lines.some(line => line.some(c => datePattern.test(clean(c.text)))));
        const firstResult = inspectCardPage(lines);
        if (firstResult || possibleCover) {
          const card = await cardDocument(doc, lines, (n, total) => {
            pageNumber = n;
            progress(n, total);
          }, firstResult, index);
          pageNumber = 1;
          if (card) { page.cleanup(); return card; }
        }
        if (/微信支付(?:账单|交易|流水)|微信账单/.test(heading)) source = "wechat";
        else if (/支付宝(?:账单|交易|流水)/.test(heading)) source = "alipay";
      }
      let result;
      if (lines.length === 0 || (lines.length <= 2 && !lines.some(line => line.some(cell => datePattern.test(clean(cell.text)))))) {
        const {scannedPage} = await import("./image-import.mjs");
        const rows = await scannedPage(page, tr("第 {0} 个文件 · PDF 第 {1} 页", index, pageNumber));
        result = {rows, columns};
      } else {
        result = readPage(lines, columns, source, identity);
        identity = result.identity;
      }
      columns = result.columns;
      count += result.rows.length;
      if (count > 500000) throw new Error("每批最多处理 50 万笔交易。");
      chunks.push(csvRows(result.rows));
      page.cleanup();
    }
    return new File(chunks, "statement.csv", {type: "text/csv"});
  } catch (error) {
    if (cancelled) throw new Error("已取消打开 PDF。");
    // Do not repeat parser errors containing arbitrary source data.
    const detail = error.constructor === Error && /^[\u4e00-\u9fff]/.test(error.message) ?
      error.message : "无法读取 PDF，请检查文件格式和打开密码。";
    throw new Error((pageNumber ? "第 " + pageNumber + " 页，" : "") + detail);
  } finally {
    await task.destroy();
  }
}
