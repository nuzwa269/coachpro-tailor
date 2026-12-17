// Start-up, login, the main frame (menu + page area), the licence screens
// and the page router.
import { state, call, t, h, $, clear, btn, field, input, modal, toast, errText, busy, applyLang, setApiHooks,
  fmtDate, loadCatalog, isOwner, confirmBox } from './core.js';
import { runSetup } from './setup.js';
import { pageDashboard } from './money.js';
import { pageOrders, pageOrder, pageOrderForm, pageBoard } from './orders.js';
import { pageCustomers, pageCustomer, pageWorkers, pageWorker } from './people.js';
import { pageExpenses, pageReports } from './money.js';
import { pageSettings } from './settings.js';

const root = () => $('#app');
let idleTimer = null;
let warnedThisOpen = false;

async function refreshInfo() {
  state.info = await call('app.info');
  state.user = state.info.user;
  return state.info;
}

export async function boot() {
  setApiHooks(() => showLogin(t('session_ended')), () => boot());
  try {
    await refreshInfo();
  } catch (e) {
    clear(root()).append(h('div', { class: 'center-box' }, h('p', null, errText(e))));
    return;
  }
  state.settings = Object.assign({}, state.settings, state.info.settings);
  applyLang(state.info.settings.language);
  document.title = t('app_name');
  const lic = state.info.license;
  if (lic.mode === 'locked') return showLocked();
  if (!state.info.has_users) return runSetup(boot);
  if (!state.user) return showLogin();
  return showShell();
}

// ---------- licence ----------
function machineBox(lic) {
  const code = h('div', { class: 'machine-code', dir: 'ltr' }, lic.machine_code);
  return h('div', { class: 'card' }, h('div', { class: 'muted' }, t('machine_code')), code,
    btn(t('copy'), async () => { try { await navigator.clipboard.writeText(lic.machine_code); toast(t('copied')); } catch { toast(t('copy_failed'), 'bad'); } }),
    h('p', { class: 'hint' }, t('machine_code_help')));
}
export function keyForm(after) {
  const k = h('textarea', { rows: 3, dir: 'ltr', class: 'key-input', placeholder: 'CPT-XXXXX-XXXXX-…', spellcheck: 'false' });
  const b = btn(t('activate'), () => busy(b, async () => {
    const st = await call('license.activate', { key: k.value });
    toast(t('licence_ok'));
    after && after(st);
  }), 'primary');
  return h('div', { class: 'card' }, field(t('licence_key'), k), b);
}
export function licenceSummary(lic) {
  const rows = [[t('licence_status'), h('span', { class: 'chip ' + lic.mode }, t('mode_' + lic.mode))]];
  if (lic.licence) {
    rows.push([t('licence_type'), t('type_' + lic.licence.type)]);
    rows.push([t('licence_shop'), lic.licence.shop_name]);
  }
  if (lic.mode === 'trial') rows.push([t('trial_ends'), fmtDate(lic.ends_on) + ' (' + t('days_left', { n: lic.days_left }) + ')']);
  if (lic.mode === 'active' && lic.ends_on) rows.push([t('licence_ends'), fmtDate(lic.ends_on) + ' (' + t('days_left', { n: lic.days_left }) + ')']);
  if (lic.mode === 'active' && !lic.ends_on) rows.push([t('licence_ends'), t('never')]);
  if (lic.mode === 'readonly') rows.push([t('full_lock_on'), fmtDate(lic.grace_ends_on) + ' (' + t('days_left', { n: lic.grace_days_left }) + ')']);
  if (lic.key_problem) rows.push([t('key_problem'), t('err_' + lic.key_problem)]);
  if (!lic.prepared) rows.push(['', h('span', { class: 'warn-text' }, t('not_prepared'))]);
  return h('table', { class: 'kv' }, rows.map(([a, b]) => h('tr', null, h('th', null, a), h('td', null, b))));
}
function showLocked() {
  const lic = state.info.license;
  clear(root()).append(h('div', { class: 'center-box wide' },
    h('h1', null, t('app_name')),
    h('div', { class: 'banner bad' }, t('locked_msg')),
    licenceSummary(lic), machineBox(lic), keyForm(() => boot()),
    h('p', { class: 'hint' }, t('data_safe'))));
}
export function pageLicence(main) {
  const lic = state.info.license;
  main.append(h('h2', null, t('nav_licence')), licenceSummary(lic), machineBox(lic),
    keyForm(async () => { await refreshInfo(); renderBanner(); go('licence'); }));
}

// readonly / trial / clock warnings shown above every page
function renderBanner() {
  const b = $('#banner');
  if (!b) return;
  clear(b);
  const lic = state.info.license;
  let msg = null; let cls = 'warn';
  if (lic.mode === 'readonly') { msg = t('readonly_banner', { date: fmtDate(lic.grace_ends_on), n: lic.grace_days_left }); cls = 'bad'; }
  else if (lic.mode === 'clock') { msg = t('clock_banner'); cls = 'bad'; }
  else if (lic.mode === 'trial') msg = t('trial_banner', { n: lic.days_left });
  else if (lic.mode === 'active' && lic.ends_on && lic.days_left <= 15) msg = t('renew_banner', { n: lic.days_left });
  if (msg) b.append(h('div', { class: 'banner ' + cls }, msg, ' ', h('a', { href: '#/licence' }, t('enter_key'))));
}
function readonlyWarning() {
  const lic = state.info.license;
  if (lic.mode !== 'readonly' || warnedThisOpen) return;
  warnedThisOpen = true;
  modal({ title: t('licence_ended'), body: h('div', null,
    h('p', null, t('readonly_popup', { date: fmtDate(lic.ends_on), lock: fmtDate(lic.grace_ends_on), n: lic.grace_days_left })),
    h('p', { class: 'hint' }, t('data_safe'))), actions: [
    { label: t('ok'), onclick: (c) => c() },
    { label: t('enter_key'), cls: 'primary', onclick: (c) => { c(); go('licence'); } }] });
}

// ---------- login ----------
function showLogin(note) {
  stopIdle();
  clear(root());
  const name = input({ autocomplete: 'username' });
  const pw = input({ type: 'password', autocomplete: 'current-password' });
  const s = state.settings;
  const shop = (state.lang === 'en' ? s.shop_name_en || s.shop_name_ur : s.shop_name_ur || s.shop_name_en) || t('app_name');
  const go1 = async (e) => {
    e && e.preventDefault();
    await busy(b, async () => {
      state.user = await call('auth.login', { name: name.value, password: pw.value });
      await boot();
    }).catch(() => { pw.select(); });
  };
  const b = h('button', { type: 'submit', class: 'btn primary block' }, t('login'));
  const form = h('form', { class: 'login card', onsubmit: go1 },
    s.logo ? h('img', { src: s.logo, class: 'login-logo', alt: '' }) : null,
    h('h1', null, shop), h('div', { class: 'muted center' }, t('app_name')),
    note ? h('div', { class: 'banner warn' }, note) : null,
    field(t('user_name'), name), field(t('password'), pw), b,
    h('div', { class: 'row between' },
      h('a', { href: '#', onclick: (e) => { e.preventDefault(); recoverDialog(); } }, t('forgot_password')),
      langSwitch()));
  root().append(h('div', { class: 'center-box' }, form));
  renderLoginBanner();
  name.focus();
}
function renderLoginBanner() {
  const lic = state.info.license;
  if (lic.mode === 'readonly' || lic.mode === 'clock') {
    const box = $('.login');
    box.prepend(h('div', { class: 'banner bad' }, lic.mode === 'clock' ? t('clock_banner') : t('readonly_banner', { date: fmtDate(lic.grace_ends_on), n: lic.grace_days_left })));
  }
}
function langSwitch() {
  return h('a', { href: '#', onclick: async (e) => {
    e.preventDefault();
    const l = state.lang === 'ur' ? 'en' : 'ur';
    applyLang(l);
    if (state.user) { try { await call('settings.save', { language: l }); } catch { /* read-only: keep for this session */ } }
    state.settings.language = l;
    document.title = t('app_name');
    if (state.user) showShell(); else showLogin();
  } }, state.lang === 'ur' ? 'English' : 'اردو');
}
function recoverDialog() {
  const name = input(); const key = input({ dir: 'ltr', placeholder: 'XXXX-XXXX-XXXX-XXXX-XXXX-XXXX' });
  const p1 = input({ type: 'password' }); const p2 = input({ type: 'password' });
  modal({ title: t('forgot_password'), body: h('div', null, h('p', { class: 'hint' }, t('recover_help')),
    field(t('owner_name'), name), field(t('recovery_key'), key), field(t('new_password'), p1), field(t('confirm_password'), p2)),
  actions: [{ label: t('cancel'), onclick: (c) => c() }, { label: t('reset_password'), cls: 'primary', onclick: async (c) => {
    if (p1.value !== p2.value) return toast(t('err_password_match'), 'bad');
    try { await call('auth.recover', { name: name.value, key: key.value, password: p1.value }); c(); toast(t('password_reset_done')); }
    catch (e) { toast(errText(e), 'bad'); }
  } }] });
}

// ---------- idle logout ----------
function stopIdle() { if (idleTimer) clearTimeout(idleTimer); idleTimer = null; }
function poke() {
  stopIdle();
  const m = parseInt(state.settings.idle_minutes || '15', 10);
  if (!m || !state.user) return;
  idleTimer = setTimeout(async () => { try { await call('auth.logout'); } catch { } state.user = null; showLogin(t('idle_logout')); }, m * 60000);
}
['mousedown', 'keydown', 'wheel', 'touchstart'].forEach((ev) => document.addEventListener(ev, () => { if (state.user) poke(); }, { passive: true }));

// ---------- main frame ----------
const NAV = [
  ['dashboard', 'nav_dashboard', '⌂'], ['new-order', 'nav_new_order', '+'], ['orders', 'nav_orders', '☰'], ['board', 'nav_board', '▦'],
  ['customers', 'nav_customers', '☺'], ['workers', 'nav_workers', '✂'], ['expenses', 'nav_expenses', '−', true], ['reports', 'nav_reports', '∑', true],
  ['settings', 'nav_settings', '⚙', true], ['licence', 'nav_licence', '⚿'],
];
async function showShell() {
  const full = await call('settings.get');
  state.settings = full;
  applyLang(full.language);
  await loadCatalog();
  const s = state.settings;
  const shop = (state.lang === 'en' ? s.shop_name_en || s.shop_name_ur : s.shop_name_ur || s.shop_name_en) || t('app_name');
  const nav = h('nav', { class: 'side' },
    h('div', { class: 'brand' }, s.logo ? h('img', { src: s.logo, alt: '' }) : null, h('div', null, h('b', null, shop), h('small', null, t('app_name')))),
    NAV.filter((n) => !n[3] || isOwner()).map(([id, key, icon]) => h('a', { href: '#/' + id, 'data-nav': id }, h('span', { class: 'ico' }, icon), t(key))));
  const top = h('header', { class: 'top' },
    h('form', { class: 'quick', onsubmit: quickFind }, h('input', { type: 'search', name: 'q', placeholder: t('quick_find') })),
    h('div', { class: 'grow' }),
    langSwitch(),
    h('span', { class: 'who' }, state.user.name, ' · ', t('role_' + state.user.role)),
    btn(t('change_password'), changePasswordDialog, 'small'),
    btn(t('logout'), async () => { await call('auth.logout').catch(() => {}); state.user = null; showLogin(); }, 'small'));
  clear(root()).append(h('div', { class: 'shell' }, nav, h('div', { class: 'body' }, top, h('div', { id: 'banner' }), h('main', { id: 'main' }))));
  renderBanner();
  readonlyWarning();
  poke();
  route();
}
async function quickFind(e) {
  e.preventDefault();
  const q = e.target.q.value.trim();
  if (!q) return;
  if (/^[0-9۰-۹]{1,8}$/.test(q) && q.length < 7) {
    const no = parseInt(q.replace(/[۰-۹]/g, (d) => '۰۱۲۳۴۵۶۷۸۹'.indexOf(d)), 10);
    try { const id = await call('orders.byNo', { no }); e.target.q.value = ''; return go('order/' + id); } catch { /* fall through to search */ }
  }
  go('customers?q=' + encodeURIComponent(q));
}
function changePasswordDialog() {
  const o = input({ type: 'password' }); const n1 = input({ type: 'password' }); const n2 = input({ type: 'password' });
  modal({ title: t('change_password'), body: h('div', null, field(t('old_password'), o), field(t('new_password'), n1), field(t('confirm_password'), n2)),
    actions: [{ label: t('cancel'), onclick: (c) => c() }, { label: t('save'), cls: 'primary', onclick: async (c) => {
      if (n1.value !== n2.value) return toast(t('err_password_match'), 'bad');
      try { await call('auth.changePassword', { old: o.value, new: n1.value }); c(); toast(t('saved')); } catch (e) { toast(errText(e), 'bad'); }
    } }] });
}

// ---------- router ----------
export function go(path) { location.hash = '#/' + path; }
window.addEventListener('hashchange', () => { if (state.user && $('#main')) route(); });

export function params() {
  const q = (location.hash.split('?')[1] || '');
  return Object.fromEntries(new URLSearchParams(q));
}
async function route() {
  const main = $('#main');
  if (!main) return;
  const path = (location.hash.replace(/^#\/?/, '').split('?')[0] || 'dashboard');
  const [page, id] = path.split('/');
  document.querySelectorAll('[data-nav]').forEach((a) => a.classList.toggle('on', a.dataset.nav === page || (page === 'order' && a.dataset.nav === 'orders')));
  clear(main);
  main.scrollTop = 0;
  const p = params();
  try {
    switch (page) {
      case 'dashboard': await pageDashboard(main); break;
      case 'new-order': await pageOrderForm(main, 0, p); break;
      case 'edit-order': await pageOrderForm(main, +id, p); break;
      case 'orders': await pageOrders(main, p); break;
      case 'order': await pageOrder(main, +id); break;
      case 'board': await pageBoard(main); break;
      case 'customers': await pageCustomers(main, p); break;
      case 'customer': await pageCustomer(main, +id); break;
      case 'workers': await pageWorkers(main); break;
      case 'worker': await pageWorker(main, +id); break;
      case 'expenses': await pageExpenses(main); break;
      case 'reports': await pageReports(main); break;
      case 'settings': await pageSettings(main, id || 'shop'); break;
      case 'licence': await refreshInfo(); renderBanner(); pageLicence(main); break;
      default: await pageDashboard(main);
    }
  } catch (e) {
    if (e.code === 'err_session' || e.code === 'err_locked') return;
    main.append(h('div', { class: 'banner bad' }, errText(e)));
  }
}
export function reloadShell() { return showShell(); }
export { confirmBox };

boot();
