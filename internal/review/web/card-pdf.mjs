const tr = globalThis.tr ?? (value => value);

// PDF.js emits positioned fragments. The two short dates and the card suffix
// anchor a transaction, even when the two money columns align to a different
// baseline. Go still validates the dates, currency and both amounts.
const start = /^(\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01]))\s*(\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01]))(?:\s*(\d{4})|\s+(?=[^\d\s]))/;
const pair = /[+-]?\d[\d,]{0,26}\.\d{2}\s*\/\s*[a-z]{3}\s*[+-]?\s*\d[\d,]{0,26}\.\d{2}\s*\/\s*[a-z]{3}$/i;
const money = /\d\.\d{2}\s*\/\s*[a-z]{3}/i;
const summary = /^(?:本页合计|合计|总计|小计|(?:本期|上期|当期)?(?:账单余额|账单金额|最低还款额|应还款额|应还金额|应还款金额|已还款额|还款总额|消费总额|账单总额|还款金额合计|信用额度|可用额度|余额合计)|(?:本期|本页|上期|人民币)(?:交易|消费|还款|支出|收入|费用)?(?:合计|小计)|温馨提示|说明[:：]|第\d+页)/;
const header = /^(?:交易日期?|记账日期?|入账日期?|交易明细|交易记录|交易详情|交易及入账日)/;
const nonTxSection = /^(?:分期记录|分期明细|分期汇总|分期类型分期序号)/;
const txSection = /^(?:交易明细|交易记录|交易详情|●?(?:消费|还款|退货|退款|费用|分期))$/;
const cardText = line => line.map(p => p.text.trim()).join(" ")
  .replace(/[０-９＋－／．]/g, ch => ch.normalize("NFKC"))
  .replace(/[\u200b\u00ad]/g, "").replace(/[−–]/g, "-").trim();

// Stop at the table so a counterparty cannot become the issuing bank.
export function statementIdentity(lines, previous = {}) {
  const result = {...previous};
  for (const cells of lines.slice(0, 16)) {
    const text = cardText(cells).normalize("NFKC");
    const compact = text.replace(/\s/g, "");
    if (start.test(text) || /^\d{4}[-./年]?\d{1,2}[-./月]?\d{1,2}/.test(compact) ||
        /(?:日期|交易日|时间).*(?:金额|支出|收入)/.test(compact)) break;
    const bank = compact.match(/^(?:银行名称:?)?([\p{Script=Han}]{1,14}?银行)/u);
    const card = text.match(/(?:^|银行|信用卡|[\s,;:])(?:卡号(?:后四位|尾号)?|尾号|末四位|账号|card\s*(?:number|no\.?))\s*:?\s*((?:[\d*Xx-]\s*){4,30})/i);
    if (bank) result.bank = bank[1];
    if (card) result.tail = card[1].replace(/\D/g,"").slice(-4);
  }
  return result;
}

// Only join adjacent, horizontally disjoint fragments. Adjacent statement
// rows overlap in x, so raising the general PDF row tolerance isn't needed.
function alignedLines(lines) {
  const out = [];
  for (const cells of lines) {
    if (!cells.length) continue;
    const last = out.at(-1);
    const p = cells[0];
    if (last && Math.abs(last.y - p.y) <= Math.min(last.h, p.h) * .9 &&
        (p.x >= last.cells.at(-1).x + last.cells.at(-1).w ||
         last.cells[0].x >= cells.at(-1).x + cells.at(-1).w)) {
      last.cells = last.cells.concat(cells).sort((a,b) => a.x - b.x);
    } else {
      out.push({cells, y: p.y, h: p.h});
    }
  }
  return out.map(({cells, y, h}) => ({text: cardText(cells), x: cells[0].x, y, h}));
}

function normalizeStart(text) {
  // Some issuers prepend a line number. Only strip it before a complete
  // date/date/suffix sequence. Keep digits and punctuation in names intact.
  const numbered = text.replace(/^\d{1,4}[.、)]?\s+(?=\d{6}\s*\d{6}\s*\d{4}(?:\D|$))/, "");
  if (start.test(numbered)) return numbered;
  return numbered.replace(/^((?:\d\s*){12})(?:\*+\s*)?((?:\d\s*){4})(?=[^\d]|$)/,
    (_, dates, tail) => dates.replace(/\s/g, "") + tail.replace(/\s/g, ""));
}

function physicalRows(lines) {
  const rows = alignedLines(lines);
  const result = [];
  let skipSection = false;
  for (let i = 0; i < rows.length; i++) {
    const row = rows[i];
    const label = row.text.replace(/\s/g, "");
    if (nonTxSection.test(label)) {
      skipSection = true;
      result.push({boundary: true});
      continue;
    }
    if (skipSection) {
      if (header.test(label) || txSection.test(label)) {
        skipSection = false;
        result.push({boundary: true});
      }
      continue;
    }
    if (summary.test(label) || header.test(label)) {
      result.push({boundary: true});
      continue;
    }
    // Consecutive fragments can hold the first date, second date or card
    // suffix on their own. Require all 16 digits before consuming them.
    if (/^\d{6}(?:\d{6})?$/.test(label)) {
      for (let n = i + 1; n <= i + 2 && n < rows.length; n++) {
        if (start.test(rows[n].text)) break;
        const joined = normalizeStart(rows.slice(i, n + 1).map(r => r.text).join(" "));
        if (start.test(joined)) { row.text = joined; i = n; break; }
        if (!/^\d{6}$/.test(rows[n].text)) break;
      }
    }
    row.text = normalizeStart(row.text);
    result.push(row);
  }
  return result;
}

export function inspectCardPage(lines) {
  const rows = [];
  let current;
  for (const part of physicalRows(lines)) {
    if (part.boundary) { current = null; continue; }
    const {text, x, y, h} = part;
    if (!text) continue;
    if (start.test(text)) {
      current = {text, x, y, h};
      rows.push(current);
      continue;
    }
    const match = current?.text.match(pair);
    if (current && !match) {
      if (current.text.length + text.length > 131072) throw new Error("信用卡交易行过长，请检查文件排版。");
      if (money.test(current.text) && pair.test(text)) {
        // A partial row followed by two fresh amounts needs human review.
        rows.push({text});
        current = null;
        continue;
      }
      const gap = /^[+\-\d]/.test(text) || start.exec(current.text)?.[0] === current.text;
      current.text += (gap ? " " : "") + text;
      current.y = y;
    } else if (money.test(text)) {
      rows.push({text});
      current = null;
    } else if (match && x > current.x + current.h * 5 && current.y - y < current.h * 1.7) {
      // Wrapped name on the line below the amounts.
      current.text = current.text.slice(0, match.index).trimEnd() + text + " " + match[0];
      current.y = y;
    } else {
      current = null;
    }
  }
  // A lone "amount/CNY" is also common on ordinary debit statements.
  if (!rows.some(row => pair.test(row.text) ||
      (start.test(row.text) && (money.test(row.text) || /网上消费|网络消费|消费退款/.test(row.text))))) return null;
  const records = [], issues = [];
  for (const {text} of rows) {
    if (completeCardRow(text)) records.push(text);
    else issues.push(text);
  }
  return {records, issues};
}

function completeCardRow(text) {
  const prefix = start.exec(text);
  const amounts = text.match(pair);
  if (!prefix || !amounts) return false;
  const label = text.slice(prefix[0].length, amounts.index).trim();
  return !!label && !money.test(label);
}

export function cardPage(lines) {
  const result = inspectCardPage(lines);
  if (result?.issues.length) throw new Error("信用卡明细需要核对。");
  return result?.records || null;
}

// Require an explicit decision for each unresolved amount. Never invent dates
// or ask the user to type the other transactions on the same page again.
export async function reviewCardRows(page, lines, label, {records, issues}) {
  const get = id => document.getElementById(id);
  const dialog = get("card-check");
  const original = get("card-page");
  const list = get("card-issues");
  const details = dialog.querySelector("details");
  get("card-status").textContent = label + tr("，已识别 ") + records.length + tr(" 笔，另有 ") + issues.length + tr(" 行需要核对。");
  get("card-text").textContent = lines.map(cardText).join("\n");
  try {
    const {pageImage} = await import("./image-import.mjs");
    original.replaceChildren(await pageImage(page));
  } catch {
    original.textContent = tr("无法显示原页，请对照下方文字或原文件核对。");
    details.open = true;
  }
  const fields = issues.map((text, i) => {
    const field = document.createElement("fieldset");
    const legend = document.createElement("legend");
    legend.textContent = tr("待核对行 ") + (i + 1);
    const input = document.createElement("textarea");
    input.value = text;
    input.setAttribute("aria-label", legend.textContent);
    input.setAttribute("aria-describedby", "card-format card-example");
    input.autocomplete = "off";
    input.spellcheck = false;
    input.oninput = () => input.setCustomValidity("");
    const skip = document.createElement("input");
    skip.type = "checkbox";
    skip.onchange = () => { input.disabled = skip.checked; input.setCustomValidity(""); };
    const caption = document.createElement("label");
    caption.append(skip, tr("已核对为非交易行，忽略此行"));
    field.append(legend, input, caption);
    list.append(field);
    return {input, skip};
  });
  try {
    const result = await new Promise(resolve => {
      dialog.onclose = () => resolve(null);
      get("card-cancel").onclick = () => dialog.close();
      get("card-continue").onclick = () => {
        const corrected = [];
        for (const {input, skip} of fields) {
          if (skip.checked) continue;
          const row = normalizeStart(cardText([{text: input.value.replace(/\s+/g," ")}]));
          if (!completeCardRow(row)) {
            input.setCustomValidity(tr("请按示例补齐两列日期、卡号末四位、交易类型和两列金额。"));
            input.reportValidity();
            return;
          }
          corrected.push(row);
        }
        resolve(records.concat(corrected));
        dialog.close();
      };
      dialog.showModal();
    });
    if (!result) throw new Error("已取消核对信用卡明细。");
    return result;
  } finally {
    original.replaceChildren();
    list.replaceChildren();
    details.open = false;
    get("card-text").textContent = "";
    dialog.onclose = get("card-cancel").onclick = get("card-continue").onclick = null;
  }
}
