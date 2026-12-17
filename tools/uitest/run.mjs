// Drives the real Coachpro Tailor UI (web/static) in jsdom against the dev server.
import { JSDOM } from 'jsdom';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const STATIC = process.argv[2];
const BASE = process.argv[3] || 'http://127.0.0.1:8765';
const LANG = process.argv[4] || 'en';
const html = fs.readFileSync(path.join(STATIC, 'index.html'), 'utf8').replace(/<script[^>]*><\/script>/, '');
const dom = new JSDOM(html, { url: BASE + '/', pretendToBeVisual: true });
const { window } = dom;
const problems = [], toasts = [];
let printed = [];
for (const k of Object.getOwnPropertyNames(window)) { if (!(k in globalThis)) { try { globalThis[k] = window[k]; } catch {} } }
globalThis.window = window; globalThis.document = window.document; globalThis.location = window.location;
Object.defineProperty(globalThis, 'navigator', { value: window.navigator, configurable: true });
window.print = () => { printed.push(document.getElementById('print').textContent); };
window.scrollTo = () => {};
window.cpCall = async (m, p) => (await fetch(BASE + '/api/' + m, { method: 'POST', body: p })).text();
window.addEventListener('error', (e) => problems.push('error: ' + e.message));
process.on('unhandledRejection', (e) => { if (!(e && e.code)) problems.push('rejection: ' + (e && e.stack || e)); });
new window.MutationObserver((ms) => { for (const m of ms) for (const n of m.addedNodes) toasts.push((n.className || '') + ': ' + n.textContent); })
  .observe(document.getElementById('toasts'), { childList: true });

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function waitFor(fn, what, ms = 4000) { const end = Date.now() + ms; while (Date.now() < end) { const v = fn(); if (v) return v; await sleep(25); } throw new Error('timeout waiting for ' + what); }
const all = (sel, root = document) => [...root.querySelectorAll(sel)];
const top = () => { const m = all('.modal'); return m.length ? m[m.length - 1] : document; };
function button(text, root) { return all('button', root || top()).find((b) => b.textContent.trim() === text && !b.disabled); }
async function click(text, root) { const b = await waitFor(() => button(text, root), 'button ' + text); b.click(); await sleep(120); return b; }
function fieldOf(label, root) { const f = all('label.field', root || top()).find((l) => l.querySelector('.lbl') && l.querySelector('.lbl').textContent.trim() === label); return f && f.querySelector('input,select,textarea'); }
async function fill(label, value, root) { const el = await waitFor(() => fieldOf(label, root), 'field ' + label); el.value = value; el.dispatchEvent(new window.Event('input', { bubbles: true })); el.dispatchEvent(new window.Event('change', { bubbles: true })); }
async function route(hash, expect) {
  const before = toasts.length;
  location.hash = hash; await sleep(50);
  const main = document.getElementById('main');
  await waitFor(() => main && main.textContent.trim().length > 0 && (!expect || main.textContent.includes(expect)), 'page ' + hash);
  await sleep(150);
  const bad = toasts.slice(before).filter((x) => x.startsWith('toast bad'));
  const banners = all('#main .banner.bad').map((b) => b.textContent);
  console.log((bad.length || banners.length ? 'FAIL ' : 'ok   ') + hash, bad.join(' | '), banners.join(' | '));
  if (bad.length || banners.length) problems.push(hash + ' ' + bad.concat(banners).join(' | '));
}
const T = (en, ur) => (LANG === 'en' ? en : ur);
const api = async (m, p) => { const r = JSON.parse(await window.cpCall(m, JSON.stringify(p ?? null))); if (!r.ok) throw new Error(m + ': ' + r.error); return r.data; };

await import(pathToFileURL(path.join(STATIC, 'js/main.js')).href);
try {
  // ---- setup wizard ----
  await click(LANG === 'en' ? 'English' : 'اردو', document);
  await click(T('Start trial', 'آزمائش شروع کریں'), document);
  await fill(T('Shop name (English)', 'دکان کا نام (انگریزی)'), 'Al-Noor Tailors', document);
  await fill(T('Shop name (Urdu)', 'دکان کا نام (اردو)'), 'النور ٹیلرز', document);
  await fill(T('Phone', 'فون'), '0300-1234567', document);
  await click(T('Next', 'آگے'), document);
  await waitFor(() => document.querySelector('.wiz-body table.grid'), 'garments table');
  console.log('ok   wizard garments rows:', all('.wiz-body table.grid tbody tr').length);
  await click(T('Next', 'آگے'), document);
  await waitFor(() => all('.measure-list .card').length, 'measure list');
  console.log('ok   wizard measurement cards:', all('.measure-list .card').length);
  await click(T('Edit', 'ترمیم'), document);  // open garment editor on first garment
  await waitFor(() => document.querySelector('.modal'), 'garment editor');
  await click(T('Save', 'محفوظ کریں'));
  await click(T('Next', 'آگے'), document);
  await fill(T('Password', 'پاس ورڈ'), 'secret1', document); await fill(T('Confirm password', 'پاس ورڈ دوبارہ'), 'secret1', document);
  await click(T('Finish setup', 'سیٹ اپ مکمل کریں'), document);
  const key = await waitFor(() => document.querySelector('.recovery-key'), 'recovery key');
  console.log('ok   recovery key shown', key.textContent.length, 'chars');
  document.querySelector('.wiz-body input[type=checkbox]').checked = true;
  await click(T('Start using the app', 'ایپ استعمال کریں'), document);
  await waitFor(() => document.querySelector('.shell'), 'shell');
  console.log('ok   shell, banner:', document.getElementById('banner').textContent);

  // ---- data through the UI: customer + order ----
  await route('#/new-order', T('New order', 'نیا آرڈر'));
  await click('+ ' + T('New customer', 'نیا گاہک'), document);
  await fill(T('Name', 'نام'), 'Ahmed Raza'); await fill(T('Phone', 'فون'), '0321-7654321');
  await click(T('Save', 'محفوظ کریں'));
  await waitFor(() => !document.querySelector('.modal') && document.querySelector('#main .big'), 'customer picked');
  const addBtn = await waitFor(() => all('.add-item button')[0], 'garment button');
  addBtn.click(); await sleep(100);
  const measures = all('#main input.measure');
  measures.forEach((m, i) => { m.value = String(40 + i); m.dispatchEvent(new window.Event('input', { bubbles: true })); });
  console.log('ok   measurement boxes filled:', measures.length);
  await fill(T('Advance', 'ایڈوانس'), '500', document);
  printed = [];
  await click(T('Save and print receipt', 'محفوظ کر کے رسید پرنٹ کریں'), document);
  await waitFor(() => /#\/order\/\d+/.test(location.hash), 'order page');
  await waitFor(() => printed.length, 'receipt print');
  console.log('ok   order saved ->', location.hash, '| receipt text:', printed[0].replace(/\s+/g, ' ').slice(0, 160));
  const orderId = +location.hash.split('/').pop();
  await route(location.hash, T('Payments', 'ادائیگیاں'));
  printed = []; await click(T('Cutting slip', 'کٹنگ سلپ'), document); console.log('ok   cutting slip printed:', printed.length === 1);

  // worker via UI
  await route('#/workers', T('Workers', 'کاریگر'));
  await click('+ ' + T('New worker', 'نیا کاریگر'), document);
  await fill(T('Name', 'نام'), 'Karim');
  await click(T('Save', 'محفوظ کریں'));
  await sleep(300);
  const workers = await api('workers.list');
  console.log('ok   workers:', workers.length);
  const order = await api('orders.get', { id: orderId });
  await api('workers.assign', { item_id: order.items[0].id, worker_id: workers[0].id, task: 'stitching', rate: 700 });
  const stages = (await api('catalog.get')).stages;
  await api('orders.setStage', { item_id: order.items[0].id, stage_id: stages.find((s) => s.is_final).id });
  await api('expenses.save', { spent_on: new Date().toISOString().slice(0, 10), category_id: (await api('catalog.get')).expense_categories[0].id, amount: 300, notes: 'thread' }).catch((e) => console.log('note:', e.message));

  for (const [h, expect] of [['#/dashboard'], ['#/orders'], ['#/order/' + orderId], ['#/edit-order/' + orderId], ['#/board'], ['#/customers'],
    ['#/customer/' + order.customer_id], ['#/workers'], ['#/worker/' + workers[0].id], ['#/expenses'], ['#/reports'], ['#/licence'],
    ...['shop', 'receipt', 'garments', 'stages', 'expense_cats', 'users', 'backup', 'security', 'log'].map((x) => ['#/settings/' + x])]) await route(h, expect);

  // order page actions
  await route('#/order/' + orderId);
  await click('+ ' + T('Take payment', 'رقم وصول کریں'), document); await sleep(100);
  const amt = fieldOf(T('Amount', 'رقم')); console.log('ok   payment dialog prefilled amount:', amt && amt.value);
  await click(T('Save', 'محفوظ کریں')); await sleep(250);
  await click(T('Deliver', 'ڈلیور کریں'), document); await sleep(100);
  const dlg = top(); console.log('ok   deliver dialog:', dlg.textContent.replace(/\s+/g, ' ').slice(0, 140));
  const okB = all('.modal-foot button', dlg).pop(); okB.click(); await sleep(300);
  const after = await api('orders.get', { id: orderId });
  console.log('ok   order status after deliver:', after.status, 'balance', after.balance);
  printed = []; await route('#/worker/' + workers[0].id); await click(T('Print worker slip', 'کاریگر سلپ پرنٹ'), document); console.log('ok   worker slip printed:', printed.length === 1);
  printed = []; await route('#/reports'); await click(T('Print', 'پرنٹ'), document); console.log('ok   report printed:', printed.length === 1, printed[0] && printed[0].replace(/\s+/g, ' ').slice(0, 120));
  printed = []; await route('#/customer/' + order.customer_id); const pb = all('#main button').find((b) => b.textContent.trim() === T('Print', 'پرنٹ')); if (pb) { pb.click(); await sleep(100); } console.log('ok   measurement card printed:', printed.length === 1);
  // language switch to the other language and re-render dashboard
  await api('settings.save', { language: LANG === 'en' ? 'ur' : 'en' });
  // logout / login
  await click(T('Log out', 'لاگ آؤٹ'), document);
  await waitFor(() => document.querySelector('form.login'), 'login form');
  console.log('ok   login screen dir=', document.documentElement.dir);
} catch (e) { problems.push('STEP FAILED: ' + e.message); console.log(document.getElementById('app').textContent.slice(0, 400)); }

console.log('\ntoasts:', toasts.filter((x) => x.includes('bad')).join('\n  '));
console.log(problems.length ? 'PROBLEMS:\n  ' + problems.join('\n  ') : 'NO PROBLEMS');
process.exit(0);
