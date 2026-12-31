"use strict";

function annotation() {
  const unique = new Map();
  for (const raw of $("#tags").value.split(/[，,、;；]/)) {
    const tag = raw.trim();
    if (tag && !unique.has(tag.toLowerCase())) unique.set(tag.toLowerCase(), tag);
  }
  return {note: $("#note").value.trim(), tags: [...unique.values()]};
}

function tagPreview() {
  const {tags} = annotation();
  const error = tags.length > 16 || tags.some(t => [...t].length > 32) ? tr("最多 16 个标签，每个不超过 32 个字。") : "";
  $("#tags").setCustomValidity(error);
  $("#tag-preview").textContent = error || tags.map(t => "#" + t).join("　");
}
function resetAnnotation(row) {
  $("#note").value = row.note || "";
  $("#tags").value = (row.tags || []).join("、");
  tagPreview();
}
function annotationChanged(row) {
  const a = annotation();
  return a.note !== (row.note || "") || JSON.stringify(a.tags) !== JSON.stringify(row.tags || []);
}
$("#note").oninput = $("#tags").oninput = () => { tagPreview(); updateActions(); };

(() => {
  const dialog = $("#rules-dialog");
  const headers = {"Content-Type": "application/json", "X-Bill-Cleaner": "local"};
  const path = "/api/audit-rules";
  const word = $("#rule-word"), field = $("#rule-field"), category = $("#rule-category"), kind = $("#rule-kind");
  const status = $("#rule-status");
  const fromKind = $("#rule-from");
  fromKind.replaceChildren(new Option(tr("所有方向"), ""), ...Object.entries(directions).map(([key, label]) => new Option(label, key)));
  let rules = [], editing = -1, busy = false;
  for (const [select, map] of [[category, categories], [kind, directions]]) {
    select.replaceChildren(new Option(tr("保留导入值"), ""), ...Object.entries(map).map(([key, label]) => new Option(label, key)));
  }

  async function requestRules(next) {
    const options = next ? {method: "POST", body: JSON.stringify(next)} : {};
    const response = await fetch(path, {headers, ...options});
    if (!response.ok) throw new Error();
    return next || await response.json();
  }

  function edit(i) {
    editing = i;
    const r = rules[i];
    fromKind.value = r?.from_kind || "";
    field.value = r?.field || "exact";
    word.value = r?.keyword || "";
    kind.value = r?.kind || "";
    category.value = r?.category || "";
    $("#rule-cancel").hidden = !r;
    $("#rule-save").textContent = r ? tr("保存第 {0} 条修改", i + 1) : tr("添加并保存");
    if (r) word.focus();
  }

  function renderRules() {
    const list = $("#rule-list");
    list.replaceChildren(...rules.map((r, i) => {
      const li = document.createElement("li"), info = document.createElement("div");
      const condition = [...field.options].find(o => o.value === r.field).text;
      info.textContent = (i + 1) + ". " + (r.from_kind ? directions[r.from_kind] + " · " : "") + condition + "「" + r.keyword + "」";
      const target = document.createElement("small");
      target.textContent = [categories[r.category], directions[r.kind]].filter(Boolean).join(" · ");
      info.append(target);
      li.append(info);
      function action(label, handler) {
        const b = document.createElement("button");
        b.textContent = label;
        b.setAttribute("aria-label", label + tr("第 {0} 条规则", i + 1));
        b.onclick = handler;
        li.append(b);
      }
      if (i) action(tr("上移"), () => {
        const next = rules.slice();
        [next[i - 1], next[i]] = [next[i], next[i - 1]];
        storeRules(next);
      });
      action(tr("编辑"), () => edit(i));
      action(tr("删除"), () => confirmBatch(tr("删除这条规则？"), info.firstChild.textContent,
        tr("保存后不再用于新账单。重跑当前报告后，未锁定的交易会重新匹配。"), tr("确认删除"), () => storeRules(rules.filter((_, j) => j !== i))));
      return li;
    }));
    if (!rules.length) list.textContent = tr("还没有规则。也可以在交易详情里直接保存。");
  }

  function loading(value) {
    busy = value;
    $("#rule-editor").inert = $("#rule-list").inert = value;
    for (const id of ["rule-cancel","rule-save","rule-run","close-rules"]) $("#" + id).disabled = value;
  }
  dialog.oncancel = event => { if (busy) event.preventDefault(); };
  $("#close-rules").onclick = () => dialog.close();
  $("#rule-cancel").onclick = () => edit(-1);

  async function storeRules(next) {
    if (busy) return;
    if (next.length > 128) { status.textContent = tr("本机最多保存 128 条规则。"); return; }
    loading(true);
    try {
      rules = await requestRules(next);
      edit(-1);
      renderRules();
      status.textContent = tr("已保存到本机。重跑后更新当前报告。");
    } catch { status.textContent = tr("保存失败，请检查本机配置目录。"); }
    finally { loading(false); }
  }
  $("#open-rules").onclick = async () => {
    if (busy) return;
    loading(true);
    status.textContent = tr("正在读取本机规则…");
    $("#rule-list").replaceChildren();
    dialog.showModal();
    try {
      rules = await requestRules();
      edit(-1);
      renderRules();
      status.textContent = "";
      loading(false);
      word.focus({preventScroll: true});
    } catch {
      status.textContent = tr("无法读取规则，请检查本机配置文件。");
      busy = false;
      $("#close-rules").disabled = false;
    }
  };
  $("#rule-save").onclick = () => {
    if (!word.value.trim() || (!category.value && !kind.value)) {
      status.textContent = tr("请填写关键词，并选择分类或收支类型。");
      return;
    }
    const next = rules.slice();
    next[editing < 0 ? rules.length : editing] = {from_kind: fromKind.value, field: field.value, keyword: word.value.trim(), category: category.value, kind: kind.value};
    storeRules(next);
  };
  $("#make-rule").onclick = async event => {
    const row = data.items[index];
    const button = event.currentTarget;
    if (busy || !row) return;
    const rule = {from_kind: row.base_kind, field: row.merchant ? "exact" : "description", keyword: row.merchant || row.description,
      category: $("#category").value, kind: $("#edit-kind").value};
    const say = text => { if (data.items[index] === row) $("#rule-saved").textContent = text; };
    if ([...rule.keyword].length > 128) {say(tr("匹配内容超过 128 字，请在整理规则中选择较短的关键词。")); return;}
    busy = button.disabled = true;
    try {
      const existing = await requestRules();
      const next = existing.filter(r => !(r.from_kind === rule.from_kind && r.field === rule.field && r.keyword.toLowerCase().trim() === rule.keyword.toLowerCase()));
      await requestRules([rule, ...next]);
      say(tr("已保存为首条规则，仅对原方向为") + directions[rule.from_kind] + tr("的记录") + (row.merchant ? tr("按对方全名") : tr("按摘要包含")) + tr("匹配。此笔编辑仍需单独保存。"));
    } catch {say(tr("未保存，请检查本机配置或 128 条规则上限。"));}
    finally {busy = button.disabled = false;}
  };

  $("#rerun").onclick = $("#rule-run").onclick = () => {
    const revision = data.revision;
    const row = data.items[index];
    if (row && (annotationChanged(row) || row.kind !== $("#edit-kind").value || row.category !== $("#category").value)) {
      if (dialog.open) dialog.close();
      $("#status").textContent = tr("请先保存此笔修改或撤销选择，再重跑。");
      $("#status").scrollIntoView({block: "center"});
      return;
    }
    confirmBatch(tr("重跑整份报告？"), tr("按已保存的本机规则和本人、联系人全名重新整理，包含当前区间以外的交易。"),
      tr("保留手工修改、已确认和已排除记录。删除规则后，原自动结果恢复到导入值并重新匹配。重复与退款关联保持不变。"),
      tr("确认重跑"), () => {
        if (dialog.open) dialog.close();
        refresh(1, 0, {rerun: true, revision});
      });
  };
})();
