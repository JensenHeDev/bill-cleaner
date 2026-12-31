"use strict";

(() => {
  const dialog = $("#settlements-dialog");
  const results = $("#settlements-results");
  const status = $("#settlements-status");
  const choice = $("#settlements-choice");
  const checked = $("#settlements-checked");
  const confirm = $("#settlements-confirm");
  let request, draft, period, page, groups = [];

  function showGroup() {
    const group = groups[choice.selectedIndex];
    checked.checked = false;
    confirm.disabled = true;
    const effect = merchantEffect(group.decision.delta_cents);
    $("#settlements-total").textContent = tr("实付合计 ") + currency(group.total) + tr(" → 到账 ") +
      currency(group.receipt.amount) + " · " + effect;
    $("#settlements-conflict").hidden = !group.conflict;
    $("#settlements-evidence").textContent = tr("命中主体 ") + group.merchant + (group.criterion ?
      tr(" · 到账条件 ") + group.criterion.split("|").join(tr(" 和 ")) : tr(" · 按商户全名与收款主体或结算线索匹配"));
    const leg = (row, role) => {
      const item = document.createElement("li");
      const amount = document.createElement("strong");
      amount.textContent = currency(row.amount);
      const detail = document.createElement("small");
      detail.textContent = [source(row), nameOf(row), row.merchant && row.description].filter(Boolean).join(" · ");
      item.append(role + " " + row.time, amount, detail);
      return item;
    };
    $("#settlements-legs").replaceChildren(...group.payments.map((p, i) => leg(p, tr("付款 ") + (i+1) + " →")),
      leg(group.receipt, tr("到账 ←")));
    $("#settlements-effect").textContent = tr("确认后，") + (group.payments.length + 1) + tr(" 笔本金转内部转账。") +
      (group.decision.delta_cents ? tr("到账减实付的差额仅在到账日计入「其他」一次。") : tr("无新增收支。")) + tr("整组净结余不变。");
  }

  async function load(number) {
    request?.abort();
    const controller = request = new AbortController();
    results.hidden = true;
    groups = [];
    status.textContent = tr("正在按当前日期范围查找组合…");
    try {
      const response = await fetch("api/reviews/settlements?" + period, {
        method: "POST", headers: {"Content-Type": "application/json"},
        body: JSON.stringify({draft, page: number}), signal: controller.signal
      });
      if (!response.ok) throw new Error();
      const result = await response.json();
      if (controller.signal.aborted) return;
      groups = result.groups;
      page = result.page;
      status.textContent = (draft === undefined ? "" : tr("仅预览草稿，未保存或改账。")) +
        (groups.length ? tr("当前区间共 ") + result.count + tr(" 组，每笔付款至到账 0 至 72 小时。") :
          tr("当前区间没有候选，请核对具体商户名称、到账条件及日期。")) +
        (result.limited ? tr("已达搜索上限，部分组合可能未列出。请缩小日期范围。") : "");
      if (!groups.length) return;
      $("#settlements-pages").hidden = result.pages <= 1;
      $("#settlements-page").textContent = page + " / " + result.pages;
      $("#settlements-prev").disabled = page === 1;
      $("#settlements-next").disabled = page === result.pages;
      choice.replaceChildren(...groups.map((g, i) => {
        const kind = g.withdrawal ? tr("商户提现") : g.payments.length > 1 ? tr("合并提现") : tr("商户自扫");
        return new Option((i+1) + ". " + kind + " · " + tr("付款 {0} 笔 → ", g.payments.length) +
          currency(g.receipt.amount) + (g.conflict ? tr(" · 有多解") : "") + " · " + g.merchant + " · " + g.receipt.time);
      }));
      $("#settlements-actions").hidden = draft !== undefined;
      showGroup();
      results.hidden = false;
      dialog.scrollTop = 0;
      choice.focus({preventScroll: true});
    } catch {
      if (!controller.signal.aborted) status.textContent = tr("无法读取候选。请核对日期、商户全名与限定条件，或重新打开报告。");
    }
  }

  function open(raw) {
    draft = raw;
    period = periodQuery();
    dialog.showModal();
    load(1);
  }
  $("#open-settlements").onclick = () => open();
  $("#preview-merchants").onclick = () => open($("#merchant-names").value);
  $("#close-settlements").onclick = () => dialog.close();
  dialog.onclose = () => {
    request?.abort();
    groups = [];
    choice.replaceChildren();
    $("#settlements-legs").replaceChildren();
  };
  $("#settlements-prev").onclick = () => load(page - 1);
  $("#settlements-next").onclick = () => load(page + 1);
  choice.onchange = showGroup;
  checked.onchange = () => { confirm.disabled = !checked.checked; };
  confirm.onclick = () => {
    if (!checked.checked || draft !== undefined || !dialog.open) return;
    confirm.disabled = true;
    const decision = groups[choice.selectedIndex].decision;
    dialog.close();
    refresh(data.page, index, {...decision, confirm: true});
  };
})();
