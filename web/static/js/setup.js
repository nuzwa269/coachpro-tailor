// First-run wizard: language, licence/trial, shop details, garments,
// measurement boxes, and the owner account with its recovery key.
import { state, call, t, h, $, clear, btn, field, input, numInput, select, toast, errText, busy, applyLang, resizeImage, loadCatalog, nm, parseNum } from './core.js';
import { garmentsPanel, garmentEditor } from './catalog_edit.js';

const STEPS = ['step_language', 'step_licence', 'step_shop', 'step_garments', 'step_measurements', 'step_owner'];

export async function runSetup(done) {
  let step = 0;
  state.settings = await call('settings.get');
  await loadCatalog();
  if (state.info.license.mode !== 'none') step = 2; // trial or key already done (wizard reopened)
  const root = clear($('#app'));
  const wrap = h('div', { class: 'wizard' });
  root.append(wrap);

  const draw = () => {
    clear(wrap);
    wrap.append(h('div', { class: 'wiz-head' },
      h('h1', null, t('setup_title')),
      h('ol', { class: 'steps' }, STEPS.map((s, i) => h('li', { class: i === step ? 'on' : i < step ? 'done' : '' }, t(s))))));
    const body = h('div', { class: 'card wiz-body' });
    wrap.append(body);
    [stepLanguage, stepLicence, stepShop, stepGarments, stepMeasurements, stepOwner][step](body);
  };
  const next = () => { step++; draw(); };
  const back = () => { if (step > 0) { step--; draw(); } };
  const nav = (onNext, nextLabel, noBack) => h('div', { class: 'row between wiz-nav' },
    noBack ? h('span') : btn(t('back'), back), (() => { const b = btn(nextLabel || t('next'), () => busy(b, onNext).catch(() => {}), 'primary'); return b; })());

  function stepLanguage(body) {
    const choose = async (l) => {
      await call('settings.save', { language: l, receipt_lang: l });
      state.settings.language = l; applyLang(l); next();
    };
    body.append(h('h2', null, 'زبان منتخب کریں / Choose language'),
      h('div', { class: 'row big-choices' }, btn('اردو', () => choose('ur'), 'big'), btn('English', () => choose('en'), 'big')),
      h('p', { class: 'hint' }, t('language_hint')));
  }

  function stepLicence(body) {
    const lic = state.info.license;
    const key = h('textarea', { rows: 3, dir: 'ltr', class: 'key-input', placeholder: 'CPT-XXXXX-…' });
    const trialB = btn(t('start_trial'), () => busy(trialB, async () => {
      state.info.license = await call('setup.startTrial');
      if (state.info.license.mode === 'trial') next();
      else { toast(t('trial_used'), 'bad'); draw(); }
    }), 'primary');
    const keyB = btn(t('activate'), () => busy(keyB, async () => {
      state.info.license = await call('license.activate', { key: key.value });
      toast(t('licence_ok')); next();
    }));
    body.append(h('h2', null, t('step_licence')),
      h('div', { class: 'grid2' },
        h('div', { class: 'card' }, h('h3', null, t('trial_title')), h('p', null, t('trial_text')), trialB),
        h('div', { class: 'card' }, h('h3', null, t('have_key')), h('p', { class: 'hint' }, t('machine_code_help')),
          h('div', { class: 'machine-code', dir: 'ltr' }, lic.machine_code), field(t('licence_key'), key), keyB)),
      nav(async () => { if (state.info.license.mode === 'none') throw Object.assign(new Error(), { code: 'err_licence_first' }); next(); }));
  }

  function stepShop(body) {
    const s = state.settings;
    const f = {
      shop_name_ur: input({ value: s.shop_name_ur, dir: 'rtl' }), shop_name_en: input({ value: s.shop_name_en, dir: 'ltr' }),
      address: h('textarea', { rows: 2 }, s.address), phone: input({ value: s.phone, dir: 'ltr' }), whatsapp: input({ value: s.whatsapp, dir: 'ltr' }),
      currency: input({ value: s.currency, class: 'short' }), receipt_start: numInput({ value: s.receipt_start }), delivery_days: numInput({ value: s.delivery_days }),
    };
    let logo = s.logo || '';
    const prev = h('div', { class: 'logo-prev' });
    const showLogo = () => { clear(prev); if (logo) prev.append(h('img', { src: logo, alt: '' }), btn(t('remove'), () => { logo = ''; showLogo(); }, 'small')); };
    showLogo();
    const file = h('input', { type: 'file', accept: 'image/png,image/jpeg', onchange: async (e) => {
      try { logo = await resizeImage(e.target.files[0], 320, 'image/png'); showLogo(); } catch (er) { toast(errText(er), 'bad'); }
    } });
    body.append(h('h2', null, t('step_shop')), h('p', { class: 'hint' }, t('shop_hint')),
      h('div', { class: 'grid2' }, field(t('shop_name_ur'), f.shop_name_ur), field(t('shop_name_en'), f.shop_name_en),
        field(t('address'), f.address), field(t('phone'), f.phone), field(t('whatsapp'), f.whatsapp), field(t('currency'), f.currency),
        field(t('receipt_start'), f.receipt_start, t('receipt_start_hint')), field(t('delivery_days'), f.delivery_days, t('delivery_days_hint')),
        field(t('logo'), h('div', null, file, prev), t('logo_hint'))),
      h('div', { class: 'row' }, btn(t('import_setup'), async (e) => {
        try { if (await call('setup.import')) { toast(t('setup_imported')); state.settings = await call('settings.get'); await loadCatalog(); draw(); } }
        catch (er) { toast(errText(er), 'bad'); }
      }, 'small'), h('small', { class: 'hint' }, t('import_setup_hint'))),
      nav(async () => {
        if (!f.shop_name_ur.value.trim() && !f.shop_name_en.value.trim()) throw Object.assign(new Error(), { code: 'err_shop_name' });
        const v = { logo };
        for (const k in f) v[k] = f[k].value;
        await call('settings.save', v);
        Object.assign(state.settings, v);
        next();
      }));
  }

  function stepGarments(body) {
    const box = h('div');
    body.append(h('h2', null, t('step_garments')), h('p', { class: 'hint' }, t('garments_hint')), box, nav(async () => next()));
    garmentsPanel(box, true);
  }

  function stepMeasurements(body) {
    const list = h('div', { class: 'measure-list' });
    const drawList = () => {
      clear(list);
      for (const g of state.catalog.garments.filter((x) => x.is_active)) {
        list.append(h('div', { class: 'card' }, h('div', { class: 'row between' }, h('h3', null, nm(g)), btn(t('edit'), () => garmentEditor(g, drawList), 'small')),
          h('div', { class: 'chips' }, g.fields.map((f) => h('span', { class: 'chip' }, nm(f), f.unit ? ' (' + f.unit + ')' : ''))),
          g.options.length ? h('small', { class: 'hint' }, t('design_options') + ': ' + [...new Set(g.options.map((o) => nm({ name_ur: o.group_ur, name_en: o.group_en })))].join('، ')) : null));
      }
    };
    drawList();
    body.append(h('h2', null, t('step_measurements')), h('p', { class: 'hint' }, t('measurements_hint')), list, nav(async () => next()));
  }

  function stepOwner(body) {
    const name = input({ value: 'admin', autocomplete: 'username' });
    const p1 = input({ type: 'password', autocomplete: 'new-password' }); const p2 = input({ type: 'password', autocomplete: 'new-password' });
    body.append(h('h2', null, t('step_owner')), h('p', { class: 'hint' }, t('owner_hint')),
      h('div', { class: 'grid2' }, field(t('user_name'), name), h('div'), field(t('password'), p1, t('password_hint')), field(t('confirm_password'), p2)),
      nav(async () => {
        if (p1.value !== p2.value) throw Object.assign(new Error(), { code: 'err_password_match' });
        const r = await call('setup.createOwner', { name: name.value, password: p1.value });
        showRecovery(body, r.recovery_key);
      }, t('finish_setup')));
  }

  function showRecovery(body, key) {
    clear(body);
    const ok = h('input', { type: 'checkbox' });
    const fin = btn(t('start_using'), () => { if (!ok.checked) return toast(t('confirm_written'), 'bad'); done(); }, 'primary');
    body.append(h('h2', null, t('recovery_title')), h('p', null, t('recovery_text')),
      h('div', { class: 'recovery-key', dir: 'ltr' }, key),
      h('div', { class: 'row' }, btn(t('print'), () => printRecovery(key)), btn(t('copy'), async () => { try { await navigator.clipboard.writeText(key); toast(t('copied')); } catch { } })),
      h('label', { class: 'check' }, ok, t('i_wrote_it')), fin);
  }
  draw();
}

export function printRecovery(key) {
  const p = clear(document.getElementById('print'));
  const s = state.settings;
  p.append(h('div', { class: 'sheet' }, h('h2', null, t('app_name') + ' — ' + (s.shop_name_ur || s.shop_name_en)),
    h('h3', null, t('recovery_title')), h('div', { class: 'recovery-key', dir: 'ltr' }, key), h('p', null, t('recovery_text'))));
  window.print();
}
