// A4 printouts: customer receipt, cutting/measurement slip (no money),
// worker slip and the accounts report. They are built in #print and
// sent to the printer with window.print().
import { state, t, tIn, nm, h, clear, num, fmtDate, toUrduDigits, stageName } from './core.js';

function sheetHeader(lang, title) {
  const s = state.settings;
  const shop = lang === 'en' ? (s.shop_name_en || s.shop_name_ur) : (s.shop_name_ur || s.shop_name_en);
  return h('div', { class: 'p-head' },
    s.logo && s.receipt_show_logo !== '0' ? h('img', { src: s.logo, class: 'p-logo', alt: '' }) : null,
    h('div', { class: 'p-shop' }, h('div', { class: 'p-name' }, shop),
      s.address ? h('div', null, s.address) : null,
      h('div', { dir: 'ltr' }, [s.phone, s.whatsapp && s.whatsapp !== s.phone ? 'WhatsApp ' + s.whatsapp : ''].filter(Boolean).join('  ·  '))),
    h('div', { class: 'p-title' }, title));
}
function go(sheet, lang) {
  const p = clear(document.getElementById('print'));
  sheet.setAttribute('dir', lang === 'ur' ? 'rtl' : 'ltr');
  sheet.setAttribute('lang', lang);
  p.append(sheet);
  if (lang === 'ur' && state.settings.receipt_urdu_digits === '1') {
    const walk = (n) => { for (const c of n.childNodes) { if (c.nodeType === 3) { if (!c.parentElement.closest('[dir=ltr]')) c.nodeValue = toUrduDigits(c.nodeValue); } else walk(c); } };
    walk(sheet);
  }
  setTimeout(() => window.print(), 50);
}
function measureTable(items, lang) {
  return items.map((it, i) => h('div', { class: 'p-item' },
    h('div', { class: 'p-item-head' }, h('b', null, (i + 1) + '. ' + nm(it, lang)), ' × ' + it.qty),
    it.measurements.length ? h('table', { class: 'p-measure' }, h('tr', null, it.measurements.map((m) => h('th', null, nm(m, lang)))),
      h('tr', null, it.measurements.map((m) => h('td', null, m.value ? m.value + (m.unit ? ' ' + m.unit : '') : '—')))) : null,
    it.design.length ? h('div', { class: 'p-design' }, it.design.map((d) => h('span', null, nm({ name_ur: d.group_ur, name_en: d.group_en }, lang) + ': ' + nm(d, lang)))) : null,
    it.fabric_note || it.notes ? h('div', { class: 'p-note' }, [it.fabric_note, it.notes].filter(Boolean).join(' — ')) : null));
}

export function printReceipt(o) {
  const lang = state.settings.receipt_lang === 'en' ? 'en' : 'ur';
  const T = (k, v) => tIn(lang, k, v);
  const cur = state.settings.currency || 'Rs';
  const m = (n) => cur + ' ' + num(n);
  const rows = o.items.map((it, i) => h('tr', null, h('td', null, i + 1), h('td', null, nm(it, lang),
    it.design.length ? h('small', null, ' (' + it.design.map((d) => nm(d, lang)).join('، ') + ')') : null),
  h('td', { class: 'n' }, it.qty), h('td', { class: 'n' }, num(it.rate + it.design_extra)), h('td', { class: 'n' }, num(it.amount))));
  const tot = [[T('subtotal'), m(o.items.reduce((a, b) => a + b.amount, 0))]];
  if (o.urgent_fee) tot.push([T('urgent_fee'), m(o.urgent_fee)]);
  if (o.discount) tot.push([T('discount'), '− ' + m(o.discount)]);
  tot.push([T('total'), m(o.total)], [T('paid'), m(o.paid)], [T('balance'), m(o.balance)]);
  const sheet = h('div', { class: 'sheet receipt' }, sheetHeader(lang, T('receipt')),
    h('table', { class: 'p-info' },
      h('tr', null, h('th', null, T('order_no')), h('td', { class: 'big' }, o.order_no), h('th', null, T('booked_on')), h('td', null, fmtDate(o.booked_on))),
      h('tr', null, h('th', null, T('customer')), h('td', null, o.customer_name), h('th', null, T('due_on')), h('td', { class: 'big' }, fmtDate(o.due_on))),
      h('tr', null, h('th', null, T('phone')), h('td', { dir: 'ltr' }, o.customer_phone), h('th', null, o.trial_on ? T('trial_on') : ''), h('td', null, fmtDate(o.trial_on)))),
    h('table', { class: 'p-lines' }, h('thead', null, h('tr', null, h('th', null, '#'), h('th', null, T('garment')), h('th', null, T('qty')), h('th', null, T('rate')), h('th', null, T('amount')))), h('tbody', null, rows)),
    h('table', { class: 'p-total' }, tot.map(([a, b], i) => h('tr', { class: i >= tot.length - 1 ? 'strong' : '' }, h('th', null, a), h('td', { class: 'n' }, b)))),
    o.payments && o.payments.length ? h('div', { class: 'p-pays' }, o.payments.map((p) => h('span', null, fmtDate(p.paid_on) + ': ' + m(p.amount) + ' (' + T('pay_' + p.method) + ')'))) : null,
    o.notes ? h('div', { class: 'p-note' }, o.notes) : null,
    state.settings.receipt_footer ? h('div', { class: 'p-foot' }, state.settings.receipt_footer) : null,
    h('div', { class: 'p-sign row between' }, h('span', null, T('signature') + ': ____________'), h('span', { class: 'muted' }, 'Coachpro Tailor')),
    // tear-off counter copy for the shop's work bag
    h('div', { class: 'p-cut' }, '✂ - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - -'),
    h('div', { class: 'p-tag row between' }, h('b', { class: 'big' }, '#' + o.order_no), h('span', null, o.customer_name),
      h('span', null, T('due_on') + ': ' + fmtDate(o.due_on)), h('span', null, T('balance') + ': ' + m(o.balance))));
  go(sheet, lang);
}

export function printSlip(o) {
  const lang = state.lang;
  const sheet = h('div', { class: 'sheet slip' }, sheetHeader(lang, t('cutting_slip')),
    h('table', { class: 'p-info' },
      h('tr', null, h('th', null, t('order_no')), h('td', { class: 'big' }, o.order_no), h('th', null, t('due_on')), h('td', { class: 'big' }, fmtDate(o.due_on))),
      h('tr', null, h('th', null, t('customer')), h('td', null, o.customer_name), h('th', null, o.trial_on ? t('trial_on') : ''), h('td', null, fmtDate(o.trial_on)))),
    measureTable(o.items, lang),
    o.notes ? h('div', { class: 'p-note' }, o.notes) : null);
  go(sheet, lang);
}

export function printMeasurement(customer, garment, m) {
  const lang = state.lang;
  const fields = garment.fields.map((f) => ({ name_ur: f.name_ur, name_en: f.name_en, unit: f.unit, value: m.values[String(f.id)] || '' }));
  const sheet = h('div', { class: 'sheet slip' }, sheetHeader(lang, t('measurement_card')),
    h('table', { class: 'p-info' }, h('tr', null, h('th', null, t('customer')), h('td', null, customer.name), h('th', null, t('phone')), h('td', { dir: 'ltr' }, customer.phone)),
      h('tr', null, h('th', null, t('garment')), h('td', null, nm(garment)), h('th', null, t('taken_on')), h('td', null, fmtDate(m.taken_on)))),
    measureTable([{ name_ur: garment.name_ur, name_en: garment.name_en, qty: 1, measurements: fields, design: [], notes: m.notes }], lang));
  go(sheet, lang);
}

export function printWorkerSlip(l) {
  const lang = state.lang;
  const cur = state.settings.currency || 'Rs';
  const m = (n) => cur + ' ' + num(n);
  const sheet = h('div', { class: 'sheet' }, sheetHeader(lang, t('worker_slip')),
    h('table', { class: 'p-info' }, h('tr', null, h('th', null, t('worker')), h('td', { class: 'big' }, l.worker.name), h('th', null, t('period')), h('td', null, fmtDate(l.from) + ' — ' + fmtDate(l.to)))),
    h('table', { class: 'p-lines' }, h('thead', null, h('tr', null, h('th', null, t('date')), h('th', null, t('order_no')), h('th', null, t('garment')), h('th', null, t('task')), h('th', null, t('qty')), h('th', null, t('rate')), h('th', null, t('amount')))),
      h('tbody', null, l.done.map((a) => h('tr', null, h('td', null, fmtDate(a.done_on)), h('td', null, a.order_no), h('td', null, nm(a)), h('td', null, a.task), h('td', { class: 'n' }, a.qty), h('td', { class: 'n' }, num(a.rate)), h('td', { class: 'n' }, num(a.amount)))))),
    h('table', { class: 'p-total' },
      h('tr', null, h('th', null, t('opening_balance')), h('td', { class: 'n' }, m(l.opening))),
      h('tr', null, h('th', null, t('work_earned')), h('td', { class: 'n' }, m(l.earned_period))),
      h('tr', null, h('th', null, t('paid_in_period')), h('td', { class: 'n' }, '− ' + m(l.paid_period + l.advance_period))),
      h('tr', { class: 'strong' }, h('th', null, t('closing_balance')), h('td', { class: 'n' }, m(l.closing)))),
    l.payments.length ? h('div', { class: 'p-pays' }, l.payments.map((p) => h('span', null, fmtDate(p.paid_on) + ': ' + m(p.amount) + ' (' + t('wp_' + p.kind) + ')'))) : null,
    h('div', { class: 'p-sign row between' }, h('span', null, t('worker_signature') + ': ____________'), h('span', null, t('owner_signature') + ': ____________')));
  go(sheet, lang);
}

export function printReport(r) {
  const lang = state.lang;
  const cur = state.settings.currency || 'Rs';
  const m = (n) => cur + ' ' + num(n);
  const kv = (rows) => h('table', { class: 'p-total wide' }, rows.map(([a, b, c]) => h('tr', { class: c || '' }, h('th', null, a), h('td', { class: 'n' }, b))));
  const sheet = h('div', { class: 'sheet' }, sheetHeader(lang, t('accounts_report')),
    h('p', { class: 'center' }, fmtDate(r.from) + ' — ' + fmtDate(r.to)),
    kv([[t('income'), m(r.income)], [t('expenses'), '− ' + m(r.expenses)], [t('worker_paid'), '− ' + m(r.worker_paid)], [t('profit'), m(r.profit), 'strong'],
      [t('booked_orders'), r.booked_count + ' (' + m(r.booked_value) + ')'], [t('delivered_orders'), r.delivered_count], [t('outstanding'), m(r.outstanding_sum)]]),
    h('h4', null, t('income_by_method')), kv(Object.entries(r.income_by_method || {}).map(([k, v]) => [t('pay_' + k), m(v)])),
    h('h4', null, t('expenses_by_category')), kv(r.expenses_by_category.map((c) => [nm(c), m(c.amount)])),
    h('h4', null, t('workers')), h('table', { class: 'p-lines' }, h('tr', null, h('th', null, t('worker')), h('th', null, t('pieces')), h('th', null, t('work_earned')), h('th', null, t('paid'))),
      r.workers.map((w) => h('tr', null, h('td', null, w.name), h('td', { class: 'n' }, w.pieces), h('td', { class: 'n' }, num(w.earned)), h('td', { class: 'n' }, num(w.paid))))),
    h('h4', null, t('garments_booked')), h('table', { class: 'p-lines' }, r.garments.map((g) => h('tr', null, h('td', null, nm(g)), h('td', { class: 'n' }, g.qty), h('td', { class: 'n' }, num(g.amount))))));
  go(sheet, lang);
}
export { stageName };
