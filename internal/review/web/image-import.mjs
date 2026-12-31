const tr = globalThis.tr ?? (value => value);

import {groupLines, readPage, scanCandidates, statementCSV} from "./statement-pdf.mjs";

const $ = id => document.getElementById(id);

function draw(width, height) {
  const canvas = document.createElement("canvas");
  const scale = Math.min(3, 2800 / Math.max(width, height));
  canvas.width = Math.max(1, Math.floor(width * scale));
  canvas.height = Math.max(1, Math.floor(height * scale));
  const context = canvas.getContext("2d", {alpha: false});
  context.fillStyle = "white";
  context.fillRect(0, 0, canvas.width, canvas.height);
  return {canvas, context, scale};
}

export async function imageStatement(file, index) {
  const bitmap = await createImageBitmap(file);
  const {canvas, context} = draw(bitmap.width, bitmap.height);
  context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close();
  const rows = await checkScan(canvas, tr("第 {0} 个文件", index));
  return statementCSV(rows);
}

export async function pageImage(page) {
  const view = page.getViewport({scale: 1});
  const {canvas, context, scale} = draw(view.width, view.height);
  await page.render({canvasContext: context, viewport: page.getViewport({scale})}).promise;
  return canvas;
}

export async function scannedPage(page, label) {
  return checkScan(await pageImage(page), label);
}

async function recognize(canvas) {
  const blob = await new Promise(resolve => canvas.toBlob(resolve, "image/png"));
  if (!blob) return [];
  const res = await fetch("/api/ocr", {method: "POST", headers: {"X-Bill-Cleaner": "local"}, body: blob});
  if (!res.ok) return [];
  const words = await res.json();
  // Measure baselines in the same coordinate system as the PDF text layer.
  return groupLines(words.map(([str, x, y, width, height]) => ({
    str, width, height, transform: [1, 0, 0, 1, x, -y - height]
  })));
}

function addRow(row = []) {
  const fields = document.createElement("fieldset");
  const title = document.createElement("legend");
  title.textContent = tr("交易");
  fields.append(title);
  const values = [[row[0], row[1]].filter(Boolean).join(" "), row[2], row[3], row[4], row[5], row[9], row[6], row[10], row[12], row[13]];
  [tr("日期时间"), tr("金额（元）"), tr("收支方向"), tr("摘要"), tr("交易对方"), tr("账户或卡尾"), tr("流水号"), tr("原单号"), tr("交易场所"), tr("商户单号")].forEach((name, i) => {
    const label = document.createElement("label");
    label.textContent = name;
    const input = document.createElement(i === 2 ? "select" : "input");
    if (i === 2) {
      for (const option of ["支出", "收入", "退款", "转账"]) input.add(new Option(tr(option), option));
      const dir = values[i] || "";
      input.value = /^(借方?|支出|付|debit|expense)$/i.test(dir) ? "支出" :
        /^(贷方?|收入|收|credit|income)$/i.test(dir) ? "收入" : dir || (row[2]?.includes("-") ? "支出" : "");
      if (!input.value) {
        input.add(new Option(tr("请选择"), ""), 0);
        input.value = "";
      }
    } else {
      input.value = values[i] || "";
      if (i === 0) input.placeholder = "2026-01-02 12:30";
    }
    input.required = i < 3;
    input.autocomplete = "off";
    input.oninput = () => input.setCustomValidity("");
    label.append(input);
    fields.append(label);
  });
  const remove = document.createElement("button");
  remove.textContent = tr("删除此笔");
  remove.onclick = () => {
    fields.remove();
    $("scan-confirm").disabled = !$("scan-rows").childElementCount;
  };
  fields.append(remove);
  $("scan-rows").append(fields);
  $("scan-confirm").disabled = false;
  return fields;
}

// OCR can drop characters, minus signs or whole lines. Never submit a scan
// without placing both the source image and editable candidate rows in view.
async function checkScan(canvas, label) {
  const lines = await recognize(canvas).catch(() => []);
  const text = lines.map(line => line.map(cell => cell.text).join("\t")).join("\n");
  const dialog = $("image-check");
  $("original").replaceChildren(canvas);
  $("recognized").textContent = text || tr("没有识别到文字。");
  $("scan-source").value = /微信支付账单/.test(text) ? "wechat" : /支付宝账单/.test(text) ? "alipay" : "bank";
  let rows;
  try {
    rows = readPage(lines).rows;
  } catch {
    try { rows = scanCandidates(lines); } catch { rows = []; }
  }
  $("scan-status").textContent = label + (rows.length ? tr("，识别到 ") + rows.length + tr(" 笔候选交易。") :
    text ? tr("，无法可靠区分交易列。请参考原图和识别原文手动填写。") : tr("，本机未识别到文字。请对照原图填写，或取消后改用表格文件。"));
  $("scan-rows").replaceChildren();
  if (rows.length) rows.forEach(addRow); else addRow();
  const result = await new Promise(resolve => {
    dialog.onclose = () => resolve(null);
    $("scan-cancel").onclick = () => dialog.close();
    $("add-row").onclick = () => addRow().querySelector("input").focus();
    $("scan-confirm").onclick = () => {
      const checked = [];
      for (const group of $("scan-rows").children) {
        const fields = [...group.querySelectorAll("input,select")];
        const [date, amount, direction, summary, merchant, account, ref, original, venue, merchantRef] = fields.map(field => field.value.trim());
        const parts = date.match(/^(\d{4})[-./年]?(\d{1,2})[-./月]?(\d{1,2})日?(?:[ T](\d{1,2}):(\d{2})(?::(\d{2}))?)?$/);
        const [, y, m, d, h = 0, min = 0, sec = 0] = parts?.map(value => Number(value || 0)) || [];
        const validDate = parts && !/^\d{6,7}(?:$|[ T])/.test(date) && m > 0 && m <= 12 && d > 0 && d <= new Date(y, m, 0).getDate() && h < 24 && min < 60 && sec < 60;
        fields[0].setCustomValidity(validDate ? "" : tr("请检查日期时间，例如 2026-01-02 12:30。"));
        const validAmount = /^[+-]?[¥￥]?(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d{1,2})?元?$/.test(amount) && /[1-9]/.test(amount);
        fields[1].setCustomValidity(validAmount ? "" : tr("请检查金额，保留至多两位小数。"));
        if (fields.some(field => !field.reportValidity())) return;
        const when = [y, m, d].join("-") + (parts[4] ? " " + [h, min, sec].map(n => String(n).padStart(2, "0")).join(":") : "");
        checked.push([when, "", amount, direction, summary, merchant, ref, "", "", account, original, $("scan-source").value, venue, merchantRef]);
      }
      dialog.close();
      resolve(checked);
    };
    dialog.showModal();
  });
  $("original").replaceChildren();
  $("scan-rows").replaceChildren();
  $("recognized").textContent = "";
  $("image-check").querySelector("details").open = false;
  if (!result) throw new Error("已取消核对图片。");
  return result;
}
