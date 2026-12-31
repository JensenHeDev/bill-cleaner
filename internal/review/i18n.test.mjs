import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import vm from "node:vm";

const read = name => readFileSync(new URL("./web/" + name, import.meta.url), "utf8");

function page(lang) {
  const controls = {};
  const calls = [];
  const document = {
    documentElement: {lang},
    createTreeWalker: () => ({nextNode: () => null}),
    querySelectorAll: () => [],
    querySelector: id => controls[id] ??= {focus() {}, showModal() {}, close() {}},
  };
  const context = vm.createContext({document, NodeFilter: {SHOW_TEXT: 4},
    fetch: async (path, init) => { calls.push([path, init]); return {ok: true}; },
    location: {reload: () => calls.push("reload")}});
  vm.runInContext(read("i18n.js"), context);
  return {controls, calls, context};
}

test("static labels, attributes and dynamic keys have English translations", () => {
  const {context} = page("en-US");
  const labels = vm.runInContext("uiStrings", context);
  const check = key => {
    if (/[\u4e00-\u9fff]/u.test(key) && key !== "简体中文")
      assert.ok(Object.hasOwn(labels, key) && labels[key].length, key);
  };
  for (const name of ["home.html", "index.html"]) {
    const html = read(name);
    for (const [, value] of html.matchAll(/>([^<>]+)</g)) check(value.trim());
    for (const [, value] of html.matchAll(/(?:aria-label|placeholder|title|alt)="([^"]+)"/g)) check(value);
  }
  for (const name of ["app.js", "home.js", "desktop.js", "transfers.js", "audit.js", "settlements.js",
    "card-pdf.mjs", "image-import.mjs", "statement-pdf.mjs"]) {
    for (const [, key] of read(name).matchAll(/\btr\(("(?:[^"\\]|\\.)*")/g)) check(JSON.parse(key));
  }
  for (const key of Object.keys(vm.runInContext("singularUnits", context))) check(key);
  for (const [key,value] of Object.entries(labels)) {
    assert.deepEqual(key.match(/\{\d+\}/g)?.sort(), value.match(/\{\d+\}/g)?.sort(), key);
  }
});

test("language selection saves locally, reloads and keeps user data intact", async () => {
  const {controls, calls, context} = page("zh-CN");
  controls["#language-settings"].onclick();
  assert.equal(controls["#ui-language"].value, "zh-CN");
  assert.equal(context.tr("交易详情"), "交易详情");
  controls["#ui-language"].value = "en-US";
  await controls["#ui-settings-save"].onclick();
  assert.equal(calls[0][0], "/api/ui-settings");
  assert.equal(calls[0][1].headers["X-Bill-Cleaner"], "local");
  assert.equal(JSON.parse(calls[0][1].body).language, "en-US");
  assert.equal(calls[1], "reload");
  const {context: en} = page("en-US");
  assert.equal(en.tr("共 {0} 笔，合计 {1}", 2, "收入"), "Matches · 2   Total · 收入");
  assert.equal(en.uiMessage("关键词 · 收入"), "Keyword · 收入");
  assert.equal(en.uiMessage("第 2 个文件包含非人民币交易，请先按币种拆分。"), "File 2 has non-CNY transactions. Split the statement by currency.");
  assert.equal(en.tr("toString"), "toString");
  assert.equal(en.itemCount(1), "1 item");
  assert.equal(en.itemCount(1, " 笔有效交易"), "1 valid transaction");
  assert.equal(en.itemCount(2, " 笔有效交易"), "2 valid transactions");
  assert.equal(context.itemCount(1, " 笔有效交易"), "1 笔有效交易");
  const account_label = "收入 · 账单 7 · 尾号 1234";
  const row = {account_label, badge: account_label + " · 尾号 4321 · 账单 1"};
  assert.equal(en.displayBadge(row), account_label + " · Card 4321 · Statement 1");
  assert.equal(context.displayBadge(row), row.badge);
  assert.equal(en.displayBadge({badge: account_label, account_label}), account_label);
});

test("unsuccessful language changes preserve edits and allow a retry", async () => {
  const {controls, calls, context} = page("en-US");
  const save = controls["#ui-settings-save"];
  controls["#language-settings"].onclick();
  await save.onclick();
  assert.equal(calls.length, 0);
  controls["#ui-language"].value = "zh-CN";
  context.fetch = async () => ({ok: false});
  await save.onclick();
  assert.equal(calls.length, 0);
  assert.equal(controls["#ui-settings-status"].textContent, "Could not save the language.");
  assert.equal(save.disabled, false);
  assert.equal(controls["#ui-language"].disabled, false);
  assert.equal(controls["#ui-settings-cancel"].disabled, false);
});
