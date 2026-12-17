// Orders: new/edit form, list, order page (stages, workers, payments,
// delivery) and the work board.
import { state, call, t, nm, h, $, clear, btn, field, input, numInput, select, modal, toast, errText, busy, money, num, parseNum,
  fmtDate, today, addDays, dateInput, isOwner, garment, activeGarments, activeStages, stageName, payMethods, resizeImage, confirmBox, quiet, loadCatalog } from './core.js';
import { printReceipt, printSlip } from './print.js';
import { customerDialog } from './people.js';

const go = (p) => { location.hash = '#/' + p; };

// ---------- new / edit order ----------
export async function pageOrderForm(main, id, p) {
  await loadCatalog();
  let order = null;
  if (id) {
    order = await call('orders.get', { id });
    if (order.status !== 'open') { main.append(h('div', { class: 'banner warn' }, t('only_open_edit'))); return; }
  }
  const st = {
    customer: order ? order.customer : null, measurements: [],
    booked_on: order ? order.booked_on : today(), trial_on: order ? order.trial_on : '', due_on: order ? order.due_on : '', dueTouched: !!order,
    discount: order ? order.discount : 0, urgent_fee: order ? order.urgent_fee : 0, notes: order ? order.notes : '',
    advance: 0, advance_method: 'cash', save_measurements: true,
    items: order ? order.items.map((it) => ({
      id: it.id, garment_type_id: it.garment_type_id, qty: it.qty, rate: it.rate, option_ids: it.design.map((d) => d.option_id),
      values: Object.fromEntries(it.measurements.map((m) => [String(m.field_id), m.value])), fabric_source: it.fabric_source, fabric_note: it.fabric_note,
      notes: it.notes, has_photo: it.has_photo, photo: '', remove_photo: false, locked: it.assignments.some((a) => a.done_on),
    })) : [],
  };
  if (!id && p.customer) {
    const c = await call('customers.get', { id: +p.customer });
    st.customer = c.customer; st.measurements = c.measurements;
  } else if (order) {
    st.measurements = (await call('customers.get', { id: order.customer_id })).measurements;
  }

  const custBox = h('div', { class: 'card' }); const itemsBox = h('div'); const totalBox = h('div', { class: 'card totals' });
  const head = h('div', { class: 'row between' }, h('h2', null, id ? t('edit_order') + ' #' + order.order_no : t('nav_new_order')));
  main.append(head, custBox, itemsBox, totalBox);

  const lastMeasure = (gid) => st.measurements.find((m) => m.garment_type_id === gid);
  const drawCustomer = () => {
    clear(custBox);
    if (st.customer) {
      const c = st.customer;
      custBox.append(h('div', { class: 'row between' }, h('div', null, h('b', { class: 'big' }, c.name), ' ', h('span', { dir: 'ltr' }, c.phone),
        c.balance > 0 ? h('span', { class: 'chip warn' }, t('old_balance') + ': ' + money(c.balance)) : null),
      id ? null : btn(t('change'), () => { st.customer = null; st.measurements = []; drawCustomer(); }, 'small')));
      return;
    }
    const q = input({ placeholder: t('find_customer_ph'), type: 'search' });
    const res = h('div', { class: 'pick-list' });
    let timer;
    const search = async () => {
      const list = await call('customers.list', { q: q.value, limit: 8 });
      clear(res);
      for (const c of list) res.append(h('button', { type: 'button', class: 'pick', onclick: () => pick(c.id) }, h('b', null, c.name), ' ', h('span', { dir: 'ltr' }, c.phone), c.orders ? h('small', null, ' · ' + t('n_orders', { n: c.orders })) : null));
      if (!list.length && q.value.trim()) res.append(h('div', { class: 'muted' }, t('no_customer_found')));
    };
    const pick = async (cid) => { const c = await call('customers.get', { id: cid }); st.customer = c.customer; st.measurements = c.measurements; drawCustomer(); fillFromMeasurements(); drawItems(); };
    q.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(() => quiet(search()), 200); });
    custBox.append(h('h3', null, t('customer')), h('div', { class: 'row' }, q, btn('+ ' + t('new_customer'), () => customerDialog({ name: /^[0-9+\-\s۰-۹]+$/.test(q.value) ? '' : q.value, phone: /^[0-9+\-\s۰-۹]+$/.test(q.value) ? q.value : '' }, (cid) => pick(cid)), 'primary')), res);
    q.focus(); quiet(search());
  };
  const fillFromMeasurements = () => {
    for (const it of st.items) {
      if (Object.values(it.values || {}).some((v) => v)) continue;
      const m = lastMeasure(it.garment_type_id);
      if (m) it.values = Object.assign({}, m.values);
    }
  };
  const recalcDue = () => {
    if (st.dueTouched) return;
    let days = 0;
    for (const it of st.items) { const g = garment(it.garment_type_id); if (g && g.default_days > days) days = g.default_days; }
    st.due_on = addDays(st.booked_on, days || parseInt(state.settings.delivery_days || '7', 10));
  };
  const itemAmount = (it) => {
    const g = garment(it.garment_type_id); if (!g) return 0;
    const extra = g.options.filter((o) => it.option_ids.includes(o.id)).reduce((a, o) => a + o.extra_price, 0);
    return (it.qty || 0) * ((it.rate || 0) + extra);
  };
  const addItem = (gid) => {
    const g = garment(gid);
    const m = lastMeasure(gid);
    st.items.push({ id: 0, garment_type_id: gid, qty: 1, rate: g.base_rate, option_ids: [], values: m ? Object.assign({}, m.values) : {}, fabric_source: 'customer', fabric_note: '', notes: '', photo: '' });
    recalcDue(); drawItems();
  };

  const drawItems = () => {
    clear(itemsBox);
    st.items.forEach((it, idx) => {
      const g = garment(it.garment_type_id);
      if (!g) return;
      const amount = h('b', { class: 'amount' }, money(itemAmount(it)));
      const upd = () => { amount.textContent = money(itemAmount(it)); drawTotals(); };
      const groups = {};
      for (const o of g.options) { const k = o.group_ur + '|' + o.group_en; (groups[k] = groups[k] || []).push(o); }
      const designBox = h('div', { class: 'grid4' }, Object.entries(groups).map(([k, opts]) => {
        const [gu, ge] = k.split('|');
        const cur = opts.find((o) => it.option_ids.includes(o.id));
        const sel = select([{ value: '', label: '—' }, ...opts.map((o) => ({ value: o.id, label: nm(o) + (o.extra_price ? ' (+' + num(o.extra_price) + ')' : '') }))], cur ? cur.id : '');
        sel.addEventListener('change', () => {
          it.option_ids = it.option_ids.filter((x) => !opts.some((o) => o.id === x));
          if (sel.value) it.option_ids.push(+sel.value);
          upd();
        });
        return field(nm({ name_ur: gu, name_en: ge }), sel);
      }));
      const m = lastMeasure(g.id);
      const measureBox = h('div', { class: 'measure-grid' }, g.fields.map((f) => field(nm(f) + (f.unit ? ' (' + f.unit + ')' : ''),
        input({ value: it.values[String(f.id)] || '', class: 'measure', dir: 'ltr', oninput: (e) => { it.values[String(f.id)] = e.target.value; } }))));
      const photoBox = h('div', { class: 'row' });
      const drawPhoto = () => {
        clear(photoBox);
        if (it.photo) photoBox.append(h('img', { src: it.photo, class: 'thumb', alt: '' }), btn(t('remove'), () => { it.photo = ''; drawPhoto(); }, 'small'));
        else if (it.has_photo && !it.remove_photo) photoBox.append(h('span', { class: 'chip' }, t('photo_saved')), btn(t('remove'), () => { it.remove_photo = true; drawPhoto(); }, 'small'));
        photoBox.append(h('label', { class: 'btn small' }, t('add_photo'), h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: async (e) => {
          try { it.photo = await resizeImage(e.target.files[0], 1200, 'image/jpeg'); it.remove_photo = false; drawPhoto(); } catch (er) { toast(errText(er), 'bad'); }
        } })));
      };
      drawPhoto();
      itemsBox.append(h('div', { class: 'card item' },
        h('div', { class: 'row between' }, h('h3', null, (idx + 1) + '. ' + nm(g)), h('div', { class: 'row' }, amount,
          it.locked ? h('span', { class: 'chip' }, t('work_done_locked')) : btn(t('remove'), () => { st.items.splice(idx, 1); recalcDue(); drawItems(); }, 'small danger'))),
        h('div', { class: 'grid4' },
          field(t('qty'), numInput({ value: it.qty, oninput: (e) => { it.qty = Math.max(1, Math.round(parseNum(e.target.value))); upd(); } })),
          field(t('rate'), numInput({ value: it.rate, oninput: (e) => { it.rate = parseNum(e.target.value); upd(); } })),
          field(t('fabric'), select([{ value: 'customer', label: t('fabric_customer') }, { value: 'shop', label: t('fabric_shop') }], it.fabric_source, { onchange: (e) => { it.fabric_source = e.target.value; } })),
          field(t('fabric_note'), input({ value: it.fabric_note, oninput: (e) => { it.fabric_note = e.target.value; } }))),
        h('h4', null, t('measurements'), m ? h('small', { class: 'hint' }, ' — ' + t('from_last', { date: fmtDate(m.taken_on) })) : null), measureBox,
        Object.keys(groups).length ? [h('h4', null, t('design')), designBox] : null,
        field(t('item_notes'), h('textarea', { rows: 2, oninput: (e) => { it.notes = e.target.value; } }, it.notes)),
        photoBox));
    });
    const add = h('div', { class: 'card add-item' }, h('span', null, t('add_garment_to_order') + ':'),
      activeGarments().map((g) => btn('+ ' + nm(g), () => addItem(g.id))));
    itemsBox.append(add);
    drawTotals();
  };

  const drawTotals = () => {
    clear(totalBox);
    const sub = st.items.reduce((a, it) => a + itemAmount(it), 0);
    const total = sub + parseNum(st.urgent_fee) - parseNum(st.discount);
    const paidBefore = order ? order.paid : 0;
    const bal = total - paidBefore - (id ? 0 : parseNum(st.advance));
    const due = dateInput(st.due_on, { onchange: (e) => { st.due_on = e.target.value; st.dueTouched = true; } });
    const saveB = btn(id ? t('save_changes') : t('save_order'), () => save(saveB, false), 'primary');
    const savePrint = id ? null : btn(t('save_and_print'), () => save(savePrint, true));
    totalBox.append(h('div', { class: 'grid4' },
      field(t('booked_on'), dateInput(st.booked_on, { onchange: (e) => { st.booked_on = e.target.value; recalcDue(); drawTotals(); } })),
      field(t('trial_on'), dateInput(st.trial_on, { onchange: (e) => { st.trial_on = e.target.value; } })),
      field(t('due_on'), due),
      field(t('urgent_fee'), numInput({ value: st.urgent_fee || '', onchange: (e) => { st.urgent_fee = parseNum(e.target.value); drawTotals(); } })),
      field(t('discount'), numInput({ value: st.discount || '', onchange: (e) => { st.discount = parseNum(e.target.value); drawTotals(); } })),
      id ? null : field(t('advance'), numInput({ value: st.advance || '', onchange: (e) => { st.advance = parseNum(e.target.value); drawTotals(); } })),
      id ? null : field(t('pay_method'), select(payMethods(), st.advance_method, { onchange: (e) => { st.advance_method = e.target.value; } }))),
    field(t('order_notes'), h('textarea', { rows: 2, oninput: (e) => { st.notes = e.target.value; } }, st.notes)),
    h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: st.save_measurements, onchange: (e) => { st.save_measurements = e.target.checked; } }), t('save_measurements_to_customer')),
    h('div', { class: 'sum-line' }, h('span', null, t('total') + ': ', h('b', null, money(total))), paidBefore ? h('span', null, t('paid') + ': ' + money(paidBefore)) : null,
      h('span', null, t('balance') + ': ', h('b', { class: bal > 0 ? 'bad-text' : '' }, money(bal)))),
    h('div', { class: 'row' }, saveB, savePrint));
  };

  const save = (button, printAfter) => busy(button, async () => {
    if (!st.customer) throw Object.assign(new Error(), { code: 'err_pick_customer' });
    if (!st.items.length) throw Object.assign(new Error(), { code: 'err_no_items' });
    const body = {
      id, customer_id: st.customer.id, booked_on: st.booked_on, trial_on: st.trial_on, due_on: st.due_on,
      discount: parseNum(st.discount), urgent_fee: parseNum(st.urgent_fee), notes: st.notes,
      advance: parseNum(st.advance), advance_method: st.advance_method, save_measurements: st.save_measurements,
      items: st.items.map((it) => ({ id: it.id, garment_type_id: it.garment_type_id, qty: it.qty, rate: parseNum(it.rate), option_ids: it.option_ids, values: it.values,
        fabric_source: it.fabric_source, fabric_note: it.fabric_note, notes: it.notes, photo: it.photo || '', remove_photo: !!it.remove_photo })),
    };
    let oid = id;
    if (id) await call('orders.update', body);
    else oid = (await call('orders.create', body)).id;
    toast(t('saved'));
    if (printAfter) printReceipt(await call('orders.get', { id: oid }));
    go('order/' + oid);
  });

  drawCustomer();
  if (!id && st.customer && !st.items.length && activeGarments().length) { /* wait for the user to pick garments */ }
  drawItems();
}

// ---------- order list ----------
const STATUSES = ['open', 'ready', 'due_today', 'late', 'trial_today', 'unpaid', 'delivered', 'cancelled', 'all'];
export async function pageOrders(main, p) {
  const f = { status: p.status || 'open', q: p.q || '', from: '', to: '' };
  const tabs = h('div', { class: 'tabs' });
  const q = input({ type: 'search', placeholder: t('search_orders'), value: f.q });
  const from = dateInput('', { title: t('from') }); const to = dateInput('', { title: t('to') });
  const list = h('div');
  main.append(h('div', { class: 'row between' }, h('h2', null, t('nav_orders')), btn('+ ' + t('nav_new_order'), () => go('new-order'), 'primary')),
    tabs, h('div', { class: 'row filters' }, q, h('span', null, t('booked_between')), from, to), list);
  const drawTabs = () => { clear(tabs); for (const s of STATUSES) tabs.append(btn(t('st_' + s), () => { f.status = s; drawTabs(); load(); }, f.status === s ? 'on' : '')); };
  let timer;
  q.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(load, 250); });
  from.addEventListener('change', load); to.addEventListener('change', load);
  async function load() {
    const rows = await call('orders.list', { status: f.status, q: q.value, from: from.value, to: to.value, limit: 300 });
    clear(list).append(orderTable(rows));
  }
  drawTabs(); await load();
}
export function statusChip(o) {
  let k = o.status;
  if (o.status === 'open' && o.ready_count === o.items_count && o.items_count) k = 'ready';
  else if (o.status === 'open' && o.due_on < today()) k = 'late';
  return h('span', { class: 'chip ' + k }, t('st_' + k));
}
export function orderTable(rows) {
  if (!rows.length) return h('p', { class: 'muted' }, t('nothing_here'));
  return h('table', { class: 'grid click' }, h('thead', null, h('tr', null, [t('order_no'), t('customer'), t('items'), t('booked_on'), t('due_on'), t('total'), t('balance'), t('status')].map((x) => h('th', null, x)))),
    h('tbody', null, rows.map((o) => h('tr', { onclick: () => go('order/' + o.id) },
      h('td', null, h('b', null, o.order_no)), h('td', null, o.customer_name, h('br'), h('small', { dir: 'ltr' }, o.customer_phone)),
      h('td', null, summaryText(o.summary)), h('td', null, fmtDate(o.booked_on)), h('td', { class: o.status === 'open' && o.due_on < today() ? 'bad-text' : '' }, fmtDate(o.due_on)),
      h('td', { class: 'n' }, num(o.total)), h('td', { class: 'n ' + (o.balance > 0 ? 'bad-text' : '') }, num(o.balance)), h('td', null, statusChip(o))))));
}
function summaryText(s) {
  if (!s) return '';
  return s.split(';').filter(Boolean).map((x) => { const [u, e, q] = x.split('|'); return (state.lang === 'en' ? e || u : u || e) + (q > 1 ? ' ×' + q : ''); }).join('، ');
}

// ---------- order page ----------
export async function pageOrder(main, id) {
  const o = await call('orders.get', { id });
  await loadCatalog();
  const open = o.status === 'open';
  const reload = () => { clear(main); pageOrder(main, id); };
  const actions = h('div', { class: 'row wrap' },
    btn(t('print_receipt'), () => printReceipt(o), 'primary'),
    btn(t('print_slip'), () => printSlip(o)),
    o.customer_phone ? btn(t('whatsapp_ready'), () => quiet(call('whatsapp.ready', { id, lang: state.settings.receipt_lang === 'en' ? 'en' : 'ur' }).catch((e) => toast(errText(e), 'bad')))) : null,
    open ? btn(t('edit'), () => go('edit-order/' + id)) : null,
    open ? btn(t('deliver'), () => deliverDialog(o, reload), 'good') : null,
    open && isOwner() ? btn(t('cancel_order'), async () => { if (await confirmBox(t('cancel_order_q'), t('cancel_order'), true)) { await busy(null, () => call('orders.cancel', { id })); reload(); } }, 'danger') : null,
    !open && isOwner() ? btn(t('reopen'), async () => { if (await confirmBox(t('reopen_q'))) { await busy(null, () => call('orders.reopen', { id })); reload(); } }) : null);
  main.append(h('div', { class: 'row between' }, h('h2', null, t('order') + ' #' + o.order_no, ' ', statusChip(o)), actions),
    h('div', { class: 'grid3 card' },
      kv(t('customer'), h('a', { href: '#/customer/' + o.customer_id }, o.customer_name), h('span', { dir: 'ltr' }, ' ' + o.customer_phone)),
      kv(t('booked_on'), fmtDate(o.booked_on) + (o.booked_by ? ' · ' + o.booked_by : '')),
      kv(t('due_on'), h('b', { class: open && o.due_on < today() ? 'bad-text' : '' }, fmtDate(o.due_on))),
      o.trial_on ? kv(t('trial_on'), fmtDate(o.trial_on)) : null,
      o.delivered_on ? kv(t('delivered_on'), fmtDate(o.delivered_on)) : null,
      o.notes ? kv(t('order_notes'), o.notes) : null));
  for (const it of o.items) main.append(itemCard(o, it, open, reload));
  main.append(paymentsCard(o, reload));
}
function kv(a, ...b) { return h('div', { class: 'kvi' }, h('small', { class: 'muted' }, a), h('div', null, ...b)); }

function itemCard(o, it, open, reload) {
  const stageSel = select(activeStages().map((s) => ({ value: s.id, label: nm(s) })), it.stage_id, { disabled: !open });
  stageSel.addEventListener('change', () => busy(null, () => call('orders.setStage', { item_id: it.id, stage_id: +stageSel.value })).then(() => toast(t('saved'))).catch(() => { stageSel.value = it.stage_id; }));
  const photo = it.has_photo ? btn(t('show_photo'), async () => {
    const src = await busy(null, () => call('orders.photo', { id: it.id }));
    modal({ title: nm(it), wide: true, body: h('img', { src, class: 'photo-big', alt: '' }), actions: [{ label: t('close'), onclick: (c) => c() }] });
  }, 'small') : null;
  return h('div', { class: 'card item' },
    h('div', { class: 'row between' }, h('h3', null, nm(it) + ' × ' + it.qty), h('div', { class: 'row' }, h('span', null, t('stage') + ':'), stageSel, h('b', null, money(it.amount)))),
    it.measurements.length ? h('div', { class: 'measure-view' }, it.measurements.map((m) => h('div', null, h('small', null, nm(m)), h('b', { dir: 'ltr' }, m.value || '—')))) : null,
    it.design.length ? h('div', { class: 'chips' }, it.design.map((d) => h('span', { class: 'chip' }, nm({ name_ur: d.group_ur, name_en: d.group_en }) + ': ' + nm(d)))) : null,
    h('div', { class: 'muted' }, t(it.fabric_source === 'shop' ? 'fabric_shop' : 'fabric_customer'), it.fabric_note ? ' — ' + it.fabric_note : '', it.notes ? ' — ' + it.notes : ''),
    photo,
    h('h4', null, t('work')), workTable(it, open, reload));
}
function workTable(it, open, reload) {
  const rows = it.assignments.map((a) => h('tr', null, h('td', null, a.worker_name), h('td', null, a.task), h('td', null, a.qty),
    isOwner() ? h('td', { class: 'n' }, num(a.amount)) : null,
    h('td', null, a.done_on ? h('span', { class: 'chip ready' }, t('done') + ' ' + fmtDate(a.done_on)) : h('span', { class: 'chip' }, t('pending'))),
    h('td', { class: 'nowrap' },
      btn(a.done_on ? t('mark_not_done') : t('mark_done'), () => busy(null, () => call('workers.setDone', { id: a.id, done: !a.done_on })).then(reload), 'small'),
      a.done_on ? null : btn(t('remove'), () => busy(null, () => call('workers.unassign', { id: a.id })).then(reload), 'small danger'))));
  return h('div', null, rows.length ? h('table', { class: 'grid' }, h('tbody', null, rows)) : h('p', { class: 'muted' }, t('no_work_yet')),
    open ? btn('+ ' + t('assign_worker'), () => assignDialog(it, reload), 'small') : null);
}
async function assignDialog(it, reload) {
  const workers = (await call('workers.list')).filter((w) => w.is_active);
  if (!workers.length) return toast(t('add_workers_first'), 'bad');
  const w = select(workers.map((x) => ({ value: x.id, label: x.name })), workers[0].id);
  const task = select(['stitching', 'cutting', 'embroidery', 'finishing', 'other'].map((k) => ({ value: t('task_' + k), label: t('task_' + k) })), t('task_stitching'));
  const rate = numInput({ placeholder: t('rate_from_worker') });
  const fillRate = () => { const x = workers.find((v) => v.id === +w.value); const r = x && x.rates ? x.rates[it.garment_type_id] : 0; rate.value = r ? r : ''; };
  w.addEventListener('change', fillRate); fillRate();
  modal({ title: t('assign_worker') + ' — ' + nm(it), body: h('div', null, field(t('worker'), w), field(t('task'), task), isOwner() ? field(t('piece_rate'), rate, t('piece_rate_hint')) : null),
    actions: [{ label: t('cancel'), onclick: (c) => c() }, { label: t('assign'), cls: 'primary', onclick: async (c) => {
      try { await call('workers.assign', { item_id: it.id, worker_id: +w.value, task: task.value, rate: isOwner() && rate.value !== '' ? parseNum(rate.value) : null }); c(); reload(); }
      catch (e) { toast(errText(e), 'bad'); }
    } }] });
}
function paymentsCard(o, reload) {
  const rows = (o.payments || []).map((p) => h('tr', null, h('td', null, fmtDate(p.paid_on)), h('td', { class: 'n' }, money(p.amount)), h('td', null, t('pay_' + p.method)),
    h('td', null, p.note === 'advance' ? t('advance') : p.note), h('td', null, p.user_name),
    isOwner() ? h('td', null, btn(t('delete'), async () => { if (await confirmBox(t('delete_payment_q'), t('delete'), true)) { await busy(null, () => call('payments.delete', { id: p.id })); reload(); } }, 'small danger')) : null));
  const totals = [[t('subtotal'), o.items.reduce((a, b) => a + b.amount, 0)]];
  if (o.urgent_fee) totals.push([t('urgent_fee'), o.urgent_fee]);
  if (o.discount) totals.push([t('discount'), -o.discount]);
  totals.push([t('total'), o.total], [t('paid'), o.paid], [t('balance'), o.balance]);
  return h('div', { class: 'card' }, h('div', { class: 'row between' }, h('h3', null, t('payments')),
    o.status !== 'cancelled' && o.balance > 0 ? btn('+ ' + t('take_payment'), () => paymentDialog(o, reload), 'primary') : null),
  rows.length ? h('table', { class: 'grid' }, h('tbody', null, rows)) : h('p', { class: 'muted' }, t('no_payments')),
  h('table', { class: 'kv totals-table' }, totals.map(([a, b], i) => h('tr', { class: i === totals.length - 1 ? 'strong' : '' }, h('th', null, a), h('td', { class: 'n' }, money(b))))));
}
export function paymentDialog(o, after) {
  const amt = numInput({ value: o.balance > 0 ? o.balance : '' });
  const m = select(payMethods(), 'cash'); const d = dateInput(today()); const note = input();
  modal({ title: t('take_payment') + ' — #' + o.order_no, body: h('div', null, h('p', null, t('balance') + ': ', h('b', null, money(o.balance))),
    field(t('amount'), amt), field(t('pay_method'), m), field(t('date'), d), field(t('note'), note)),
  actions: [{ label: t('cancel'), onclick: (c) => c() }, { label: t('save'), cls: 'primary', onclick: async (c) => {
    try { await call('payments.add', { order_id: o.id, amount: parseNum(amt.value), method: m.value, paid_on: d.value, note: note.value }); c(); toast(t('saved')); after && after(); }
    catch (e) { toast(errText(e), 'bad'); }
  } }] });
}
function deliverDialog(o, reload) {
  const notReady = o.items.some((it) => !it.stage_final);
  const doIt = async (c, force) => {
    try { await call('orders.deliver', { id: o.id, force }); c(); toast(t('delivered_ok')); reload(); }
    catch (e) {
      if (e.code === 'err_not_ready') { c(); deliverDialog(Object.assign({}, o, { _force: true }), reload); }
      else toast(errText(e), 'bad');
    }
  };
  const body = h('div', null,
    notReady ? h('div', { class: 'banner warn' }, t('not_all_ready')) : null,
    o.balance > 0 ? h('div', { class: 'banner warn' }, t('balance_left', { amount: money(o.balance) })) : h('p', null, t('deliver_q')));
  const actions = [{ label: t('cancel'), onclick: (c) => c() }];
  if (o.balance > 0) actions.push({ label: t('take_payment'), onclick: (c) => { c(); paymentDialog(o, reload); } });
  actions.push({ label: notReady ? t('deliver_anyway') : t('deliver'), cls: 'primary', onclick: (c) => doIt(c, notReady) });
  modal({ title: t('deliver') + ' — #' + o.order_no, body, actions });
}

// ---------- work board ----------
export async function pageBoard(main) {
  await loadCatalog();
  const q = input({ type: 'search', placeholder: t('search_orders') });
  const cols = h('div', { class: 'board' });
  main.append(h('div', { class: 'row between' }, h('h2', null, t('nav_board')), q), h('p', { class: 'hint' }, t('board_hint')), cols);
  const stages = activeStages();
  const load = async () => {
    const items = await call('board.get', { q: q.value });
    clear(cols);
    stages.forEach((s, si) => {
      const mine = items.filter((it) => it.stage_id === s.id || (!stages.some((x) => x.id === it.stage_id) && si === 0));
      cols.append(h('div', { class: 'col' + (s.is_final ? ' final' : '') }, h('h3', null, nm(s), h('span', { class: 'count' }, mine.reduce((a, b) => a + b.qty, 0))),
        mine.map((it) => h('div', { class: 'bcard' + (it.due_on < today() ? ' late' : '') },
          h('div', { class: 'row between' }, h('a', { href: '#/order/' + it.order_id }, h('b', null, '#' + it.order_no)), h('small', null, fmtDate(it.due_on))),
          h('div', null, it.customer), h('div', null, nm(it) + (it.qty > 1 ? ' ×' + it.qty : '')),
          it.workers ? h('small', { class: 'muted' }, '✂ ' + it.workers) : null,
          h('div', { class: 'row between' },
            si > 0 ? btn(state.lang === 'ur' ? '→' : '←', () => move(it, stages[si - 1].id), 'small') : h('span'),
            si < stages.length - 1 ? btn(state.lang === 'ur' ? '←' : '→', () => move(it, stages[si + 1].id), 'small primary') : h('span'))))));
    });
  };
  const move = (it, sid) => busy(null, () => call('orders.setStage', { item_id: it.item_id, stage_id: sid })).then(load).catch(() => {});
  let timer;
  q.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(load, 250); });
  await load();
}
