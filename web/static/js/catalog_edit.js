// Editors for garment types (with their measurement boxes and design
// options), order stages and expense categories. Used by the setup wizard
// and the Settings screen.
import { state, call, t, nm, h, clear, btn, field, input, numInput, modal, toast, errText, busy, num, parseNum, loadCatalog } from './core.js';

function moveIn(arr, i, d) { const j = i + d; if (j < 0 || j >= arr.length) return; [arr[i], arr[j]] = [arr[j], arr[i]]; }

export function garmentEditor(g0, onSaved) {
  const g = JSON.parse(JSON.stringify(g0 || { id: 0, name_ur: '', name_en: '', base_rate: 0, default_days: 0, is_active: true, fields: [], options: [] }));
  g.fields = g.fields || []; g.options = g.options || [];
  const nu = input({ value: g.name_ur, dir: 'rtl' }); const ne = input({ value: g.name_en, dir: 'ltr' });
  const rate = numInput({ value: g.base_rate || '' }); const days = numInput({ value: g.default_days || '' });
  const active = h('input', { type: 'checkbox', checked: g.is_active });
  const fieldsBox = h('div'); const optsBox = h('div');
  const drawFields = () => {
    clear(fieldsBox);
    g.fields.forEach((f, i) => {
      fieldsBox.append(h('div', { class: 'row edit-row' },
        h('span', { class: 'idx' }, i + 1),
        input({ value: f.name_ur, dir: 'rtl', placeholder: t('name_ur'), oninput: (e) => { f.name_ur = e.target.value; } }),
        input({ value: f.name_en, dir: 'ltr', placeholder: t('name_en'), oninput: (e) => { f.name_en = e.target.value; } }),
        input({ value: f.unit, class: 'short', placeholder: t('unit'), oninput: (e) => { f.unit = e.target.value; } }),
        btn('▲', () => { moveIn(g.fields, i, -1); drawFields(); }, 'small'),
        btn('▼', () => { moveIn(g.fields, i, 1); drawFields(); }, 'small'),
        btn(t('remove'), () => { g.fields.splice(i, 1); drawFields(); }, 'small danger')));
    });
    fieldsBox.append(btn('+ ' + t('add_field'), () => { g.fields.push({ id: 0, name_ur: '', name_en: '', unit: '' }); drawFields(); fieldsBox.querySelectorAll('input')[g.fields.length * 3 - 3]?.focus(); }, 'small'));
  };
  const drawOpts = () => {
    clear(optsBox);
    g.options.forEach((o, i) => {
      optsBox.append(h('div', { class: 'row edit-row' },
        input({ value: o.group_ur, dir: 'rtl', placeholder: t('group_ur'), oninput: (e) => { o.group_ur = e.target.value; } }),
        input({ value: o.group_en, dir: 'ltr', placeholder: t('group_en'), oninput: (e) => { o.group_en = e.target.value; } }),
        input({ value: o.name_ur, dir: 'rtl', placeholder: t('option_ur'), oninput: (e) => { o.name_ur = e.target.value; } }),
        input({ value: o.name_en, dir: 'ltr', placeholder: t('option_en'), oninput: (e) => { o.name_en = e.target.value; } }),
        numInput({ value: o.extra_price || '', class: 'num short', placeholder: t('extra_price'), oninput: (e) => { o.extra_price = parseNum(e.target.value); } }),
        btn(t('remove'), () => { g.options.splice(i, 1); drawOpts(); }, 'small danger')));
    });
    optsBox.append(btn('+ ' + t('add_option'), () => {
      const last = g.options[g.options.length - 1];
      g.options.push({ id: 0, group_ur: last ? last.group_ur : '', group_en: last ? last.group_en : '', name_ur: '', name_en: '', extra_price: 0 });
      drawOpts();
    }, 'small'));
  };
  drawFields(); drawOpts();
  modal({ wide: true, title: g.id ? t('edit_garment') : t('add_garment'), body: h('div', null,
    h('div', { class: 'grid3' }, field(t('name_ur'), nu), field(t('name_en'), ne), field(t('base_rate'), rate), field(t('default_days'), days, t('default_days_hint')),
      h('label', { class: 'check' }, active, t('active'))),
    h('h4', null, t('measurement_boxes')), h('p', { class: 'hint' }, t('measurement_boxes_hint')), fieldsBox,
    h('h4', null, t('design_options')), h('p', { class: 'hint' }, t('design_options_hint')), optsBox),
  actions: [{ label: t('cancel'), onclick: (c) => c() }, { label: t('save'), cls: 'primary', onclick: async (c) => {
    g.name_ur = nu.value; g.name_en = ne.value; g.base_rate = parseNum(rate.value); g.default_days = Math.round(parseNum(days.value)); g.is_active = active.checked;
    g.fields = g.fields.filter((f) => (f.name_ur || f.name_en).trim());
    g.options = g.options.filter((o) => (o.name_ur || o.name_en).trim());
    try { await call('catalog.saveGarment', g); await loadCatalog(); c(); toast(t('saved')); onSaved && onSaved(); }
    catch (e) { toast(errText(e), 'bad'); }
  } }] });
}

// garmentsPanel lists garment types with quick edits for rate, days and on/off.
export function garmentsPanel(box, simple) {
  const draw = () => {
    clear(box);
    const list = state.catalog.garments;
    const tbl = h('table', { class: 'grid' }, h('thead', null, h('tr', null,
      h('th', null, t('active')), h('th', null, t('garment')), h('th', null, t('base_rate')), h('th', null, t('default_days')),
      h('th', null, t('measurement_boxes')), h('th', null, ''))));
    const tb = h('tbody');
    list.forEach((g, i) => {
      const save = async (patch) => {
        try { await call('catalog.saveGarment', Object.assign({}, g, patch)); await loadCatalog(); draw(); }
        catch (e) { toast(errText(e), 'bad'); draw(); }
      };
      tb.append(h('tr', { class: g.is_active ? '' : 'off' },
        h('td', null, h('input', { type: 'checkbox', checked: g.is_active, onchange: (e) => save({ is_active: e.target.checked }) })),
        h('td', null, h('b', null, g.name_ur), h('br'), h('small', { dir: 'ltr' }, g.name_en)),
        h('td', null, numInput({ value: g.base_rate ? num(g.base_rate) : '', class: 'num short', onchange: (e) => save({ base_rate: parseNum(e.target.value) }) })),
        h('td', null, numInput({ value: g.default_days || '', class: 'num short', onchange: (e) => save({ default_days: Math.round(parseNum(e.target.value)) }) })),
        h('td', null, h('small', null, g.fields.map((f) => nm(f)).join('، '))),
        h('td', { class: 'nowrap' },
          btn(t('edit'), () => garmentEditor(g, draw), 'small'),
          simple ? null : btn('▲', () => reorder(i, -1), 'small'),
          simple ? null : btn('▼', () => reorder(i, 1), 'small'))));
    });
    tbl.append(tb);
    box.append(tbl, btn('+ ' + t('add_garment'), () => garmentEditor(null, draw)));
  };
  const reorder = async (i, d) => {
    const ids = state.catalog.garments.map((g) => g.id);
    moveIn(ids, i, d);
    try { await call('catalog.reorderGarments', ids); await loadCatalog(); draw(); } catch (e) { toast(errText(e), 'bad'); }
  };
  draw();
}

// listEditor edits a simple ordered list of things with Urdu/English names.
function listEditor(box, items, extra, saveFn, title, hint) {
  const list = JSON.parse(JSON.stringify(items));
  const rows = h('div');
  const draw = () => {
    clear(rows);
    list.forEach((s, i) => {
      rows.append(h('div', { class: 'row edit-row' + (s.is_active ? '' : ' off') },
        h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: s.is_active, onchange: (e) => { s.is_active = e.target.checked; draw(); } }), t('active')),
        input({ value: s.name_ur, dir: 'rtl', placeholder: t('name_ur'), oninput: (e) => { s.name_ur = e.target.value; } }),
        input({ value: s.name_en, dir: 'ltr', placeholder: t('name_en'), oninput: (e) => { s.name_en = e.target.value; } }),
        extra ? extra(s, draw) : null,
        btn('▲', () => { moveIn(list, i, -1); draw(); }, 'small'),
        btn('▼', () => { moveIn(list, i, 1); draw(); }, 'small'),
        s.id ? null : btn(t('remove'), () => { list.splice(i, 1); draw(); }, 'small danger')));
    });
  };
  draw();
  const save = btn(t('save'), () => busy(save, async () => {
    await saveFn(list.filter((s) => (s.name_ur || s.name_en).trim()));
    await loadCatalog(); toast(t('saved'));
  }), 'primary');
  box.append(h('h3', null, title), hint ? h('p', { class: 'hint' }, hint) : null, rows,
    h('div', { class: 'row' }, btn('+ ' + t('add'), () => { list.push({ id: 0, name_ur: '', name_en: '', is_active: true, is_final: false }); draw(); }), save));
}
export function stagesPanel(box) {
  listEditor(box, state.catalog.stages, (s, draw) => h('label', { class: 'check' },
    h('input', { type: 'checkbox', checked: s.is_final, onchange: (e) => { s.is_final = e.target.checked; } }), t('final_stage')),
  (list) => call('catalog.saveStages', list), t('stages'), t('stages_hint'));
}
export function expenseCatsPanel(box) {
  listEditor(box, state.catalog.expense_categories, null, (list) => call('catalog.saveExpenseCats', list), t('expense_categories'), t('expense_categories_hint'));
}
