// Customers (with measurement history) and workers (rates, work, wages).
import { state, call, t, nm, h, clear, btn, field, input, numInput, select, modal, toast, errText, busy, money, num, parseNum,
  fmtDate, today, monthStart, dateInput, isOwner, garment, activeGarments, confirmBox, loadCatalog } from './core.js';
import { orderTable } from './orders.js';
import { printMeasurement, printWorkerSlip } from './print.js';

const go = (p) => { location.hash = '#/' + p; };

// ---------- customers ----------
export function customerDialog(c0, after) {
  const c = Object.assign({ id: 0, name: '', phone: '', address: '', notes: '' }, c0 || {});
  const name = input({ value: c.name }); const phone = input({ value: c.phone, dir: 'ltr', inputmode: 'tel' });
  const addr = input({ value: c.address }); const notes = h('textarea', { rows: 2 }, c.notes);
  const warn = h('div');
  phone.addEventListener('change', async () => {
    if (c.id) return;
    clear(warn);
    try {
      const same = await call('customers.byPhone', { phone: phone.value });
      if (same.length) warn.append(h('div', { class: 'banner warn' }, t('same_phone'), ' ', same.map((x) => h('a', { href: '#', onclick: (e) => { e.preventDefault(); dlg.close(); after(x.id); } }, x.name + ' '))));
    } catch { }
  });
  const dlg = modal({ title: c.id ? t('edit_customer') : t('new_customer'), body: h('div', null, field(t('name'), name), field(t('phone'), phone), warn, field(t('address'), addr), field(t('notes'), notes)),
    actions: [{ label: t('cancel'), onclick: (x) => x() }, { label: t('save'), cls: 'primary', onclick: async (x) => {
      try { const id = await call('customers.save', { id: c.id, name: name.value, phone: phone.value, address: addr.value, notes: notes.value }); x(); toast(t('saved')); after && after(id); }
      catch (e) { toast(errText(e), 'bad'); }
    } }] });
}

export async function pageCustomers(main, p) {
  const q = input({ type: 'search', placeholder: t('find_customer_ph'), value: p.q || '' });
  const list = h('div');
  main.append(h('div', { class: 'row between' }, h('h2', null, t('nav_customers')), btn('+ ' + t('new_customer'), () => customerDialog(null, (id) => go('customer/' + id)), 'primary')), q, list);
  const load = async () => {
    const rows = await call('customers.list', { q: q.value, limit: 300 });
    clear(list);
    if (!rows.length) return list.append(h('p', { class: 'muted' }, t('nothing_here')));
    list.append(h('table', { class: 'grid click' }, h('thead', null, h('tr', null, [t('name'), t('phone'), t('orders'), t('balance'), t('since')].map((x) => h('th', null, x)))),
      h('tbody', null, rows.map((c) => h('tr', { onclick: () => go('customer/' + c.id) }, h('td', null, h('b', null, c.name)), h('td', { dir: 'ltr' }, c.phone), h('td', { class: 'n' }, c.orders),
        h('td', { class: 'n ' + (c.balance > 0 ? 'bad-text' : '') }, num(c.balance)), h('td', null, fmtDate(c.created_at)))))));
  };
  let timer;
  q.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(load, 250); });
  q.focus();
  await load();
}

export async function pageCustomer(main, id) {
  await loadCatalog();
  const d = await call('customers.get', { id });
  const c = d.customer;
  const reload = () => { clear(main); pageCustomer(main, id); };
  main.append(h('div', { class: 'row between' }, h('h2', null, c.name),
    h('div', { class: 'row' }, btn('+ ' + t('nav_new_order'), () => go('new-order?customer=' + id), 'primary'),
      btn(t('edit'), () => customerDialog(c, reload)),
      isOwner() && !d.orders.length ? btn(t('delete'), async () => { if (await confirmBox(t('delete_customer_q'), t('delete'), true)) { await busy(null, () => call('customers.delete', { id })); go('customers'); } }, 'danger') : null)),
  h('div', { class: 'card grid3' }, h('div', null, h('small', { class: 'muted' }, t('phone')), h('div', { dir: 'ltr' }, c.phone || '—')),
    h('div', null, h('small', { class: 'muted' }, t('address')), h('div', null, c.address || '—')),
    h('div', null, h('small', { class: 'muted' }, t('balance')), h('div', { class: c.balance > 0 ? 'bad-text' : '' }, money(c.balance))),
    c.notes ? h('div', null, h('small', { class: 'muted' }, t('notes')), h('div', null, c.notes)) : null));

  // latest measurement per garment, with history
  const byG = {};
  for (const m of d.measurements) (byG[m.garment_type_id] = byG[m.garment_type_id] || []).push(m);
  const mBox = h('div', { class: 'card' }, h('div', { class: 'row between' }, h('h3', null, t('measurements')),
    h('div', { class: 'row' }, h('span', null, t('add_measurement') + ':'), activeGarments().map((g) => btn('+ ' + nm(g), () => measureDialog(c, g, byG[g.id] ? byG[g.id][0] : null, reload), 'small')))));
  const gids = Object.keys(byG);
  if (!gids.length) mBox.append(h('p', { class: 'muted' }, t('no_measurements')));
  for (const gid of gids) {
    const g = garment(+gid);
    if (!g) continue;
    const ms = byG[gid];
    const latest = ms[0];
    mBox.append(h('div', { class: 'measure-block' },
      h('div', { class: 'row between' }, h('h4', null, nm(g), h('small', { class: 'muted' }, ' — ' + fmtDate(latest.taken_on))),
        h('div', { class: 'row' }, btn(t('print'), () => printMeasurement(c, g, latest), 'small'), btn(t('new_version'), () => measureDialog(c, g, latest, reload), 'small'),
          ms.length > 1 ? btn(t('history') + ' (' + ms.length + ')', () => historyDialog(c, g, ms, reload), 'small') : null)),
      h('div', { class: 'measure-view' }, g.fields.map((f) => h('div', null, h('small', null, nm(f)), h('b', { dir: 'ltr' }, latest.values[String(f.id)] || '—')))),
      latest.notes ? h('div', { class: 'muted' }, latest.notes) : null));
  }
  main.append(mBox, h('div', { class: 'card' }, h('h3', null, t('orders')), orderTable(d.orders)));
}

function measureDialog(c, g, prev, after) {
  const vals = Object.assign({}, prev ? prev.values : {});
  const notes = h('textarea', { rows: 2 }, '');
  const date = dateInput(today());
  modal({ wide: true, title: t('measurements') + ' — ' + nm(g) + ' — ' + c.name, body: h('div', null,
    prev ? h('p', { class: 'hint' }, t('prefilled_from', { date: fmtDate(prev.taken_on) })) : null,
    h('div', { class: 'measure-grid' }, g.fields.map((f) => field(nm(f) + (f.unit ? ' (' + f.unit + ')' : ''), input({ value: vals[String(f.id)] || '', class: 'measure', dir: 'ltr', oninput: (e) => { vals[String(f.id)] = e.target.value; } })))),
    h('div', { class: 'grid2' }, field(t('taken_on'), date), field(t('notes'), notes))),
  actions: [{ label: t('cancel'), onclick: (x) => x() }, { label: t('save'), cls: 'primary', onclick: async (x) => {
    try { await call('measurements.save', { customer_id: c.id, garment_type_id: g.id, values: vals, taken_on: date.value, notes: notes.value }); x(); toast(t('saved')); after(); }
    catch (e) { toast(errText(e), 'bad'); }
  } }] });
}
function historyDialog(c, g, ms, after) {
  const tbl = h('table', { class: 'grid' }, h('thead', null, h('tr', null, h('th', null, t('date')), g.fields.map((f) => h('th', null, nm(f))), h('th'))),
    h('tbody', null, ms.map((m) => h('tr', null, h('td', null, fmtDate(m.taken_on)), g.fields.map((f) => h('td', { dir: 'ltr' }, m.values[String(f.id)] || '')),
      h('td', { class: 'nowrap' }, btn(t('print'), () => printMeasurement(c, g, m), 'small'),
        btn(t('delete'), async () => { if (await confirmBox(t('delete_measurement_q'), t('delete'), true)) { await busy(null, () => call('measurements.delete', { id: m.id })); dlg.close(); after(); } }, 'small danger'))))));
  const dlg = modal({ wide: true, title: t('history') + ' — ' + nm(g), body: h('div', { class: 'scroll-x' }, tbl), actions: [{ label: t('close'), onclick: (x) => x() }] });
}

// ---------- workers ----------
function workerDialog(w0, after) {
  const w = Object.assign({ id: 0, name: '', phone: '', skill: '', is_active: true, rates: {} }, w0 || {});
  const name = input({ value: w.name }); const phone = input({ value: w.phone, dir: 'ltr' }); const skill = input({ value: w.skill });
  const active = h('input', { type: 'checkbox', checked: w.is_active });
  const rates = Object.assign({}, w.rates || {});
  const rateBox = h('div', { class: 'grid3' }, activeGarments().map((g) => field(nm(g), numInput({ value: rates[g.id] || '', oninput: (e) => { rates[g.id] = parseNum(e.target.value); } }))));
  modal({ title: w.id ? t('edit_worker') : t('new_worker'), wide: true, body: h('div', null, h('div', { class: 'grid3' }, field(t('name'), name), field(t('phone'), phone), field(t('skill'), skill)),
    h('label', { class: 'check' }, active, t('active')), h('h4', null, t('piece_rates')), h('p', { class: 'hint' }, t('piece_rates_hint')), rateBox),
  actions: [{ label: t('cancel'), onclick: (x) => x() }, { label: t('save'), cls: 'primary', onclick: async (x) => {
    const rr = {}; for (const k in rates) if (rates[k] > 0) rr[k] = rates[k];
    try { const id = await call('workers.save', { id: w.id, name: name.value, phone: phone.value, skill: skill.value, is_active: active.checked, rates: rr }); x(); toast(t('saved')); after(id); }
    catch (e) { toast(errText(e), 'bad'); }
  } }] });
}
export async function pageWorkers(main) {
  await loadCatalog();
  const ws = await call('workers.list');
  main.append(h('div', { class: 'row between' }, h('h2', null, t('nav_workers')), isOwner() ? btn('+ ' + t('new_worker'), () => workerDialog(null, (id) => go('worker/' + id)), 'primary') : null));
  if (!ws.length) return main.append(h('p', { class: 'muted' }, t('no_workers')));
  main.append(h('table', { class: 'grid click' }, h('thead', null, h('tr', null, h('th', null, t('name')), h('th', null, t('skill')), h('th', null, t('open_work')),
    isOwner() ? [h('th', null, t('work_earned')), h('th', null, t('paid')), h('th', null, t('balance_due'))] : null)),
  h('tbody', null, ws.map((w) => h('tr', { class: w.is_active ? '' : 'off', onclick: () => isOwner() && go('worker/' + w.id) }, h('td', null, h('b', null, w.name), h('br'), h('small', { dir: 'ltr' }, w.phone)),
    h('td', null, w.skill), h('td', { class: 'n' }, w.open_work),
    isOwner() ? [h('td', { class: 'n' }, num(w.earned)), h('td', { class: 'n' }, num(w.paid)), h('td', { class: 'n ' + (w.balance > 0 ? 'bad-text' : '') }, num(w.balance))] : null)))));
}
export async function pageWorker(main, id) {
  await loadCatalog();
  const from = dateInput(monthStart(today())); const to = dateInput(today());
  const box = h('div');
  const ws = await call('workers.list');
  const w = ws.find((x) => x.id === id);
  if (!w) return main.append(h('p', null, t('err_not_found')));
  const reload = () => { clear(main); pageWorker(main, id); };
  main.append(h('div', { class: 'row between' }, h('h2', null, w.name, w.is_active ? '' : ' (' + t('inactive') + ')'),
    h('div', { class: 'row' }, btn(t('pay_wages'), () => payDialog(w, 'payment', reload), 'primary'), btn(t('give_advance'), () => payDialog(w, 'advance', reload)), btn(t('edit'), () => workerDialog(w, reload)))),
  h('div', { class: 'card grid3' }, h('div', null, h('small', { class: 'muted' }, t('work_earned')), h('div', null, money(w.earned))),
    h('div', null, h('small', { class: 'muted' }, t('paid')), h('div', null, money(w.paid))),
    h('div', null, h('small', { class: 'muted' }, t('balance_due')), h('b', { class: w.balance > 0 ? 'bad-text' : '' }, money(w.balance)))),
  h('div', { class: 'row filters' }, h('span', null, t('period')), from, to, btn(t('show'), () => load())), box);
  let ledger;
  async function load() {
    ledger = await call('workers.ledger', { id, from: from.value, to: to.value });
    const l = ledger;
    clear(box).append(
      h('div', { class: 'row' }, btn(t('print_worker_slip'), () => printWorkerSlip(l))),
      h('div', { class: 'card' }, h('h3', null, t('pending_work') + ' (' + l.pending.length + ')'),
        l.pending.length ? h('table', { class: 'grid' }, h('tbody', null, l.pending.map((a) => h('tr', null, h('td', null, h('a', { href: '#', onclick: (e) => { e.preventDefault(); openOrderNo(a.order_no); } }, '#' + a.order_no)), h('td', null, nm(a)), h('td', null, a.task), h('td', { class: 'n' }, a.qty), h('td', { class: 'n' }, num(a.amount)), h('td', null, fmtDate(a.assigned_on)),
          h('td', null, btn(t('mark_done'), () => busy(null, () => call('workers.setDone', { id: a.id, done: true })).then(reload), 'small')))))) : h('p', { class: 'muted' }, t('nothing_here'))),
      h('div', { class: 'card' }, h('h3', null, t('work_done_period')),
        h('table', { class: 'grid' }, h('thead', null, h('tr', null, [t('date'), t('order_no'), t('garment'), t('task'), t('qty'), t('rate'), t('amount')].map((x) => h('th', null, x)))),
          h('tbody', null, l.done.map((a) => h('tr', null, h('td', null, fmtDate(a.done_on)), h('td', null, a.order_no), h('td', null, nm(a)), h('td', null, a.task), h('td', { class: 'n' }, a.qty), h('td', { class: 'n' }, num(a.rate)), h('td', { class: 'n' }, num(a.amount))))))),
      h('div', { class: 'card' }, h('h3', null, t('payments')),
        h('table', { class: 'grid' }, h('tbody', null, l.payments.map((p) => h('tr', null, h('td', null, fmtDate(p.paid_on)), h('td', null, t('wp_' + p.kind)), h('td', { class: 'n' }, money(p.amount)), h('td', null, p.note),
          h('td', null, btn(t('delete'), async () => { if (await confirmBox(t('delete_payment_q'), t('delete'), true)) { await busy(null, () => call('workers.deletePayment', { id: p.id })); reload(); } }, 'small danger')))))),
        h('table', { class: 'kv totals-table' },
          h('tr', null, h('th', null, t('opening_balance')), h('td', { class: 'n' }, money(l.opening))),
          h('tr', null, h('th', null, t('work_earned')), h('td', { class: 'n' }, money(l.earned_period))),
          h('tr', null, h('th', null, t('paid_in_period')), h('td', { class: 'n' }, money(l.paid_period + l.advance_period))),
          h('tr', { class: 'strong' }, h('th', null, t('closing_balance')), h('td', { class: 'n' }, money(l.closing))))));
  }
  await load();
}
function payDialog(w, kind, after) {
  const amt = numInput({ value: kind === 'payment' && w.balance > 0 ? w.balance : '' }); const d = dateInput(today()); const note = input();
  modal({ title: (kind === 'advance' ? t('give_advance') : t('pay_wages')) + ' — ' + w.name, body: h('div', null, h('p', null, t('balance_due') + ': ', h('b', null, money(w.balance))),
    field(t('amount'), amt), field(t('date'), d), field(t('note'), note)),
  actions: [{ label: t('cancel'), onclick: (x) => x() }, { label: t('save'), cls: 'primary', onclick: async (x) => {
    try { await call('workers.pay', { worker_id: w.id, amount: parseNum(amt.value), kind, paid_on: d.value, note: note.value }); x(); toast(t('saved')); after(); }
    catch (e) { toast(errText(e), 'bad'); }
  } }] });
}

async function openOrderNo(no) {
  try { go('order/' + await call('orders.byNo', { no })); } catch (e) { toast(errText(e), 'bad'); }
}
