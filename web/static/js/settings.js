// Settings: shop details, receipts, garments, stages, expense kinds,
// users, backups, security, setup file and the activity log.
import { state, call, t, h, clear, btn, field, input, numInput, select, modal, toast, errText, busy, resizeImage, fmtDate, confirmBox, applyLang } from './core.js';
import { garmentsPanel, stagesPanel, expenseCatsPanel } from './catalog_edit.js';
import { printRecovery } from './setup.js';
import { reloadShell } from './main.js';

const TABS = ['shop', 'receipt', 'garments', 'stages', 'expense_cats', 'users', 'backup', 'security', 'log'];

export async function pageSettings(main, tab) {
  if (!TABS.includes(tab)) tab = 'shop';
  state.settings = await call('settings.get');
  const tabs = h('div', { class: 'tabs' }, TABS.map((k) => h('a', { class: 'btn ' + (k === tab ? 'on' : ''), href: '#/settings/' + k }, t('set_' + k))));
  const body = h('div', { class: 'card' });
  main.append(h('h2', null, t('nav_settings')), tabs, body);
  await ({ shop: tabShop, receipt: tabReceipt, garments: tabGarments, stages: tabStages, expense_cats: tabExpenseCats, users: tabUsers, backup: tabBackup, security: tabSecurity, log: tabLog })[tab](body);
}

// form builds inputs for a set of settings and a Save button.
function settingsForm(body, defs, extra) {
  const s = state.settings;
  const ins = {};
  const grid = h('div', { class: 'grid2' });
  for (const d of defs) {
    let el;
    if (d.type === 'select') el = select(d.options, s[d.key]);
    else if (d.type === 'check') el = h('input', { type: 'checkbox', checked: s[d.key] === '1' });
    else if (d.type === 'area') el = h('textarea', { rows: 3 }, s[d.key] || '');
    else if (d.type === 'num') el = numInput({ value: s[d.key] });
    else el = input({ value: s[d.key] || '', dir: d.dir });
    ins[d.key] = el;
    grid.append(d.type === 'check' ? h('label', { class: 'check' }, el, t(d.label)) : field(t(d.label), el, d.hint ? t(d.hint) : null));
  }
  const save = btn(t('save'), () => busy(save, async () => {
    const v = {};
    for (const d of defs) v[d.key] = d.type === 'check' ? (ins[d.key].checked ? '1' : '0') : ins[d.key].value;
    if (extra) Object.assign(v, extra());
    await call('settings.save', v);
    Object.assign(state.settings, v);
    toast(t('saved'));
    if ('language' in v || 'nastaliq_titles' in v || 'logo' in v || 'shop_name_ur' in v || 'shop_name_en' in v) { applyLang(state.settings.language); reloadShell(); }
  }), 'primary');
  body.append(grid, save);
}

function tabShop(body) {
  let logo = state.settings.logo || '';
  const prev = h('div', { class: 'logo-prev' });
  const show = () => { clear(prev); if (logo) prev.append(h('img', { src: logo, alt: '' }), btn(t('remove'), () => { logo = ''; show(); }, 'small')); };
  show();
  const file = h('input', { type: 'file', accept: 'image/png,image/jpeg', onchange: async (e) => { try { logo = await resizeImage(e.target.files[0], 320, 'image/png'); show(); } catch (er) { toast(errText(er), 'bad'); } } });
  body.append(field(t('logo'), h('div', null, file, prev), t('logo_hint')));
  settingsForm(body, [
    { key: 'shop_name_ur', label: 'shop_name_ur', dir: 'rtl' }, { key: 'shop_name_en', label: 'shop_name_en', dir: 'ltr' },
    { key: 'address', label: 'address', type: 'area' }, { key: 'phone', label: 'phone', dir: 'ltr' }, { key: 'whatsapp', label: 'whatsapp', dir: 'ltr' },
    { key: 'country_code', label: 'country_code', hint: 'country_code_hint', dir: 'ltr' },
    { key: 'language', label: 'app_language', type: 'select', options: [{ value: 'ur', label: 'اردو' }, { value: 'en', label: 'English' }] },
    { key: 'currency', label: 'currency' },
    { key: 'decimals', label: 'decimals', type: 'select', options: [{ value: '0', label: '1,250' }, { value: '2', label: '1,250.00' }] },
    { key: 'date_format', label: 'date_format', type: 'select', options: [{ value: 'dd-mm-yyyy', label: '31-12-2027' }, { value: 'dd/mm/yyyy', label: '31/12/2027' }, { value: 'yyyy-mm-dd', label: '2027-12-31' }] },
    { key: 'delivery_days', label: 'delivery_days', type: 'num', hint: 'delivery_days_hint' },
    { key: 'nastaliq_titles', label: 'nastaliq_titles', type: 'check' },
  ], () => ({ logo }));
  body.append(h('hr'), h('h3', null, t('setup_file')), h('p', { class: 'hint' }, t('setup_file_hint')),
    h('div', { class: 'row' }, btn(t('export_setup'), (e) => busy(e.target, () => call('setup.export')).then((ok) => ok && toast(t('saved'))).catch(() => {})),
      btn(t('import_setup'), (e) => busy(e.target, () => call('setup.import')).then((ok) => { if (ok) { toast(t('setup_imported')); reloadShell(); } }).catch(() => {}))));
}

function tabReceipt(body) {
  settingsForm(body, [
    { key: 'receipt_lang', label: 'receipt_lang', type: 'select', options: [{ value: 'ur', label: 'اردو' }, { value: 'en', label: 'English' }] },
    { key: 'receipt_start', label: 'receipt_start', type: 'num', hint: 'receipt_start_hint' },
    { key: 'receipt_footer', label: 'receipt_footer', type: 'area', hint: 'receipt_footer_hint' },
    { key: 'ready_msg_ur', label: 'ready_msg_ur', type: 'area', hint: 'ready_msg_hint' },
    { key: 'ready_msg_en', label: 'ready_msg_en', type: 'area', hint: 'ready_msg_hint' },
    { key: 'receipt_show_logo', label: 'receipt_show_logo', type: 'check' },
    { key: 'receipt_urdu_digits', label: 'receipt_urdu_digits', type: 'check' },
  ]);
}
function tabGarments(body) { body.append(h('p', { class: 'hint' }, t('garments_hint'))); const box = h('div'); body.append(box); garmentsPanel(box, false); }
function tabStages(body) { stagesPanel(body); }
function tabExpenseCats(body) { expenseCatsPanel(body); }

async function tabUsers(body) {
  const users = await call('users.list');
  const draw = () => {};
  body.append(h('div', { class: 'row between' }, h('h3', null, t('set_users')), btn('+ ' + t('add_user'), () => userDialog(null), 'primary')),
    h('p', { class: 'hint' }, t('roles_hint')),
    h('table', { class: 'grid' }, h('tbody', null, users.map((u) => h('tr', { class: u.is_active ? '' : 'off' }, h('td', null, h('b', null, u.name)), h('td', null, t('role_' + u.role)),
      h('td', null, u.is_active ? t('active') : t('inactive')), h('td', null, btn(t('edit'), () => userDialog(u), 'small')))))));
  function userDialog(u0) {
    const u = Object.assign({ id: 0, name: '', role: 'counter', is_active: true }, u0 || {});
    const name = input({ value: u.name }); const role = select([{ value: 'counter', label: t('role_counter') }, { value: 'owner', label: t('role_owner') }], u.role);
    const active = h('input', { type: 'checkbox', checked: u.is_active }); const pw = input({ type: 'password', autocomplete: 'new-password' });
    modal({ title: u.id ? t('edit_user') : t('add_user'), body: h('div', null, field(t('user_name'), name), field(t('role'), role), h('label', { class: 'check' }, active, t('active')),
      field(u.id ? t('new_password_optional') : t('password'), pw, t('password_hint'))),
    actions: [{ label: t('cancel'), onclick: (c) => c() }, { label: t('save'), cls: 'primary', onclick: async (c) => {
      try { await call('users.save', { id: u.id, name: name.value, role: role.value, is_active: active.checked, password: pw.value }); c(); toast(t('saved')); clear(body); tabUsers(body); }
      catch (e) { toast(errText(e), 'bad'); }
    } }] });
  }
  draw();
}

async function tabBackup(body) {
  const b = await call('backup.list');
  const s = state.settings;
  body.append(h('h3', null, t('set_backup')),
    h('table', { class: 'kv' }, h('tr', null, h('th', null, t('backup_folder')), h('td', { dir: 'ltr' }, b.dir)),
      h('tr', null, h('th', null, t('last_backup')), h('td', null, b.last ? b.last.replace('T', ' ').slice(0, 16) : t('never'))),
      h('tr', null, h('th', null, t('data_file')), h('td', { dir: 'ltr' }, s.data_path))),
    h('div', { class: 'row wrap' },
      btn(t('backup_now'), (e) => busy(e.target, () => call('backup.now')).then(() => { toast(t('backup_done')); clear(body); tabBackup(body); }).catch(() => {}), 'primary'),
      btn(t('backup_copy'), (e) => busy(e.target, () => call('backup.saveAs')).then((ok) => ok && toast(t('backup_done'))).catch(() => {})),
      btn(t('choose_backup_folder'), (e) => busy(e.target, () => call('backup.setDir', {})).then((ok) => { if (ok) { clear(body); tabBackup(body); } }).catch(() => {})),
      s.backup_dir ? btn(t('default_folder'), (e) => busy(e.target, () => call('backup.setDir', { reset: true })).then(() => { clear(body); tabBackup(body); }).catch(() => {})) : null),
    h('p', { class: 'hint' }, t('backup_hint')));
  settingsForm(body, [{ key: 'backup_hours', label: 'backup_hours', type: 'num', hint: 'backup_hours_hint' }, { key: 'backup_keep', label: 'backup_keep', type: 'num' }]);
  body.append(h('hr'), h('h3', null, t('restore')), h('div', { class: 'banner warn' }, t('restore_warning')),
    btn(t('restore_from_file'), () => restore({})),
    b.files.length ? h('table', { class: 'grid' }, h('tbody', null, b.files.map((f) => h('tr', null, h('td', { dir: 'ltr' }, f.name), h('td', null, f.time.replace('T', ' ').slice(0, 16)), h('td', { class: 'n' }, Math.ceil(f.size / 1024) + ' KB'),
      h('td', null, btn(t('restore'), () => restore({ name: f.name }), 'small')))))) : h('p', { class: 'muted' }, t('no_backups')));
  async function restore(p) {
    if (!(await confirmBox(t('restore_q'), t('restore'), true))) return;
    try { if (await call('backup.restore', p)) { toast(t('restore_done')); setTimeout(() => location.reload(), 800); } }
    catch (e) { toast(errText(e), 'bad'); }
  }
}

function tabSecurity(body) {
  settingsForm(body, [{ key: 'idle_minutes', label: 'idle_minutes', type: 'num', hint: 'idle_minutes_hint' }]);
  body.append(h('hr'), h('h3', null, t('recovery_title')), h('p', { class: 'hint' }, t('new_recovery_hint')),
    btn(t('new_recovery_key'), async (e) => {
      if (!(await confirmBox(t('new_recovery_q')))) return;
      try {
        const key = await call('users.resetRecovery');
        modal({ title: t('recovery_title'), body: h('div', null, h('p', null, t('recovery_text')), h('div', { class: 'recovery-key', dir: 'ltr' }, key)),
          actions: [{ label: t('print'), onclick: () => printRecovery(key) }, { label: t('close'), cls: 'primary', onclick: (c) => c() }] });
      } catch (er) { toast(errText(er), 'bad'); }
    }));
}

async function tabLog(body) {
  const rows = await call('audit.list');
  body.append(h('h3', null, t('set_log')), h('p', { class: 'hint' }, t('log_hint')),
    h('table', { class: 'grid' }, h('thead', null, h('tr', null, [t('date'), t('user_name'), t('action'), t('details')].map((x) => h('th', null, x)))),
      h('tbody', null, rows.map((r) => h('tr', null, h('td', { class: 'nowrap' }, fmtDate(r.at) + ' ' + r.at.slice(11, 16)), h('td', null, r.user_name || '—'),
        h('td', null, t('act_' + r.action.replace(/\./g, '_')) !== 'act_' + r.action.replace(/\./g, '_') ? t('act_' + r.action.replace(/\./g, '_')) : r.action), h('td', { dir: 'auto' }, r.details))))));
}
