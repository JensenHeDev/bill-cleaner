"use strict";

function merchantEffect(delta) {
  const signed = (delta > 0 ? "+" : delta < 0 ? "−" : "") + Math.floor(Math.abs(delta) / 100) + "." + String(Math.abs(delta) % 100).padStart(2, "0");
  return (delta > 0 ? tr("立减金优惠净收益 ") : delta < 0 ? tr("手续费 ") : tr("无差额 ")) + signed + tr(" 元");
}

// One suggestion can appear on several rows. Commit only the two displayed
// fingerprints, or the income alone when reversing a payment.
function showOffset(row) {
  const peer = row.offset;
  const pair = row.merchant_pair;
  const single = $("#single-transfer");
  single.hidden = !!pair || row.excluded || !["expense","income"].includes(row.kind);
  single.onclick = () => confirmBatch(tr("只把此笔记为内部转账？"), [source(row), row.time, nameOf(row), money(row)].join(" · "),
    tr("仅修改此笔，不配对、不另计差额。"), tr("确认单笔转账"), () =>
      refresh(data.page, index, {revision: data.revision, ids: [row.fingerprint], kind: "transfer", confirm: true}));
  $("#offset-detail").hidden = !peer && !pair;
  if (!peer && !pair) return;
  const merchant = peer?.type === "merchant_difference";
  $("#refund-income").hidden = !!pair || merchant;
  $("#transfer-pair").textContent = pair ? tr("撤销商户抵消") : merchant ? tr("核对并抵消…") : tr("两笔转内部转账");
  $("#offset-title").textContent = pair ? tr("已确认商户抵消") : merchant ? tr("立减金/商户差额候选") : tr("可抵消 · ");
  if (pair || merchant) {
    const delta = (pair || peer).delta_cents;
    const effect = merchantEffect(delta);
    const leg = t => [source(t), t.time, nameOf(t), currency(t.amount), t.merchant && t.description].filter(Boolean).join(" · ");
    const out = row.base_kind === "expense";
    const summary = pair ? tr("原") + directions[row.base_kind] + " · " + leg(row) :
      tr("付款 → ") + leg(out ? row : peer) + tr("\n到账 ← ") + leg(out ? peer : row);
    $("#offset-peer").textContent = effect;
    $("#offset-time").textContent = summary;
    $("#offset-hint").textContent = pair ? tr("已锁定整组。请先撤销再单独修改。") : tr(peer.hint);
    const decision = {revision: data.revision, delta_cents: delta, confirm: true, undo: !!pair,
      expense_id: pair ? (out ? row.fingerprint : pair.peer) : peer.expense_id,
      income_id: pair ? (out ? pair.peer : row.fingerprint) : peer.income_id,
      from: from.value, to: to.value};
    if (pair?.payments?.length) {
      decision.expense_ids = pair.payments;
      delete decision.expense_id;
    }
    $("#transfer-pair").onclick = () => confirmBatch(pair ? tr("撤销整组抵消？") : tr("确认商户差额？"), summary,
      pair ? tr("恢复整组原始收支与复核状态，取消") + effect : tr("原金额转为内部转账，到账日只计一次") + effect,
      pair ? tr("确认撤销") : tr("确认抵消"), () => refresh(data.page, index, decision));
    return;
  }
  const expense = row.kind === "expense" ? row : peer;
  const income = row.kind === "income" ? row : peer;
  $("#offset-peer").textContent = tr("另一笔") + directions[peer.kind] + " · " + nameOf(peer) + "  " + money(peer);
  $("#offset-time").textContent = peer.time + " · " + source(peer) +
    (peer.merchant && peer.description ? " · " + peer.description : "");
  const cents = value => BigInt(value.replace(".", ""));
  const diff = cents(expense.amount) - cents(income.amount);
  const magnitude = (diff < 0n ? -diff : diff).toString().padStart(3, "0");
  const delta = magnitude.slice(0, -2) + "." + magnitude.slice(-2);
  const stamp = item => Date.parse(item.time.replace(" ", "T") + "+08:00");
  const comparison = distance({difference: delta, gap_seconds: Math.abs(stamp(row) - stamp(peer)) / 1000});
  $("#offset-hint").textContent = comparison + tr("。") + tr(peer.hint) + tr("转退款只改收入，按「") + categories[expense.category] + tr("」冲减消费。");
  const summary = nameOf(expense) + " " + money(expense) + tr(" 与 ") + nameOf(income) + " " + money(income) + tr("，") + comparison + tr("。");
  $("#transfer-pair").onclick = () => confirmBatch(tr("将两笔记为内部转账？"), summary,
    tr("两笔都会移出收入和消费。区间净结余") + (diff === 0n ? tr("不变。") : (diff > 0n ? tr("增加 ") : tr("减少 ")) + currency(delta) + tr("。")),
    tr("确认两笔互转"), () => refresh(data.page, index, {
      revision: data.revision, ids: [row.fingerprint, peer.fingerprint], kind: "transfer", confirm: true
    }));
  $("#refund-income").onclick = () => confirmBatch(tr("将这笔收入改为退款？"), summary,
    tr("只修改收入，按「") + categories[expense.category] + tr("」冲减消费，不新增自动退款关联。"), tr("确认转为退款"),
    () => refresh(data.page, index, {
      revision: data.revision, ids: [income.fingerprint], category: expense.category, kind: "refund", confirm: true
    }));
}

// Checkboxes select individual rows, never hidden partners or other pages.
function selectableRow(button, row) {
  const wrapper = document.createElement("div");
  wrapper.className = "selectable";
  const label = document.createElement("label");
  const box = document.createElement("input");
  box.type = "checkbox";
  box.value = row.fingerprint;
  box.setAttribute("aria-label", tr("选择") + nameOf(row) + " " + row.time + " " + money(row));
  box.onchange = () => {
    const rows = selectedRows();
    $("#selection").hidden = !rows.length;
    $("#selected-count").textContent = tr("已选 {0} 笔", rows.length);
    $("#refund-selected").disabled = !rows.some(item => item.kind === "income");
  };
  label.append(box);
  wrapper.append(label, button);
  return wrapper;
}

function selectedRows() {
  const ids = new Set(Array.from(document.querySelectorAll("#rows input:checked"), box => box.value));
  return data.items.filter(row => ids.has(row.fingerprint));
}

function applySelection(kind) {
  const rows = selectedRows().filter(row => kind === "transfer" || row.kind === "income");
  if (!rows.length) return;
  const ids = rows.map(row => row.fingerprint);
  const description = kind === "transfer" ? tr("已勾选的 ") : tr("已勾选的收入共 ");
  const decision = {revision: data.revision, ids, kind, confirm: true};
  confirmBatch(tr("批量抵消"), description + itemCount(ids.length, " 笔将转为") + directions[kind] + tr("。"),
    tr("保留各笔原分类，同时确认其中的待复核项。未勾选的配对交易不会修改。"),
    tr("确认修改 ") + itemCount(ids.length), () => refresh(data.page, index, decision));
}
$("#transfer-selected").onclick = () => applySelection("transfer");
$("#refund-selected").onclick = () => applySelection("refund");

(() => {
  const dialog = $("#lists-dialog");
  const scope = $("#list-scope");
  const broader = $("#match-more");
  const status = $("#lists-status");
  const apply = $("#apply-lists");
  const save = $("#save-lists");
  const preview = $("#preview");
  const headers = {"X-Bill-Cleaner": "local", "Content-Type": "application/json"};
  const settings = "/api/transfer-lists";
  const merchantPath = "api/merchant-aliases";
  const merchantNames = $("#merchant-names");
  const merchantStatus = $("#merchant-status");
  const saveMerchants = $("#save-merchants");
  saveMerchants.onclick = async () => {
    saving = true;
    busy(true);
    $("#close-lists").disabled = true;
    merchantStatus.textContent = tr("正在保存…");
    clearTimeout(timer);
    controller?.abort();
    selection = null;
    try {
      const response = await fetch(merchantPath, {method:"POST", headers, body:JSON.stringify({merchants:merchantNames.value})});
      if (!response.ok) {
        merchantStatus.textContent = response.status === 400 ? tr("请核对全名和限定条件。全名最多 64 字，标识 2 至 64 字，同名条件须一致，最多 256 项。") : tr("未能保存，请检查写入权限。");
        return;
      }
      await refresh(data.page, index);
      update(0);
      merchantStatus.textContent = tr("商户名单已保存，未改账。请在「可抵消 · 商户组合」中核对。");
    } catch {
      merchantStatus.textContent = tr("未能确定保存结果，请重新打开名单核对。");
    } finally {
      saving = false;
      busy(false);
      $("#close-lists").disabled = false;
      saveMerchants.focus();
    }
  };
  const groups = [
    {key: "self", input: $("#self-names"), tags: $("#self-tags"), add: $("#add-self"), names: []},
    {key: "contacts", input: $("#contact-names"), tags: $("#contact-tags"), add: $("#add-contact"), names: []}
  ];
  const split = text => [...new Map(text.split(/[，,、;；\t\r\n]/).map(s => s.trim()).filter(Boolean)
    .map(name => [name.toLowerCase(), name])).values()];
  const values = group => split([...group.names, group.input.value].join("\n"));
  let session = 0, timer, controller, opener, selection, suggestions = [], saving = false;

  function busy(value) {
    $("#list-editor").inert = $("#preview-pages").inert = scope.disabled = save.disabled = value;
    apply.disabled = value || !selection;
  }

  function action(label, hint, handler) {
    const button = document.createElement("button");
    button.textContent = label;
    button.setAttribute("aria-label", hint);
    button.onclick = handler;
    return button;
  }

  function renderEditor() {
    const selected = new Set();
    for (const group of groups) {
      group.tags.replaceChildren(...group.names.map(name => {
        selected.add(name.toLowerCase());
        return action(name + " ×", tr("移除 ") + name, () => {
          group.names = group.names.filter(n => n !== name);
          renderEditor();
          group.input.focus();
          update(0);
        });
      }));
    }
    const list = $("#suggestions");
    const available = suggestions.filter(s => !selected.has(s.name.toLowerCase()));
    list.replaceChildren(...available.map(s => {
      const row = document.createElement("div");
      const info = document.createElement("span");
      info.textContent = s.name;
      const counts = document.createElement("small");
      counts.textContent = tr("收入 ") + s.incoming + tr(" 笔 · 支出 ") + itemCount(s.outgoing) + (s.transfer_hint ? tr(" · 有转账线索") : "");
      info.append(counts);
      row.append(info, ...groups.map((group, i) => {
        const label = i ? tr("联系人") : tr("本人");
        return action("+ " + label, tr("将") + s.name + tr("加入") + label, () => add(group, s.name));
      }));
      return row;
    }));
    if (!available.length) list.textContent = tr("暂无更多建议，可在下方添加名称。");
  }

  function add(group, name = "") {
    group.names = split([...values(group), name].join("\n"));
    group.input.value = "";
    if (scope.value !== "both" && scope.value !== group.key) scope.value = group.key;
    renderEditor();
    group.input.focus({preventScroll: true});
    update(0);
  }

  function showMatches(result, names, exact) {
    preview.textContent = tr("共命中 ") + result.total_count + tr(" 笔 · 已转账 ") + result.transfer_count + tr(" 笔 · 待处理 ") + itemCount(result.matched_count);
    $("#preview-sum").textContent = result.matched_count ?
      tr("待处理净额 ") + currency(result.net_balance) + tr("（收入 ") + currency(result.income) + tr("，支出 ") + currency(result.expense) +
      tr("）") + (result.confirmed_count ? tr("，含已复核 ") + itemCount(result.confirmed_count) : "") :
      result.total_count ? tr("命中的记录均已是内部转账，无需重复应用。") : tr("没有匹配的往来。请核对名称，或尝试扩大匹配。");
    if (!result.matched_count) return;
    const list = $("#preview-rows");
    list.replaceChildren(...result.items.map(row => {
      const item = document.createElement("li");
      const identity = document.createElement("span");
      identity.textContent = nameOf(row) + (row.confirmed ? tr(" · 已复核") : "");
      const detail = document.createElement("small");
      detail.textContent = [row.time.slice(0, 16), source(row), row.merchant && row.description].filter(Boolean).join(" · ");
      identity.append(detail);
      const amount = document.createElement("strong");
      amount.classList.toggle("credit", row.kind === "income");
      amount.textContent = money(row);
      item.append(identity, amount);
      return item;
    }));
    $("#preview-detail").hidden = false;
    list.scrollTop = 0;
    $("#preview-pages").hidden = result.pages <= 1;
    $("#preview-pages span").textContent = result.page + " / " + result.pages;
    $("#preview-prev").disabled = result.page === 1;
    $("#preview-next").disabled = result.page === result.pages;
    $("#preview-prev").onclick = () => update(0, result.page - 1);
    $("#preview-next").onclick = () => update(0, result.page + 1);
    selection = {names, exact, revision: result.revision, expected: result.matched_count, apply: true};
    apply.textContent = tr("应用互转 · ") + itemCount(result.matched_count);
    apply.disabled = saving;
  }

  function update(delay = 250, page = 1) {
    clearTimeout(timer);
    controller?.abort();
    selection = null;
    status.textContent = $("#preview-sum").textContent = "";
    apply.disabled = true;
    apply.textContent = tr("应用互转名单");
    $("#preview-detail").hidden = true;
    const names = split(groups.filter(g => scope.value === "both" || scope.value === g.key).flatMap(values).join("\n"));
    const exact = !broader.checked;
    save.disabled = groups.some(group => values(group).join("\n").length > 4096 || values(group).length > 256);
    if (save.disabled || names.length > 256) {
      preview.textContent = tr("每组最多 4096 个字符，单次匹配最多 256 个名称。请减少名称或分组预览。");
      return;
    }
    if (!names.length) {
      preview.textContent = tr("从建议中选取或添加名称即可查看待处理收支。");
      return;
    }
    const request = controller = new AbortController();
    preview.textContent = tr("正在匹配整份报告…");
    timer = setTimeout(async () => {
      try {
        const response = await fetch("api/reviews/contacts", {
          method: "POST", headers, body: JSON.stringify({names: names.join("\n"), exact, page}), signal: request.signal
        });
        if (!response.ok) throw new Error();
        const result = await response.json();
        if (!request.signal.aborted) showMatches(result, names.join("\n"), exact);
      } catch {
        if (!request.signal.aborted) preview.textContent = tr("预览失败，请检查本地服务。");
      }
    }, delay);
  }

  async function openLists(button, party = "") {
    const id = ++session;
    opener = button;
    merchantNames.value = merchantStatus.textContent = "";
    saveMerchants.disabled = true;
    selection = null;
    scope.value = party ? "contacts" : "both";
    broader.checked = false;
    status.textContent = $("#preview-sum").textContent = "";
    $("#preview-detail").hidden = true;
    preview.textContent = tr("正在读取本机名单…");
    busy(true);
    dialog.showModal();
    dialog.scrollTop = 0;
    try {
      const response = await fetch(settings, {headers});
      if (!response.ok) throw new Error();
      const lists = await response.json();
      const aliases = await fetch(merchantPath, {headers});
      const config = aliases.ok ? await aliases.json() : null;
      if (id !== session) return;
      merchantNames.value = config?.merchants || "";
      saveMerchants.disabled = !config;
      if (!config) merchantStatus.textContent = tr("商户名单暂不可用。");
      for (const group of groups) group.names = split(lists[group.key]);
      if (party) {
        const found = groups.find(g => g.names.some(n => n.toLowerCase() === party.toLowerCase()));
        if (found) scope.value = found.key;
        else groups[1].names.push(party);
      }
      renderEditor();
      busy(false);
      groups[scope.value === "contacts" ? 1 : 0].input.focus({preventScroll: true});
      update(0);
    } catch {
      if (id === session) preview.textContent = tr("无法读取本机名单，请检查配置文件与本地服务。");
      return;
    }
    try {
      const response = await fetch("api/reviews/suggestions");
      if (!response.ok) throw new Error();
      const result = await response.json();
      if (id !== session) return;
      suggestions = result;
      renderEditor();
    } catch {
      if (id === session) $("#suggestions").textContent = tr("建议暂不可用，仍可手动添加。");
    }
  }

  async function persist(decision) {
    saving = true;
    busy(true);
    $("#close-lists").disabled = true;
    status.textContent = tr("正在保存名单…");
    try {
      const lists = Object.fromEntries(groups.map(g => [g.key, values(g).join("\n")]));
      const response = await fetch(settings, {method: "POST", headers, body: JSON.stringify(lists)});
      if (!response.ok) throw new Error();
      if (decision) {
        dialog.close();
        refresh(1, 0, decision);
      } else {
        for (const g of groups) { g.names = values(g); g.input.value = ""; }
        renderEditor();
        status.textContent = tr("名单已保存到本机，报告未修改。");
      }
    } catch {
      status.textContent = tr("名单保存失败，报告未修改。请检查本机写入权限。");
    } finally {
      saving = false;
      busy(false);
      $("#close-lists").disabled = false;
      if (dialog.open) (decision ? apply : save).focus();
    }
  }

  for (const g of groups) {
    g.input.oninput = event => { if (!event.isComposing) update(); };
    g.input.oncompositionend = () => update();
    g.input.onkeydown = event => {
      if (!event.isComposing && ["Enter", ",", "，", "、", ";", "；"].includes(event.key)) {
        event.preventDefault();
        add(g);
      }
    };
    g.input.onpaste = event => {
      const text = event.clipboardData.getData("text");
      if (!/[，,、;；\t\r\n]/.test(text)) return;
      event.preventDefault();
      add(g, text);
    };
    g.add.onclick = () => add(g);
  }
  $("#open-lists").onclick = event => openLists(event.currentTarget);
  $("#add-party").onclick = event => openLists(event.currentTarget, data.items[index].merchant);
  scope.onchange = broader.onchange = () => update(0);
  save.onclick = () => persist(null);
  apply.onclick = () => {
    const decision = selection;
    if (!decision) return;
    confirmBatch(tr("确认应用互转名单？"), preview.textContent + tr("。") + $("#preview-sum").textContent,
      (decision.exact ? tr("按交易对方全名匹配。") : tr("包含对方或摘要部分匹配，请仔细核实。")) +
      tr("将保存名单，把整份报告中所有预览页的待处理收支改为内部转账。已转账记录不变。"),
      tr("确认处理 ") + itemCount(decision.expected), () => persist(decision));
  };
  $("#close-lists").onclick = () => dialog.close();
  dialog.oncancel = event => { if (saving) event.preventDefault(); };
  dialog.onclose = () => {
    clearTimeout(timer);
    controller?.abort();
    session++;
    selection = null;
    suggestions = [];
    for (const g of groups) { g.input.value = ""; g.names = []; g.tags.replaceChildren(); }
    $("#preview-rows").replaceChildren();
    $("#suggestions").replaceChildren();
    opener?.focus({preventScroll: true});
  };
})();
