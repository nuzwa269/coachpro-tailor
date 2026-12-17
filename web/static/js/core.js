// Core helpers shared by every screen: talking to the app, translations,
// building elements, dialogs and number/date formatting.
import { S } from './strings.js';

export const state = { info: null, settings: {}, catalog: null, user: null, lang: 'ur' };

// ---------- calling the app ----------
export class ApiError extends Error {
  constructor(code) { super(code); this.code = code; }
}

let onSessionLost = () => {};
let onLocked = () => {};
export function setApiHooks(session, locked) { onSessionLost = session; onLocked = locked; }

let apiToken = '';
export async function call(method, params) {
  let raw;
  const body = JSON.stringify(params === undefined ? null : params);
  if (window.cpCall) {
    raw = await window.cpCall(method, body);
  } else {
    // In the desktop app the window gives a per-launch token; the local
    // server refuses API calls without it.
    if (window.cpToken && !apiToken) apiToken = await window.cpToken();
    const r = await fetch('/api/' + method, { method: 'POST', body, headers: apiToken ? { 'X-CP-Token': apiToken } : {} });
    raw = await r.text();
  }
  const res = typeof raw === 'string' ? JSON.parse(raw) : raw;
  if (!res.ok) {
    if (res.error === 'err_session' && method !== 'auth.login') onSessionLost();
    if (res.error === 'err_locked') onLocked();
    throw new ApiError(res.error);
  }
  return res.data;
}

// ---------- translations ----------
export function t(key, vars) {
  const e = S[key];
  let s = e ? (state.lang === 'en' ? e[1] : e[0]) : key;
  if (vars) for (const k in vars) s = s.split('{' + k + '}').join(vars[k]);
  return s;
}
// tIn translates into a given language (for receipts printed in another language).
export function tIn(lang, key, vars) {
  const keep = state.lang; state.lang = lang;
  try { return t(key, vars); } finally { state.lang = keep; }
}
// nm picks the Urdu or English name of a catalog thing.
export function nm(o, lang) {
  if (!o) return '';
  const l = lang || state.lang;
  const ur = o.name_ur ?? o.garment_ur ?? o.cat_ur ?? o.group_ur;
  const en = o.name_en ?? o.garment_en ?? o.cat_en ?? o.group_en;
  return (l === 'en' ? (en || ur) : (ur || en)) || '';
}
export function errText(e) {
  const code = e && e.code ? e.code : 'err_internal';
  if (S[code]) return t(code);
  console.error(e);
  return t('err_internal');
}
export function applyLang(lang) {
  state.lang = lang === 'en' ? 'en' : 'ur';
  document.documentElement.lang = state.lang;
  document.documentElement.dir = state.lang === 'ur' ? 'rtl' : 'ltr';
  document.body.classList.toggle('nastaliq', state.lang === 'ur' && state.settings.nastaliq_titles !== '0');
}

// ---------- elements ----------
export function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (v === undefined || v === null || v === false) continue;
      if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
      else if (k === 'class') el.className = v;
      else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
      else if (k === 'value') el.value = v;
      else if (k === 'checked') el.checked = !!v;
      else if (k === 'html') el.innerHTML = v; // only used with our own fixed markup
      else el.setAttribute(k, v === true ? '' : v);
    }
  }
  add(el, kids);
  return el;
}
function add(el, kids) {
  for (const k of kids) {
    if (k === null || k === undefined || k === false) continue;
    if (Array.isArray(k)) add(el, k);
    else el.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
}
export const $ = (sel, root = document) => root.querySelector(sel);
export const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];
export function clear(el) { while (el.firstChild) el.firstChild.remove(); return el; }

export function field(label, input, hint) {
  return h('label', { class: 'field' }, h('span', { class: 'lbl' }, label), input, hint ? h('small', { class: 'hint' }, hint) : null);
}
export function input(attrs) { return h('input', Object.assign({ type: 'text' }, attrs)); }
export function numInput(attrs) {
  return h('input', Object.assign({ type: 'text', inputmode: 'decimal', class: 'num' }, attrs));
}
export function select(options, value, attrs) {
  const s = h('select', attrs || {});
  for (const o of options) {
    const op = h('option', { value: o.value }, o.label);
    if (String(o.value) === String(value)) op.selected = true;
    s.append(op);
  }
  return s;
}
export function btn(label, onclick, cls) {
  return h('button', { type: 'button', class: 'btn ' + (cls || ''), onclick }, label);
}
// busy runs an async action with the button disabled, showing errors as a toast.
export async function busy(button, fn) {
  if (button) button.disabled = true;
  try { return await fn(); }
  catch (e) { toast(errText(e), 'bad'); throw e; }
  finally { if (button) button.disabled = false; }
}
export function quiet(p) { return p.catch(() => {}); }

// ---------- toasts & dialogs ----------
export function toast(msg, kind) {
  const box = $('#toasts');
  const el = h('div', { class: 'toast ' + (kind || 'good') }, msg);
  box.append(el);
  setTimeout(() => el.remove(), kind === 'bad' ? 6000 : 3000);
}
export function modal({ title, body, actions, wide, onclose }) {
  const back = h('div', { class: 'modal-back' });
  const close = () => { back.remove(); document.removeEventListener('keydown', esc); if (onclose) onclose(); };
  const esc = (e) => { if (e.key === 'Escape') close(); };
  document.addEventListener('keydown', esc);
  const foot = h('div', { class: 'modal-foot' });
  for (const a of actions || []) foot.append(btn(a.label, () => a.onclick(close), a.cls));
  const box = h('div', { class: 'modal' + (wide ? ' wide' : '') },
    h('div', { class: 'modal-head' }, h('h3', null, title), h('button', { type: 'button', class: 'x', onclick: close, 'aria-label': t('close') }, '×')),
    h('div', { class: 'modal-body' }, body), foot);
  back.append(box);
  document.body.append(back);
  const f = box.querySelector('input,select,textarea');
  if (f) setTimeout(() => f.focus(), 30);
  return { close, box };
}
export function confirmBox(msg, okLabel, danger) {
  return new Promise((res) => {
    modal({ title: t('please_confirm'), body: h('p', null, msg), onclose: () => res(false), actions: [
      { label: t('cancel'), onclick: (c) => { c(); } },
      { label: okLabel || t('yes'), cls: danger ? 'danger' : 'primary', onclick: (c) => { res(true); c(); } },
    ] });
  });
}

// ---------- numbers & dates ----------
const urDigits = '۰۱۲۳۴۵۶۷۸۹';
export function toUrduDigits(s) { return String(s).replace(/[0-9]/g, (d) => urDigits[d]); }
export function parseNum(v) {
  if (typeof v === 'number') return v;
  const s = String(v || '').replace(/[۰-۹]/g, (d) => urDigits.indexOf(d)).replace(/[٠-٩]/g, (d) => '٠١٢٣٤٥٦٧٨٩'.indexOf(d)).replace(/[,\s]/g, '');
  const n = parseFloat(s);
  return isNaN(n) ? 0 : n;
}
export function num(n) {
  const dec = state.settings.decimals === '2' ? 2 : 0;
  return Number(n || 0).toLocaleString('en-US', { minimumFractionDigits: dec, maximumFractionDigits: dec });
}
export function money(n) { return (state.settings.currency || 'Rs') + ' ' + num(n); }
export function today() { return (state.info && state.info.today) || new Date().toISOString().slice(0, 10); }
export function addDays(d, n) {
  const x = new Date(d + 'T12:00:00'); x.setDate(x.getDate() + n);
  return x.toISOString().slice(0, 10);
}
export function fmtDate(d) {
  if (!d) return '';
  const [y, m, dd] = d.slice(0, 10).split('-');
  switch (state.settings.date_format) {
    case 'yyyy-mm-dd': return `${y}-${m}-${dd}`;
    case 'dd/mm/yyyy': return `${dd}/${m}/${y}`;
    default: return `${dd}-${m}-${y}`;
  }
}
export function monthStart(d) { return d.slice(0, 8) + '01'; }
export function dateInput(value, attrs) { return h('input', Object.assign({ type: 'date', value: value || '' }, attrs || {})); }

export function isOwner() { return state.user && state.user.role === 'owner'; }
export function canWrite() { return !!(state.info && state.info.license && state.info.license.can_write); }

// resizeImage reads an image file and returns a data URL no larger than max px.
export function resizeImage(file, max, type) {
  return new Promise((res, rej) => {
    if (!file || !/^image\//.test(file.type)) return rej(new ApiError('err_photo'));
    const fr = new FileReader();
    fr.onerror = () => rej(new ApiError('err_photo'));
    fr.onload = () => {
      const img = new Image();
      img.onerror = () => rej(new ApiError('err_photo'));
      img.onload = () => {
        const k = Math.min(1, max / Math.max(img.width, img.height));
        const c = document.createElement('canvas');
        c.width = Math.round(img.width * k); c.height = Math.round(img.height * k);
        const g = c.getContext('2d');
        if (type === 'image/jpeg') { g.fillStyle = '#fff'; g.fillRect(0, 0, c.width, c.height); }
        g.drawImage(img, 0, 0, c.width, c.height);
        res(c.toDataURL(type || 'image/png', 0.85));
      };
      img.src = fr.result;
    };
    fr.readAsDataURL(file);
  });
}

export async function loadCatalog() {
  state.catalog = await call('catalog.get');
  return state.catalog;
}
export function garment(id) { return (state.catalog?.garments || []).find((g) => g.id === id); }
export function activeGarments() { return (state.catalog?.garments || []).filter((g) => g.is_active); }
export function activeStages() { return (state.catalog?.stages || []).filter((s) => s.is_active); }
export function stageName(id) { const s = (state.catalog?.stages || []).find((x) => x.id === id); return s ? nm(s) : ''; }

export function payMethods() {
  return ['cash', 'bank', 'wallet', 'card', 'other'].map((m) => ({ value: m, label: t('pay_' + m) }));
}
export function csvText(rows) {
  return rows.map((r) => r.map((c) => {
    const s = String(c ?? '');
    return /[",\n]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
  }).join(',')).join('\r\n');
}
export async function saveCSV(name, rows, button) {
  const ok = await busy(button, () => call('files.saveCSV', { name, text: csvText(rows) }));
  if (ok) toast(t('saved'));
}
