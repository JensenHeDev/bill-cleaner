"use strict";

const $ = selector => document.querySelector(selector);
const drop = $("#drop");
const picker = $("#files");
const files = [];
const accountLabels = new WeakMap();
let busy = false;
let historyItems = [];
let shown = 5;

function problem(message) {
  $("#problem").textContent = message;
  $("#problem").hidden = !message;
  if (message) $("#problem").focus();
}

function size(bytes) {
  return bytes < 1024 ? bytes + " B" : bytes < 1048576 ?
    (bytes / 1024).toFixed(1) + " KiB" : (bytes / 1048576).toFixed(1) + " MiB";
}

function element(tag, text, className) {
  const node = document.createElement(tag);
  node.textContent = text;
  if (className) node.className = className;
  return node;
}

function renderFiles() {
  const total = files.reduce((n, item) => n + item.size, 0);
  $("#selection").hidden = !files.length;
  $("#count").textContent = tr("已选 {0} 个文件 · {1}", files.length, size(total));
  $("#clean").disabled = !files.length || busy;
  $(".choose").textContent = files.length ? tr("继续添加") : tr("选择文件");
  $("#list").replaceChildren(...files.map((file, i) => {
    const row = document.createElement("li");
    const ext = file.name.match(/\.([a-z0-9]{1,5})$/i)?.[1].toLowerCase() || tr("文件");
    const remove = element("button", "×");
    remove.setAttribute("aria-label", tr("移除 ") + file.name);
    remove.onclick = () => {
      accountLabels.delete(file);
      files.splice(i, 1);
      problem("");
      renderFiles();
      ($("#list button") || drop).focus();
    };
    const account = document.createElement("input");
    account.type = "text";
    account.className = "file-account";
    account.setAttribute("aria-label", file.name + tr(" 的账户标签（选填）"));
    account.autocomplete = "off";
    account.value = accountLabels.get(file) || "";
    account.placeholder = tr("账户标签（选填）");
    account.oninput = () => accountLabels.set(file, account.value);
    row.append(element("span", ext.toUpperCase(), "format-" + ext), element("span", file.name, "name"),
      element("span", size(file.size), "size"), account, remove);
    return row;
  }));
}

function addFiles(incoming) {
  if (busy) return;
  const next = files.slice();
  let skipped = false;
  for (const file of incoming) {
    if (!file.size) {
      problem(tr("第 {0} 个文件", next.length + 1) + tr("为空，请选择含有交易明细的文件。"));
      return;
    }
    if (next.some(f => f.name === file.name && f.size === file.size && f.lastModified === file.lastModified)) {
      skipped = true;
      continue;
    }
    next.push(file);
  }
  if (next.length > 32 || next.reduce((n, file) => n + file.size, 0) > 64 * 1024 * 1024) {
    problem(tr("本次添加超出限制。每批最多 32 个文件，合计 64 MiB，请分批导入。"));
    return;
  }
  files.splice(0, files.length, ...next);
  renderFiles();
  problem(skipped ? tr("已跳过名称、大小和修改时间均相同的文件。如需同时导入，请先重命名。") : "");
}

drop.onclick = () => picker.click();
picker.onchange = () => {
  addFiles(picker.files);
  picker.value = "";
};
for (const type of ["dragover", "drop"]) {
  document.addEventListener(type, event => event.preventDefault());
}
drop.ondragover = event => {
  event.dataTransfer.dropEffect = "copy";
  drop.classList.add("drag");
};
drop.ondragleave = event => {
  if (!drop.contains(event.relatedTarget)) drop.classList.remove("drag");
};
drop.ondrop = event => {
  drop.classList.remove("drag");
  addFiles(event.dataTransfer.files);
};
$("#clear").onclick = () => {
  files.length = 0;
  problem("");
  renderFiles();
  drop.focus();
};

function askPassword(index, retry) {
  return new Promise(resolve => {
    const dialog = $("#pdf-password");
    const input = $("#pdf-key");
    $("#password-prompt").textContent = tr("第 {0} 个文件", index) +
      (retry ? tr("的打开密码有误，请重新输入。") : tr("需要密码才能读取。"));
    input.setAttribute("aria-invalid", String(retry));
    input.value = "";
    dialog.returnValue = "";
    dialog.onclose = () => {
      const value = dialog.returnValue === "open" ? input.value : "";
      input.value = "";
      resolve(value);
    };
    $("#pdf-read").onclick = () => { if (input.value) dialog.close("open"); else input.focus(); };
    $("#pdf-cancel").onclick = () => dialog.close();
    input.onkeydown = event => {
      if (event.key === "Enter" && !event.isComposing) $("#pdf-read").click();
    };
    dialog.showModal();
    input.focus();
  });
}

async function prepareFiles() {
  const form = new FormData();
  let bytes = 0;
  for (const [i, file] of files.entries()) {
    let statement = file;
    const index = i + 1;
    const prefix = new Uint8Array(await file.slice(0, 1024).arrayBuffer());
    const head = new TextDecoder().decode(prefix);
    const signature = String.fromCharCode(...prefix.subarray(0, 12));
    if (head.trimStart().startsWith("%PDF-")) {
      $("#hint").textContent = tr("正在读取第 ") + index + tr(" 个文件…");
      const { pdfStatement } = await import("/statement-pdf.mjs");
      try {
        statement = await pdfStatement(file, retry => askPassword(index, retry), (page, pages) => {
          $("#hint").textContent = tr("第 {0} 个文件 · 读取 PDF 第 {1} / {2} 页", index, page, pages);
        }, index);
      } catch (err) {
        throw new Error(tr("第 {0} 个文件", index) + tr("，") + uiMessage(err.message));
      }
    }
    if (/^(?:\x89PNG\r\n\x1a\n|\xff\xd8\xff|BM....\x00\x00\x00\x00|RIFF....WEBP|....ftypavif)/s.test(signature)) {
      $("#hint").textContent = tr("第 {0} 个文件", index) + tr(" · 正在识别图片…");
      const {imageStatement} = await import("/image-import.mjs");
      try {
        statement = await imageStatement(file, index);
      } catch (err) {
        const reason = err.message === "已取消核对图片。" ? tr(err.message) : tr("图片无法解码，请检查文件或另存为 PNG。");
        throw new Error(tr("第 {0} 个文件", index) + tr("，") + reason);
      }
    }
    bytes += statement.size;
    if (bytes > 64 * 1024 * 1024) throw new Error(tr("转换后的账单超过 64 MiB，请分批导入。"));
    // Preserve the original basename even when PDF conversion created a temporary CSV.
    const label = accountLabels.get(file)?.trim();
    if (label) form.append("account_label", label);
    form.append("files", statement, file.name);
  }
  return form;
}

async function start(path) {
  const importing = path === "/api/import";
  if (busy) return;
  busy = true;
  problem("");
  $("#hint").textContent = importing ? tr("正在本机读取并清洗账单…") : tr("正在打开报告…");
  $(".import-layout").inert = true;
  $("#language-settings").disabled = $("#exit").disabled = true;
  $("#clean").disabled = true;
  let message = tr("本机服务连接中断，请重新打开程序。");
  try {
    let body;
    if (importing) {
      try {
        body = await prepareFiles();
      } catch (err) {
        message = /^(?:[第转]|File [0-9]+|Converted statements)/.test(err.message) ? err.message : tr("无法在本机读取文件，请重新选择。");
        throw err;
      }
      $("#hint").textContent = tr("正在本机清洗账单…");
    }
    const response = await fetch(path, {method: "POST", headers: {"X-Bill-Cleaner": "local"}, body});
    if (!response.ok) {
      message = uiMessage((await response.text()).trim());
      throw new Error();
    }
    const result = await response.json();
    location.assign(result.url);
  } catch {
    busy = false;
    $(".import-layout").inert = false;
    $("#language-settings").disabled = $("#exit").disabled = false;
    $("#hint").textContent = tr("原始文件保持不变");
    $("#clean").disabled = !files.length;
    problem(message);
  }
}

$("#clean").onclick = () => start("/api/import");

const clearHistory = $("#clear-history");
const clearDialog = $("#clear-history-dialog");
const confirmClear = $("#confirm-clear-history");
const cancelClear = $("#cancel-clear-history");
const historyStatus = $("#history-status");
let confirmedIDs = [];

clearHistory.onclick = () => {
  if (busy || !historyItems.length) return;
  confirmedIDs = historyItems.map(item => item.id);
  $("#clear-history-scope").textContent = tr("将永久删除本机全部 ") + confirmedIDs.length +
    tr(" 批报告及对应的复核记录") + (confirmedIDs.length > shown ? tr("，包括尚未展开的报告") : "") + tr("。此操作无法撤销。");
  clearDialog.showModal();
};
cancelClear.onclick = () => clearDialog.close();
clearDialog.oncancel = event => { if (busy) event.preventDefault(); };
confirmClear.onclick = async () => {
  if (busy || !clearDialog.open || !confirmedIDs.length) return;
  busy = true;
  confirmClear.disabled = cancelClear.disabled = $("#language-settings").disabled = $("#exit").disabled = true;
  confirmClear.textContent = tr("正在清空…");
  let message = tr("无法确认清空结果，请检查本地报告列表。");
  let success = false;
  try {
    const response = await fetch("/api/history/clear", {
      method: "POST",
      headers: {"X-Bill-Cleaner": "local", "Content-Type": "application/json"},
      body: JSON.stringify({ids: confirmedIDs, confirm: true})
    });
    if (response.ok) {
      const result = await response.json();
      message = tr("已清空 ") + result.cleared + tr(" 批本地账单和复核记录。");
      success = true;
    } else {
      message = uiMessage((await response.text()).trim()) || message;
    }
  } catch {
    // A lost response can follow a successful delete. Never retry automatically.
  }
  confirmedIDs = [];
  shown = 5;
  await loadHistory();
  busy = false;
  confirmClear.disabled = cancelClear.disabled = $("#language-settings").disabled = $("#exit").disabled = false;
  confirmClear.textContent = tr("确认清空");
  clearDialog.close();
  historyStatus.classList.toggle("failure", !success);
  historyStatus.textContent = message;
  historyStatus.hidden = false;
  historyStatus.focus();
};

function historyList() {
  clearHistory.disabled = !historyItems.length;
  $("#history-note").textContent = historyItems.length ?
    tr("共 ") + historyItems.length + tr(" 批，按导入时间排列。") : tr("清洗后，报告会自动保存在这台电脑上。");
  $("#history").replaceChildren(...historyItems.slice(0, shown).map(item => {
    const open = document.createElement("button");
    open.append(element("time", item.time), element("span", tr("继续复核")));
    open.onclick = () => start("/api/open/" + item.id);
    return open;
  }));
  $("#more").hidden = shown >= historyItems.length;
}
$("#more").onclick = () => { shown += 10; historyList(); };
async function loadHistory() {
  try {
    const response = await fetch("/api/history");
    if (!response.ok) throw new Error();
    historyItems = await response.json();
    historyList();
  } catch {
    historyItems = [];
    historyList();
    $("#history-note").textContent = tr("无法读取本地报告，请重新打开程序。");
  }
}
window.addEventListener("pageshow", event => { if (event.persisted) location.reload(); });
loadHistory();
