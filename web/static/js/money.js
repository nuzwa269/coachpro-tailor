// Home screen, expenses and the accounts report.
import { state, call, t, nm, h, clear, btn, field, input, numInput, select, modal, toast, errText, busy, money, num, parseNum,
  fmtDate, today, addDays, monthStart, dateInput, isOwner, confirmBox, loadCatalog, saveCSV } from './core.js';
import { orderTable } from './orders.js';
import { printReport } from './print.js';

const go = (p) => { location.hash = '#/' + p; };

export async function pageDashboard(main) {
  await loadCatalog();
  const d = await call('dashboard.get');
  const tile = (label, value, cls, link) => h('a', { class: 'tile ' + (cls || ''), href: link ? '#/' + link : null }, h('small', null, label), h('b', null, value));
  main.append(h('div', { class: 'row between' }, h('h2', null, t('nav_dashboard'), h('small', { class: 'muted' }, ' — ' + fmtDate(d.today))),
    h('div', { class: 'row' }, btn('+ ' + t('nav_new_order'), () => go('new-order'), 'primary big'), btn('+ ' + t('new_customer'), () => go('customers')))),
  h('div', { class: 'tiles' },
    tile(t('due_today'), d.due_today.length, d.due_today.length ? 'warn' : '', 'orders?status=due_today'),
    tile(t('late_orders'), d.late.length, d.late.length ? 'bad' : '', 'orders?status=late'),
    tile(t('ready_to_deliver'), d.ready_count, 'good', 'orders?status=ready'),
    tile(t('trial_today'), d.trial_today.length, '', 'orders?status=trial_today'),
    tile(t('open_orders'), d.open_count, '', 'orders?status=open'),
    tile(t('today_collected'), money(d.today_collected), 'good'),
    tile(t('today_booked'), d.today_booked, ''),
    isOwner() ? tile(t('today_expenses'), money(d.today_expenses), '', 'expenses') : null,
    isOwner() ? tile(t('outstanding'), money(d.outstanding), d.outstanding > 0 ? 'warn' : '', 'orders?status=unpaid') : null),
  h('div', { class: 'card' }, h('h3', null, t('pieces_by_stage')), h('div', { class: 'stage-bar' },
    (state.catalog.stages || []).filter((s) => s.is_active).map((s) => h('div', { class: 'stage-cell' + (s.is_final ? ' final' : '') }, h('small', null, nm(s)), h('b', null, d.stage_counts[String(s.id)] || 0))))));
  if (d.late.length) main.append(h('div', { class: 'card' }, h('h3', { class: 'bad-text' }, t('late_orders')), orderTable(d.late)));
  if (d.due_today.length) main.append(h('div', { class: 'card' }, h('h3', null, t('due_today')), orderTable(d.due_today)));
  if (d.trial_today.length) main.append(h('div', { class: 'card' }, h('h3', null, t('trial_today')), orderTable(d.trial_today)));
  if (!d.late.length && !d.due_today.length && !d.trial_today.length) main.append(h('p', { class: 'muted center' }, t('all_clear')));
}

// ---------- expenses ----------
export async function pageExpenses(main) {
  await loadCatalog();
  const from = dateInput(monthStart(today())); const to = dateInput(today());
  const box = h('div');
  main.append(h('div', { class: 'row between' }, h('h2', null, t('nav_expenses')), btn('+ ' + t('add_expense'), () => expenseDialog(null, load), 'primary')),
    h('div', { class: 'row filters' }, h('span', null, t('period')), from, to, btn(t('show'), () => load())), box);
  async function load() {
    const rows = await call('expenses.list', { from: from.value, to: to.value });
    const total = rows.reduce((a, b) => a + b.amount, 0);
    const byCat = {};
    for (const e of rows) byCat[nm(e)] = (byCat[nm(e)] || 0) + e.amount;
    clear(box).append(
      h('div', { class: 'chips' }, Object.entries(byCat).map(([k, v]) => h('span', { class: 'chip' }, k + ': ' + money(v))), h('span', { class: 'chip strong' }, t('total') + ': ' + money(total))),
      rows.length ? h('table', { class: 'grid' }, h('thead', null, h('tr', null, [t('date'), t('category'), t('amount'), t('notes'), ''].map((x) => h('th', null, x)))),
        h('tbody', null, rows.map((e) => h('tr', null, h('td', null, fmtDate(e.spent_on)), h('td', null, nm(e)), h('td', { class: 'n' }, num(e.amount)), h('td', null, e.notes),
          h('td', { class: 'nowrap' }, btn(t('edit'), () => expenseDialog(e, load), 'small'),
            btn(t('delete'), async () => { if (await confirmBox(t('delete_expense_q'), t('delete'), true)) { await busy(null, () => call('expenses.delete', { id: e.id })); load(); } }, 'small danger')))))) : h('p', { class: 'muted' }, t('nothing_here')),
      rows.length ? btn(t('export_csv'), (ev) => saveCSV('expenses-' + from.value + '-' + to.value, [[t('date'), t('category'), t('amount'), t('notes')], ...rows.map((e) => [e.spent_on, nm(e), e.amount, e.notes])], ev.target), 'small') : null);
  }
  await load();
}
function expenseDialog(e0, after) {
  const e = Object.assign({ id: 0, category_id: 0, amount: '', spent_on: today(), notes: '' }, e0 || {});
  const cats = state.catalog.expense_categories.filter((c) => c.is_active || c.id === e.category_id);
  const cat = select(cats.map((c) => ({ value: c.id, label: nm(c) })), e.category_id || (cats[0] && cats[0].id));
  const amt = numInput({ value: e.amount }); const d = dateInput(e.spent_on); const notes = input({ value: e.notes });
  modal({ title: e.id ? t('edit_expense') : t('add_expense'), body: h('div', null, field(t('category'), cat), field(t('amount'), amt), field(t('date'), d), field(t('notes'), notes)),
    actions: [{ label: t('cancel'), onclick: (x) => x() }, { label: t('save'), cls: 'primary', onclick: async (x) => {
      try { await call('expenses.save', { id: e.id, category_id: +cat.value, amount: parseNum(amt.value), spent_on: d.value, notes: notes.value }); x(); toast(t('saved')); after(); }
      catch (er) { toast(errText(er), 'bad'); }
    } }] });
}

// ---------- reports ----------
export async function pageReports(main) {
  const td = today();
  const presets = [
    ['today', td, td], ['last_7_days', addDays(td, -6), td], ['this_month', monthStart(td), td],
    ['last_month', monthStart(addDays(monthStart(td), -1)), addDays(monthStart(td), -1)], ['this_year', td.slice(0, 4) + '-01-01', td],
  ];
  const from = dateInput(monthStart(td)); const to = dateInput(td);
  const box = h('div');
  main.append(h('h2', null, t('nav_reports')),
    h('div', { class: 'row filters wrap' }, presets.map(([k, a, b]) => btn(t('p_' + k), () => { from.value = a; to.value = b; load(); }, 'small')), from, to, btn(t('show'), () => load(), 'primary')), box);
  async function load() {
    const r = await call('reports.get', { from: from.value, to: to.value });
    const max = Math.max(1, ...r.daily_income.map((d) => d.amount));
    const kv = (rows) => h('table', { class: 'kv' }, rows.map(([a, b, c]) => h('tr', { class: c || '' }, h('th', null, a), h('td', { class: 'n' }, b))));
    clear(box).append(
      h('div', { class: 'row' }, btn(t('print'), () => printReport(r)), btn(t('export_csv'), (ev) => exportCSV(r, ev.target))),
      h('div', { class: 'tiles' },
        h('div', { class: 'tile good' }, h('small', null, t('income')), h('b', null, money(r.income))),
        h('div', { class: 'tile' }, h('small', null, t('expenses')), h('b', null, money(r.expenses))),
        h('div', { class: 'tile' }, h('small', null, t('worker_paid')), h('b', null, money(r.worker_paid))),
        h('div', { class: 'tile ' + (r.profit >= 0 ? 'good' : 'bad') }, h('small', null, t('profit')), h('b', null, money(r.profit))),
        h('div', { class: 'tile' }, h('small', null, t('booked_orders')), h('b', null, r.booked_count), h('small', null, money(r.booked_value))),
        h('div', { class: 'tile' }, h('small', null, t('delivered_orders')), h('b', null, r.delivered_count)),
        h('div', { class: 'tile warn' }, h('small', null, t('outstanding')), h('b', null, money(r.outstanding_sum)))),
      h('p', { class: 'hint' }, t('profit_hint')),
      r.daily_income.length ? h('div', { class: 'card' }, h('h3', null, t('daily_income')), h('div', { class: 'bars' }, r.daily_income.map((d) => h('div', { class: 'bar', title: fmtDate(d.day) + ': ' + money(d.amount) },
        h('div', { class: 'fill', style: { height: Math.round((d.amount / max) * 100) + '%' } }), h('small', null, d.day.slice(8)))))) : null,
      h('div', { class: 'grid2' },
        h('div', { class: 'card' }, h('h3', null, t('income_by_method')), kv(Object.entries(r.income_by_method || {}).map(([k, v]) => [t('pay_' + k), money(v)]))),
        h('div', { class: 'card' }, h('h3', null, t('expenses_by_category')), kv(r.expenses_by_category.map((c) => [nm(c), money(c.amount)]))),
        h('div', { class: 'card' }, h('h3', null, t('workers')), h('table', { class: 'grid' }, h('thead', null, h('tr', null, [t('worker'), t('pieces'), t('work_earned'), t('paid')].map((x) => h('th', null, x)))),
          h('tbody', null, r.workers.map((w) => h('tr', null, h('td', null, w.name), h('td', { class: 'n' }, w.pieces), h('td', { class: 'n' }, num(w.earned)), h('td', { class: 'n' }, num(w.paid))))))),
        h('div', { class: 'card' }, h('h3', null, t('garments_booked')), h('table', { class: 'grid' }, h('tbody', null, r.garments.map((g) => h('tr', null, h('td', null, nm(g)), h('td', { class: 'n' }, g.qty), h('td', { class: 'n' }, num(g.amount)))))))),
      h('div', { class: 'card' }, h('h3', null, t('outstanding') + ' (' + r.outstanding.length + ')'), orderTable(r.outstanding)));
  }
  await load();
}
function exportCSV(r, button) {
  const rows = [[t('accounts_report'), r.from, r.to], [], [t('income'), r.income], [t('expenses'), r.expenses], [t('worker_paid'), r.worker_paid], [t('profit'), r.profit], [],
    [t('payments')], [t('date'), t('order_no'), t('customer'), t('pay_method'), t('amount')],
    ...r.payments.map((p) => [p.paid_on, p.order_no, p.customer, t('pay_' + p.method), p.amount]), [],
    [t('expenses_by_category')], ...r.expenses_by_category.map((c) => [nm(c), c.amount]), [],
    [t('workers')], [t('worker'), t('pieces'), t('work_earned'), t('paid')], ...r.workers.map((w) => [w.name, w.pieces, w.earned, w.paid]), [],
    [t('outstanding')], [t('order_no'), t('customer'), t('phone'), t('due_on'), t('balance')], ...r.outstanding.map((o) => [o.order_no, o.customer_name, o.customer_phone, o.due_on, o.balance])];
  return saveCSV('report-' + r.from + '-' + r.to, rows, button);
}
