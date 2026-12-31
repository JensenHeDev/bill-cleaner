"use strict";

const $ = selector => document.querySelector(selector);
const filters = document.querySelectorAll("[data-reason]");
const reasons = {excluded: tr("已排除 · 重复"), duplicate: tr("疑似重复"), low_confidence: tr("低置信度"), refund: tr("退款")};
const sources = {wechat: tr("微信支付"), alipay: tr("支付宝"), bank: tr("银行")};
const categories = {
  dining: tr("餐饮"), shopping: tr("购物"), transport: tr("交通"), housing: tr("居住"),
  entertainment: tr("娱乐"), medical: tr("医疗"), social: tr("社交"), other: tr("其他")
};
const directions = {expense: tr("支出"), income: tr("收入"), refund: tr("退款"), transfer: tr("内部转账")};
const signs = {expense: "−", income: "+", refund: "+", transfer: ""};
const workspace = $(".workspace");
const narrow = matchMedia("(max-width: 880px)");
let data;
let view = "pending";
let reason = "";
let category = "";
let threshold = "500";
let searchTimer;
const search = $("#search");
const kind = $("#kind");
const sort = $("#sort");
const tabs = document.querySelectorAll("[data-view]");
const thresholds = document.querySelectorAll("[data-min]");
let index = 0;
let refreshID = 0;
const presets = document.querySelectorAll("[data-months]");
const from = $("#from");
const to = $("#to");

function source(row) {
  return sources[row.source] + (row.badge ? " · " + displayBadge(row) : "") + (row.line ? tr(" · 第 {0} 行", row.line) : "");
}

function currency(amount) {
  const sign = amount.startsWith("-") ? "−" : "";
  return sign + "¥" + amount.replace(/^-/, "").replace(/\B(?=(\d{3})+\.)/g, ",");
}

function money(row) {
  return signs[row.kind] + currency(row.amount);
}

function nameOf(row) {
  return row.merchant || row.description || directions[row.kind];
}

function explain(row, why) {
  if (why === "duplicate") {
    const match = row.candidate ? tr("与") + source(row.candidate) + tr("匹配。") : "";
    if (row.kept) return match + tr("已手动恢复，两笔均计入统计和导出。");
    return match + (row.excluded ? tr("这笔重复扣款已排除，确认后仍不导出。") : tr("匹配存在歧义，两笔均保留。"));
  }
  if (why === "refund") {
    if (row.kind !== "refund") return tr("原流水为退款，按修改后的收支类型统计和导出。");
    return row.refund_of ? tr("已关联") + source(row.refund_of) + tr("。退款单独导出，原支出金额不变。") :
      tr("未找到可关联的原支出。退款将单独导出。");
  }
  return tr("分类置信度低于 70%，请核对交易分类。修改分类会保留原置信度。");
}

function distance(row) {
  const gap = row.gap_seconds || 0;
  const elapsed = gap < 60 ? gap + tr(" 秒") : gap < 3600 ? Math.floor(gap / 60) + tr(" 分钟") :
    gap < 86400 ? Math.floor(gap / 3600) + tr(" 小时") : Math.floor(gap / 86400) + tr(" 天");
  return (row.difference === "0.00" ? tr("同额") : tr("差 ") + currency(row.difference)) + " · " + (gap ? tr("相隔 ") + elapsed : tr("同一时刻"));
}

function optionalField(id, value) {
  const field = $(id);
  field.hidden = field.previousElementSibling.hidden = !value;
  field.textContent = value || "";
}

function linkedCard(tx, title) {
  const card = document.createElement("article");
  const heading = document.createElement("strong");
  heading.textContent = title || tr(tx.relation);
  const info = document.createElement("p");
  info.textContent = [nameOf(tx), money(tx), tx.excluded ? tr("已排除") : tr("计入导出")].join(" · ");
  const meta = document.createElement("small");
  meta.textContent = [tx.time, source(tx), distance(tx)].join(" · ");
  const more = document.createElement("details");
  const summary = document.createElement("summary");
  summary.textContent = tr("查看账户、单号与说明");
  const context = document.createElement("p");
  context.textContent = [title && tr(tx.relation), tx.statement && tr("文件 · ") + tx.statement, tx.account && tr("账户 · ") + tx.account,
    tx.reference && tr("单号 · ") + tx.reference, tx.merchant_reference && tr("商户单号 · ") + tx.merchant_reference, tx.description].filter(Boolean).join("\n") || tr("无更多原始信息");
  more.append(summary, context);
  card.append(heading, info, meta, more);
  return card;
}

let detailRequest;
async function readDetail(row) {
  detailRequest?.abort();
  const controller = detailRequest = new AbortController();
  const linked = $("#linked");
  linked.hidden = true;
  linked.replaceChildren();
  $("#account").textContent = $("#reference").textContent = tr("读取中…");
  for (const field of ["statement", "merchant-reference", "original-reference", "venue", "initial"]) optionalField("#" + field);
  try {
    const response = await fetch("api/reviews/detail/" + row.fingerprint, {signal: controller.signal});
    if (!response.ok) throw new Error();
    const detail = await response.json();
    if (controller.signal.aborted || data.items[index] !== row) return;
    if (detail.revision !== data.revision) throw new Error();
    $("#account").textContent = [detail.account_label, detail.account].filter(Boolean).join(" · ") || "—";
    $("#reference").textContent = detail.reference || "—";
    optionalField("#statement", detail.statement);
    optionalField("#venue", detail.venue);
    optionalField("#merchant-reference", detail.merchant_reference);
    optionalField("#original-reference", detail.original_reference);
    const changed = (detail.initial_category && detail.initial_category !== row.category) || detail.initial_kind !== row.kind;
    optionalField("#initial", changed && [categories[detail.initial_category], directions[detail.initial_kind]].filter(Boolean).join(" · "));
    $("#confidence").textContent = tr("原置信度 ") + row.confidence + "%";
    if (detail.rule_label) $("#confidence").textContent = tr("导入时 · ") + uiMessage(detail.rule_label) + tr(" · 原置信度 ") + row.confidence + "%";
    for (const payment of detail.group_payments || []) linked.append(linkedCard(payment));
    if (detail.paired_with) linked.append(linkedCard(detail.paired_with, row.base_kind === "income" ? tr("已抵消 · 付款") : tr("已抵消 · 到账")));
    if (detail.candidate) linked.append(linkedCard(detail.candidate, tr("疑似重复的原交易")));
    if (detail.refund_of) linked.append(linkedCard(detail.refund_of, tr("退款原交易")));
    if (detail.refund_hints?.length) {
      const label = document.createElement("strong");
      label.textContent = tr("近 90 天的支出线索 · 仅供核对，未自动关联");
      linked.append(label, ...detail.refund_hints.map(tx => linkedCard(tx)));
    }
    if (detail.related_count) {
      const subtitle = document.createElement("strong");
      subtitle.textContent = tr("关联记录 ") + itemCount(detail.related_count) + (detail.related_count > 3 ? tr(" · 最近 3 笔") : "") +
        (detail.refunded ? tr(" · 原匹配退款 ") + currency(detail.refunded) : "");
      linked.append(subtitle, ...detail.related.map(tx => linkedCard(tx)));
    }
    linked.hidden = !linked.childElementCount;
  } catch {
    if (controller.signal.aborted || data.items[index] !== row) return;
    $("#account").textContent = $("#reference").textContent = "—";
    linked.textContent = tr("详情读取失败或报告已更新，请刷新页面。");
    linked.hidden = false;
  }
}

let comparisonAnchor;
let originalView;
function dayBeside(time, delta) {
  const date = new Date(time.slice(0, 10) + "T00:00:00Z");
  date.setUTCDate(date.getUTCDate() + delta);
  if (date.getUTCFullYear() < 1) return "0001-01-01";
  if (date.getUTCFullYear() > 9999) return "9999-12-31";
  return date.toISOString().slice(0, 10);
}

$("#compare").onclick = () => {
  const row = data.items[index];
  if (view !== "nearby") {
    originalView = {view, reason, category, threshold, reviewed: $("#include-reviewed").checked, page: data.page, index,
      from: from.value, to: to.value, search: search.value, kind: kind.value, sort: sort.value,
      months: $(".presets [aria-pressed=true]")?.dataset.months};
  }
  comparisonAnchor = row.fingerprint;
  from.value = dayBeside(row.time, -1);
  to.value = dayBeside(row.time, 1);
  for (const button of presets) button.setAttribute("aria-pressed", false);
  $("#compare-label").textContent = tr("跨渠道对照 · ") + row.time.slice(0, 10) + " · " + nameOf(row) + " " + money(row);
  selectView("nearby");
};
$("#restore-view").onclick = () => {
  const saved = originalView;
  ({view, reason, category, threshold} = saved);
  $("#include-reviewed").checked = saved.reviewed;
  from.value = saved.from;
  to.value = saved.to;
  search.value = saved.search;
  kind.disabled = view === "large";
  kind.value = saved.kind;
  sort.value = saved.sort;
  for (const button of presets) button.setAttribute("aria-pressed", button.dataset.months === saved.months);
  workspace.classList.remove("viewing");
  refresh(saved.page, saved.index, null, true);
};

function showDetail() {
  detailRequest?.abort();
  const row = data.items[index];
  $("#detail").hidden = !row;
  if (!row) {
    workspace.classList.remove("viewing");
    return;
  }
  document.querySelectorAll(".row").forEach((button, i) => {
    button.setAttribute("aria-current", i === index);
  });
  $("#detail").scrollTop = 0;
  $("#add-party").hidden = row.excluded || row.kind === "refund" || !row.merchant || /[,，、;；\r\n\t]/.test(row.merchant) || row.merchant.length > 4096;
  $("#correct-copy").hidden = !row.excluded && !row.kept;
  $("#correct-copy").textContent = row.kept ? tr("重新排除这笔重复扣款") : tr("这不是重复扣款，恢复计入");
  $("#merchant").textContent = nameOf(row);
  $("#amount").textContent = money(row);
  $("#amount").classList.toggle("credit", signs[row.kind] === "+");
  $("#disposition").textContent = row.excluded ? tr("已排除") : row.confirmed ? tr("已确认 · 计入导出") : tr("计入导出");
  $("#source").textContent = source(row);
  $("#time").textContent = row.time;
  $("#description").textContent = row.description || "—";
  $("#counterparty").textContent = row.merchant || "—";
  if (!narrow.matches || workspace.classList.contains("viewing")) readDetail(row);
  $("#confidence").textContent = tr("原置信度 ") + row.confidence + "%";
  showOffset(row);
  $("#explanation").replaceChildren();
  for (const why of row.reasons || []) {
    const text = document.createElement("p");
    text.className = why;
    const title = document.createElement("strong");
    title.textContent = (row.confirmed ? tr("已核对 · ") : "") + reasons[why];
    text.append(title, explain(row, why));
    $("#explanation").append(text);
  }
  $("#category").replaceChildren(...data.categories.map(key => new Option(categories[key], key)));
  $("#category").value = row.category;
  $("#edit-kind").value = row.kind;
  $("#edit-kind").disabled = row.excluded || !!row.merchant_pair;
  $("#category").disabled = $("#note").disabled = $("#tags").disabled = !!row.merchant_pair;
  resetAnnotation(row);
  $("#audit-state").textContent = [row.locked ? tr("人工锁定 · 重跑时保留") : tr("可重新整理"), row.auto && tr("上次自动整理 · ") + uiMessage(row.auto)].filter(Boolean).join("　");
  $("#rule-saved").textContent = "";
  $("#make-rule").hidden = row.excluded || !(row.merchant || row.description);
  updateActions();
}

narrow.addEventListener("change", () => {
  if (!narrow.matches && data?.items[index]) readDetail(data.items[index]);
});

function updateActions() {
  const row = data.items[index];
  const annotated = annotationChanged(row);
  const changed = annotated || row.category !== $("#category").value || row.kind !== $("#edit-kind").value;
  $("#confirm span").textContent = row.pending ? tr("确认此笔") : changed ? tr("保存此笔") : row.locked ? tr("已锁定") : tr("锁定此笔");
  $("#single-transfer").disabled = $("#transfer-pair").disabled = $("#refund-income").disabled = $("#correct-copy").disabled = changed;
  $("#confirm").disabled = !row.pending && !changed && row.locked;
  $("#reset-edits").hidden = !changed;
  $("#save-only").hidden = !row.pending || !changed;
  $("#batch").hidden = !!row.merchant_pair || annotated || row.same_merchant_count < 2 || (!row.pending && !changed);
  $("#batch").textContent = tr("确认并应用到同商户 ") + itemCount(row.same_merchant_count);
  $("#status").textContent = row.merchant_pair ? tr("请先撤销整组抵消，再单独修改。") : changed ? tr("修改尚未保存") : row.pending ?
    tr("确认后移出待复核队列") : tr("可修改分类或收支类型");
  if (row.kind !== $("#edit-kind").value) {
    $("#status").textContent = tr("保存后更新统计和导出，保留原始匹配关系");
  }
}

function renderRow(row, i) {
  const button = $("#row").content.firstElementChild.cloneNode(true);
  const avatar = button.querySelector(".avatar");
  avatar.classList.add(row.source);
  avatar.textContent = sources[row.source][0];
  button.querySelector(".identity strong").textContent = nameOf(row);
  button.querySelector("small").textContent = categories[row.category] + " · " + directions[row.kind] + " · " + row.time.slice(0, 16);
  button.querySelector(".origin").textContent = source(row);
  if (row.offset?.type === "merchant_difference" || row.merchant_pair) {
    const hint = document.createElement("small");
    hint.textContent = row.merchant_pair ? tr("已抵消 · 可撤销") : tr("商户差额 ") + row.offset.difference + tr(" 元");
    button.querySelector(".identity").append(hint);
  }
  if (row.difference) {
    button.querySelector(".distance").hidden = false;
    button.querySelector(".distance").textContent = distance(row);
  }
  if (row.note || row.tags?.length) {
    const notes = document.createElement("small");
    notes.className = "row-note";
    notes.textContent = [...(row.tags || []).map(t => "#" + t), row.note].filter(Boolean).join(" · ");
    button.querySelector(".identity").append(notes);
  }
  const amount = button.querySelector(".value strong");
  amount.textContent = money(row);
  amount.classList.toggle("credit", signs[row.kind] === "+");
  const tags = row.excluded ? ["excluded"] : row.pending ? row.reasons || [] : [row.confirmed ? "confirmed" : "automatic"];
  for (const why of tags) {
    const tag = document.createElement("span");
    tag.className = why;
    tag.textContent = reasons[why] || (row.confirmed ? tr("已确认") : tr("已分类"));
    button.querySelector(".tags").append(tag);
  }
  button.addEventListener("click", () => {
    index = i;
    workspace.classList.add("viewing");
    showDetail();
    if (narrow.matches) {
      $("#detail").focus({preventScroll: true});
      $("#detail").scrollIntoView({block: "start"});
    }
  });
  return row.offset && row.offset.type !== "merchant_difference" ? selectableRow(button, row) : button;
}

// Calendar arithmetic on date-only values, independent of the browser's
// time zone. Clamp to the last day of shorter months, including leap years.
function monthsBefore(end, months) {
  const date = new Date(end + "T00:00:00Z");
  const day = date.getUTCDate();
  date.setUTCMonth(date.getUTCMonth() - months + 1, 0);
  date.setUTCDate(Math.min(day, date.getUTCDate()));
  return date.getUTCFullYear() < 1 ? "0001-01-01" : date.toISOString().slice(0, 10);
}

function periodQuery() {
  const query = new URLSearchParams();
  if (from.value) query.set("from", from.value);
  if (to.value) query.set("to", to.value);
  return query;
}

function describeRange(all = false) {
  const {min_date, max_date} = data.date_bounds;
  if (!all) {
    if (from.value && !to.value) return from.value + tr(" 起");
    if (!from.value && to.value) return tr("截至 ") + to.value;
    if (from.value) return from.value + tr(" 至 ") + to.value;
  }
  return min_date ? min_date + tr(" 至 ") + max_date : tr("暂无有效交易");
}

function renderPeriod() {
  const summary = data.period_summary;
  $("#period").hidden = false;
  $("#dashboard").hidden = false;
  $("#period-caption").textContent = describeRange() + " · " + itemCount(summary.valid_count - (summary.adjustments || 0), " 笔源记录") +
    (summary.adjustments ? tr(" · 差额 ") + summary.adjustments + tr(" 笔，优惠净收益 ") + currency(summary.benefit) + tr("，手续费 ") + currency(summary.fee) : "");
  for (const key of ["net_balance", "net_expense", "expense", "refund", "income", "transfer"]) {
    $("#" + key).textContent = currency(summary[key]);
  }
  const deficit = summary.net_balance.startsWith("-");
  $("#deficit").hidden = !deficit;
  $("#net_balance").classList.toggle("negative", deficit);
  $("#net_balance").classList.toggle("credit", !deficit && summary.net_balance !== "0.00");
  const groups = summary.categories;
  // Only the decorative bars use approximations. Amounts stay decimal strings.
  const scale = Math.max(1, ...groups.map(g => Math.abs(Number(g.net_expense))));
  $("#no-spending").hidden = groups.length > 0;
  $("#category-list").replaceChildren(...groups.map(group => {
    const item = document.createElement("li");
    const button = document.createElement("button");
    button.dataset.category = group.category;
    button.setAttribute("aria-pressed", category === group.category);
    button.onclick = () => selectView("all_valid", group.category === category ? "" : group.category);
    const name = document.createElement("span");
    name.textContent = categories[group.category];
    const count = document.createElement("span");
    count.textContent = itemCount(group.count);
    const amount = document.createElement("strong");
    amount.textContent = currency(group.net_expense);
    const bar = document.createElement("progress");
    bar.setAttribute("aria-hidden", "true");
    bar.max = scale;
    bar.value = Math.abs(Number(group.net_expense));
    if (group.net_expense.startsWith("-")) button.classList.add("credit");
    button.append(name, count, amount, bar);
    item.append(button);
    return item;
  }));
  for (const button of presets) {
    button.disabled = button.dataset.months !== "0" && !data.date_bounds.max_date;
  }
}

function renderFilters() {
  for (const button of tabs) {
    button.setAttribute("aria-pressed", button.dataset.view === view);
  }
  $("#pending-count").textContent = data.pending;
  $("#offset-count").textContent = data.counts.offsettable;
  $("#comparison").hidden = view !== "nearby";
  $("#duplicate-scope").hidden = view !== "pending" || reason !== "duplicate";
  $("#sort option[value=closest]").hidden = view !== "nearby";
  $("#thresholds").hidden = view !== "large";
  $("#reasons").hidden = view !== "pending";
  for (const button of thresholds) {
    button.setAttribute("aria-pressed", button.dataset.min === threshold);
  }
  const prefix = category ? tr("当前分类：") + categories[category] + " · " : "";
  $("#match-summary").textContent = prefix + tr("共 {0} 笔，合计 {1}", data.matched_count, currency(data.total_amount));
  const note = $("#match-note");
  if (category && !kind.value && !search.value.trim() && data.matched_count) {
    const group = data.period_summary.categories.find(g => g.category === category);
    const spending = group?.count || 0;
    const fees = category === "other" ? (data.period_summary.fee_count || 0) : 0;
    const other = data.matched_count - (spending - fees);
    note.textContent = tr("支出和退款 ") + spending + tr(" 笔，净消费 ") + currency(group?.net_expense || "0.00") +
      (fees ? tr(" · 含手续费 ") + itemCount(fees) : "") + (other ? tr(" · 另有收入或转账 ") + itemCount(other) : "");
  } else if (view === "nearby") {
    note.textContent = tr("不含对照基准。金额接近时可核对时间和渠道，含已排除项。看板和导出仍按当前日期统计有效交易。");
  } else if (view === "offsettable") {
    note.textContent = tr("按源记录统计。多笔合并与限定条件请在「可抵消 · 商户组合」中逐组核对。");
  } else if (view === "pending") {
    note.textContent = tr("逐笔相加，已排除的重复扣款也计入此处合计");
  } else {
    note.textContent = kind.value ? "" : tr("合计按交易金额相加，退款不冲减");
  }
  $("#clear").hidden = !(category || reason || search.value || (kind.value && view !== "large") ||
    (view === "large" && threshold !== "500"));
}

function render(message) {
  renderPeriod();
  renderFilters();
  $("#notice").hidden = !message;
  $("#notice").textContent = message;
  const total = data.pending + data.confirmed;
  $("#summary").textContent = tr("导入 {0} 笔，导出 {1} 笔有效交易。当前区间", data.input, data.exported) + (data.pending ? tr("还有 {0} 笔待复核。", data.pending) : tr("暂无待复核交易。"));
  $(".progress").hidden = !total;
  $("#fraction").textContent = data.confirmed + " / " + total;
  $("#review-progress").max = total || 1;
  $("#review-progress").value = data.confirmed;
  for (const button of filters) {
    const key = button.dataset.reason;
    button.setAttribute("aria-pressed", key === reason);
    button.querySelector("span").textContent = key ? data.counts[key] || 0 : data.pending;
  }
  $("#selection").hidden = true;
  $("#rows").replaceChildren(...data.items.map(renderRow));
  $("#empty").hidden = data.items.length > 0;
  const done = view === "pending" && !data.pending && !(reason === "duplicate" && $("#include-reviewed").checked);
  $("#empty h2").textContent = done ? tr("当前区间暂无待复核交易") : tr("没有符合条件的交易");
  $("#empty p").textContent = done ? tr("切换到「全部明细」查看已分类的交易。") :
    view === "large" ? tr("试试更低的金额门槛，或调整搜索和日期范围。") : tr("试试其他关键词，或放宽筛选条件和日期范围。");
  $("nav").hidden = data.pages <= 1;
  $("nav span").textContent = data.page + " / " + data.pages;
  $("#prev").disabled = data.page === 1;
  $("#next").disabled = data.page === data.pages;
  workspace.hidden = false;
  showDetail();
  if (message && data.items.length) $("#status").textContent = message;
}

function listQuery(page) {
  const query = periodQuery();
  const reviewed = view === "pending" && reason === "duplicate" && $("#include-reviewed").checked;
  query.set("view", reviewed ? "duplicates" : view);
  if (view === "nearby") query.set("anchor", comparisonAnchor);
  query.set("sort", sort.value);
  query.set("page", page);
  if (category) query.set("category", category);
  if (reason && !reviewed) query.set("reason", reason);
  if (view === "large") query.set("min_amount", threshold);
  if (kind.value) query.set("kind", kind.value);
  if (search.value.trim()) query.set("q", search.value.trim());
  return query;
}

// Leave the toolbar usable while reading. An older search must never replace
// newer results. Writes lock all controls until the new revision is visible.
let listRequest;
async function refresh(page = 1, position = 0, decision = null, scroll = false) {
  clearTimeout(searchTimer);
  listRequest?.abort();
  const controller = listRequest = new AbortController();
  const id = ++refreshID;
  const query = listQuery(page);
  $("#period").inert = workspace.inert = !!decision;
  $("#selection").inert = $("#rows").inert = $("#detail").inert = $("nav").inert = true;
  $("#queue").setAttribute("aria-busy", "true");
  $("#export").disabled = true;
  let error = tr("无法读取报告，请检查本地服务是否仍在运行。");
  try {
    let message = "";
    if (decision) {
      $("#status").textContent = tr("正在保存…");
      error = tr("未能确定保存结果，请重新读取报告。");
      const path = decision.income_id ? "api/reviews/merchant" : decision.rerun ? "api/reviews/rerun" : decision.keep !== undefined ? "api/reviews/duplicate" : decision.names ? "api/reviews/contacts" : decision.fingerprint ? "api/reviews" : "api/reviews/batch";
      const response = await fetch(path, {
        method: "POST", headers: {"Content-Type": "application/json"},
        body: JSON.stringify(decision.rerun ? {revision: decision.revision} : decision)
      });
      if (!response.ok) {
        error = response.status === 409 ? tr("列表已更新，请重新读取后再操作。") :
          tr("未能保存。请检查交易类型、金额上限和写入权限，若文件已在外部修改，请重启服务。");
        throw new Error();
      }
      if (decision.rerun) {
        const result = await response.json();
        message = tr("重跑完成 · 命中 ") + result.matched + tr(" 笔，更新 ") + result.updated + tr(" 笔，保留人工锁定 ") + itemCount(result.locked);
        $("#audit-result").textContent = message;
      } else if (decision.income_id) {
        message = decision.undo ? tr("已撤销商户抵消，恢复原始收支和复核状态") : tr("已抵消，差额只计一次。可在全部明细中撤销");
      } else if (decision.keep !== undefined) {
        message = decision.keep ? tr("已恢复计入，统计与导出已更新") : tr("已重新排除此笔重复扣款");
      } else if (decision.names || decision.same_merchant_as || decision.ids?.length > 1 ||
          (view === "offsettable" && decision.kind === "refund")) {
        const count = (await response.json()).updated;
        message = decision.same_merchant_as ? tr("已保存同商户 ") + itemCount(count, " 笔交易") :
          tr("已将 ") + itemCount(count, " 笔交易转为") + directions[decision.kind || "transfer"];
      } else {
        message = decision.confirm && data.items[index]?.pending ? tr("上一笔已确认并保存") : tr("已保存修改");
      }
      error = tr("已保存，但列表刷新失败。请重新读取报告。");
    }
    const response = await fetch("api/reviews?" + query, {signal: controller.signal});
    if (!response.ok) throw new Error();
    const result = await response.json();
    if (id !== refreshID) return;
    data = result;
    index = Math.max(0, Math.min(position, data.items.length - 1));
    if (decision && narrow.matches) workspace.classList.remove("viewing");
    render(message);
    $("#period").inert = workspace.inert = false;
    $("#queue").setAttribute("aria-busy", "false");
    $("#selection").inert = $("#rows").inert = $("#detail").inert = $("nav").inert = false;
    $("#export").disabled = false;
    if (scroll || (decision && narrow.matches)) {
      ($(".filters [aria-pressed=true]") || $("#restore-view")).focus({preventScroll: true});
      $("#queue").scrollIntoView({block: "start"});
    } else if (decision && data.items.length) {
      $("#detail").focus({preventScroll: true});
    }
  } catch {
    if (id !== refreshID) return;
    $("#period").hidden = workspace.hidden = true;
    $("#error span").textContent = error;
    $("#error").hidden = false;
    $("#reload").focus();
  }
}

function changePeriod(preset = "") {
  clearTimeout(searchTimer);
  const invalid = [from, to].some(input => input.validity.badInput ||
    (input.value && !/^\d{4}-\d{2}-\d{2}$/.test(input.value)));
  const reversed = from.value && to.value && from.value > to.value;
  const error = $("#date-error");
  error.hidden = !invalid && !reversed;
  error.textContent = invalid ? tr("请输入完整的四位年份、月份和日期。") :
    reversed ? tr("开始日期不能晚于结束日期。") : "";
  if (!from.value && !to.value && !invalid) preset = "0";
  for (const button of presets) {
    button.setAttribute("aria-pressed", button.dataset.months === preset);
  }
  workspace.classList.remove("viewing");
  if (!error.hidden) {
    ++refreshID;
    $("#export").disabled = true;
    $("#dashboard").hidden = workspace.hidden = $(".progress").hidden = true;
    $("#summary").textContent = tr("导入 ") + data.input + tr(" 笔，导出 ") + data.exported + tr(" 笔有效交易。");
    return;
  }
  refresh();
}

for (const button of presets) {
  button.onclick = () => {
    const months = Number(button.dataset.months);
    to.value = months ? data.date_bounds.max_date : "";
    from.value = months ? monthsBefore(to.value, months) : "";
    changePeriod(button.dataset.months);
  };
}
from.onchange = to.onchange = () => changePeriod();

function selectView(next, drill = "") {
  view = next;
  category = drill;
  reason = search.value = "";
  $("#include-reviewed").checked = false;
  threshold = "500";
  kind.disabled = view === "large";
  kind.value = kind.disabled ? "expense" : "";
  sort.value = view === "nearby" ? "closest" : view === "large" || category ? "amount_desc" : "time_desc";
  workspace.classList.remove("viewing");
  refresh(1, 0, null, !!drill || view === "nearby");
}

for (const button of tabs) {
  button.onclick = () => selectView(button.dataset.view);
}
for (const button of thresholds) {
  button.onclick = () => {
    threshold = button.dataset.min;
    refresh();
  };
}
for (const button of filters) {
  button.onclick = () => {
    reason = button.dataset.reason;
    $("#include-reviewed").checked = false;
    refresh();
  };
}
$("#clear").onclick = () => selectView(view);
$("#include-reviewed").onchange = kind.onchange = sort.onchange = () => refresh();
search.oninput = event => {
  clearTimeout(searchTimer);
  ++refreshID;
  $("#selection").inert = $("#rows").inert = $("#detail").inert = $("nav").inert = true;
  if (!event.isComposing) searchTimer = setTimeout(() => refresh(), search.value ? 230 : 0);
};
search.oncompositionend = () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => refresh(), 230);
};
search.onkeydown = event => {
  if (event.key === "Enter" && !event.isComposing) refresh();
};
$("#prev").onclick = () => refresh(data.page - 1, 0, null, true);
$("#next").onclick = () => refresh(data.page + 1, 0, null, true);
$("#back").onclick = () => {
  workspace.classList.remove("viewing");
  $(".row[aria-current=true]").focus();
};

function save(confirm, batch = false) {
  const row = data.items[index];
  const decision = {revision: data.revision, category: $("#category").value, confirm};
  if (!batch) {
    if (!$("#tags").reportValidity()) return;
    decision.annotation = annotation();
  }
  if (row.excluded) {
    decision.ids = [row.fingerprint];
  } else {
    decision.kind = $("#edit-kind").value;
    if (batch) decision.same_merchant_as = row.fingerprint;
    else decision.ids = [row.fingerprint];
  }
  refresh(data.page, index, decision);
}

$("#edit-kind").replaceChildren(...Object.entries(directions).map(([key, name]) => new Option(name, key)));
$("#category").onchange = $("#edit-kind").onchange = updateActions;
$("#reset-edits").onclick = () => {
  const row = data.items[index];
  $("#category").value = row.category;
  $("#edit-kind").value = row.kind;
  resetAnnotation(row);
  updateActions();
  $("#category").focus();
};
$("#confirm").onclick = () => save(true);
$("#save-only").onclick = () => save(false);
function confirmBatch(title, summary, note, action, callback) {
  $("#batch-title").textContent = title;
  $("#batch-summary").textContent = summary;
  $("#batch-note").textContent = note;
  $("#apply-batch").textContent = action;
  $("#apply-batch").onclick = () => {
    $("#batch-dialog").close();
    callback();
  };
  $("#batch-dialog").showModal();
}

$("#batch").onclick = () => {
  const row = data.items[index];
  const target = categories[$("#category").value] + " · " + directions[$("#edit-kind").value];
  const summary = tr("将「") + row.merchant + tr("」中原为「") +
    categories[row.category] + " · " + directions[row.kind] + tr("」的 ") + itemCount(row.same_merchant_count, " 笔交易统一保存为「") + target + tr("」，并确认其中的待复核项。");
  confirmBatch(tr("应用到同商户"), summary, tr("范围为整份报告，包括当前日期及筛选范围以外的同类交易。跳过已确认和已排除的交易。"),
    tr("确认应用到 ") + itemCount(row.same_merchant_count), () => save(true, true));
};
$("#correct-copy").onclick = () => {
  const row = data.items[index];
  const keep = row.excluded;
  const decision = {revision: data.revision, fingerprint: row.fingerprint, keep};
  confirmBatch(keep ? tr("恢复计入这笔支出？") : tr("重新排除此笔？"),
    [source(row), row.time, nameOf(row), money(row)].join(" · "),
    keep ? tr("确认后两笔都会计入统计和导出。可在疑似重复中勾选显示已复核记录，重新排除此笔。") :
      tr("这笔将移出统计和导出，并清除手动修改的收支方向。原交易不变。"),
    keep ? tr("确认恢复计入") : tr("确认重新排除"), () => refresh(data.page, index, decision));
};
$("#cancel-batch").onclick = () => $("#batch-dialog").close();
$("#reload").onclick = () => location.reload();

function setDownload() {
  const all = $("#export-range").value === "all";
  const query = all ? "" : periodQuery().toString();
  const count = all ? data.exported : data.period_summary.valid_count;
  $("#scope").textContent = describeRange(all) + " · " + itemCount(count, " 笔有效交易");
  $("#download").href = "api/export/" + $("#format").value + (query ? "?" + query : "");
}
$("#export-range").onchange = setDownload;
$("#export").onclick = () => {
  $("#export-range").value = from.value || to.value ? "period" : "all";
  setDownload();
  $("#export-dialog").showModal();
};
$("#format").onchange = setDownload;
$("#cancel").onclick = () => $("#export-dialog").close();
$("#download").onclick = () => $("#export-dialog").close();
document.addEventListener("DOMContentLoaded", () => refresh());
