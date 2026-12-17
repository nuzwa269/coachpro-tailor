// Seller's key tool: create/unlock the seller key, make licence keys,
// keep the sales list, prepare the shop app copy.
let token = '';
async function call(method, params) {
  if (window.cpToken && !token) token = await window.cpToken();
  const r = await fetch('/api/' + method, { method: 'POST', body: JSON.stringify(params || {}), headers: token ? { 'X-CP-Token': token } : {} });
  const res = await r.json();
  if (!res.ok) throw new Error(res.error);
  return res.data;
}
const UR = {
  'wrong password': 'پاس ورڈ غلط ہے',
  'password must be at least 8 characters': 'پاس ورڈ کم از کم 8 حروف کا ہو',
  'the two passwords do not match': 'دونوں پاس ورڈ ایک جیسے نہیں',
  'machine code is not valid (it has 16 letters and numbers)': 'کمپیوٹر کوڈ درست نہیں (اس میں 16 حروف اور ہندسے ہوتے ہیں)',
  'shop name is needed': 'دکان کا نام لکھیں',
  'end date must be today or later': 'ختم ہونے کی تاریخ آج یا بعد کی ہو',
  'choose a licence type': 'لائسنس کی قسم منتخب کریں',
  'this app copy is already prepared with a different seller key': 'یہ ایپ پہلے کسی اور سیلر کی سے تیار ہو چکی ہے',
  'this file is not a Coachpro Tailor app, or it is damaged': 'یہ فائل Coachpro Tailor ایپ نہیں، یا خراب ہے',
  'not a Coachpro seller key file': 'یہ سیلر کی فائل نہیں',
  'too many wrong tries; wait 30 seconds': 'کئی غلط کوششیں، 30 سیکنڈ رکیں',
  'this key was not made with your seller key, or it is typed wrong': 'یہ کی آپ کی سیلر کی سے نہیں بنی، یا غلط لکھی ہے',
  'a seller key already exists on this computer': 'اس کمپیوٹر پر سیلر کی پہلے سے موجود ہے',
};
const msg = (e) => UR[e.message] || e.message;
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v); else if (k === 'value') el.value = v; else el.setAttribute(k, v === true ? '' : v);
  }
  for (const k of kids.flat()) if (k != null && k !== false) el.append(k.nodeType ? k : String(k));
  return el;
}
const app = document.getElementById('app');
function toast(text, bad) { const d = h('div', { class: bad ? 'bad' : '' }, text); document.getElementById('toast').append(d); setTimeout(() => d.remove(), bad ? 6000 : 3000); }
function field(ur, en, input) { return h('label', { class: 'f' }, h('span', { class: 'lbl' }, ur, ' ', h('small', null, en)), input); }
function button(label, fn, cls) {
  const b = h('button', { type: 'button', class: cls || '' }, label);
  b.addEventListener('click', async () => { b.disabled = true; try { await fn(); } catch (e) { toast(msg(e), true); } finally { b.disabled = false; } });
  return b;
}
async function copy(text) { try { await navigator.clipboard.writeText(text); toast('کاپی ہو گیا · Copied'); } catch { toast('کاپی نہیں ہو سکا', true); } }
const TYPES = { yearly: 'سالانہ · Yearly', lifetime: 'تاحیات · Lifetime', custom: 'مقررہ تاریخ تک · Until a date' };

let st = null, tab = 'new';
async function render() {
  st = await call('state');
  document.getElementById('who').textContent = st.has_key ? 'سیلر کی: ' + st.fingerprint : '';
  app.replaceChildren();
  if (!st.has_key) return welcome();
  if (!st.unlocked) return unlock();
  const tabs = h('div', { class: 'tabs' }, [['new', 'نئی کی · New key'], ['sales', 'فروخت · Sales'], ['prepare', 'ایپ تیار کریں · Prepare app'], ['check', 'کی جانچیں · Check key'], ['safety', 'حفاظت · Safety']]
    .map(([k, l]) => h('button', { type: 'button', class: tab === k ? 'on' : '', onclick: () => { tab = k; render(); } }, l)));
  const box = h('div');
  app.append(tabs, box);
  await ({ new: newKey, sales, prepare, check, safety })[tab](box);
}

function welcome() {
  const p1 = h('input', { type: 'password' }), p2 = h('input', { type: 'password' });
  app.append(h('div', { class: 'card' }, h('h2', null, 'پہلی بار: سیلر کی بنائیں ', h('small', null, 'First time: create your seller key')),
    h('p', null, 'سیلر کی سے ہی ہر دکان کی لائسنس کی بنتی ہے۔ یہ ایک بار بنتی ہے اور اسی پاس ورڈ سے کھلتی ہے۔'),
    h('div', { class: 'warn' }, 'یہ کی اور پاس ورڈ گم ہو گئے تو پہلے سے بیچی گئی ایپ کے لیے نئی کی نہیں بن سکے گی۔ بنانے کے بعد "حفاظت" سے اس کی کاپی USB میں ضرور رکھیں۔'),
    h('div', { class: 'grid' }, field('پاس ورڈ', 'Password (8+)', p1), field('پاس ورڈ دوبارہ', 'Confirm', p2)), h('br'),
    button('سیلر کی بنائیں · Create seller key', async () => { await call('create', { password: p1.value, confirm: p2.value }); toast('سیلر کی بن گئی'); tab = 'safety'; render(); }, 'primary')),
  h('div', { class: 'card' }, h('h2', null, 'پرانی سیلر کی فائل لائیں ', h('small', null, 'Restore a seller key file')),
    h('p', { class: 'hint' }, 'نئے کمپیوٹر پر وہی سیلر کی استعمال کرنی ہو تو اس کی محفوظ کاپی (.cpkey) کھولیں۔'),
    button('فائل کھولیں · Open file', async () => { if (await call('importKey')) { toast('سیلر کی آ گئی'); render(); } })));
}

function unlock() {
  const p = h('input', { type: 'password' });
  const go = async () => { await call('unlock', { password: p.value }); render(); };
  p.addEventListener('keydown', (e) => { if (e.key === 'Enter') go().catch((er) => toast(msg(er), true)); });
  app.append(h('div', { class: 'card' }, h('h2', null, 'سیلر کی کھولیں ', h('small', null, 'Unlock')), field('پاس ورڈ', 'Password', p), h('br'), button('کھولیں · Unlock', go, 'primary')));
  p.focus();
}

function addYear(d) { const x = new Date(d + 'T12:00:00'); x.setFullYear(x.getFullYear() + 1); x.setDate(x.getDate() - 1); return x.toISOString().slice(0, 10); }

function newKey(box) {
  const f = { shop_name: h('input'), phone: h('input', { class: 'ltr' }), machine_code: h('input', { class: 'ltr', placeholder: 'XXXX-XXXX-XXXX-XXXX' }),
    type: h('select', null, Object.entries(TYPES).map(([v, l]) => h('option', { value: v }, l))), expires_on: h('input', { type: 'date', value: addYear(st.today) }),
    amount: h('input', { class: 'ltr', inputmode: 'decimal' }), note: h('input') };
  const endField = field('ختم ہونے کی تاریخ', 'Ends on', f.expires_on);
  f.type.addEventListener('change', () => { endField.style.display = f.type.value === 'lifetime' ? 'none' : ''; if (f.type.value === 'yearly') f.expires_on.value = addYear(st.today); });
  const out = h('div');
  box.append(h('div', { class: 'card' }, h('h2', null, 'نئی لائسنس کی ', h('small', null, 'New licence key')),
    h('p', { class: 'hint' }, 'دکان والے سے ایپ میں دکھنے والا "کمپیوٹر کوڈ" لیں۔ کی صرف اسی کمپیوٹر پر چلے گی۔'),
    h('div', { class: 'grid' }, field('دکان کا نام', 'Shop name', f.shop_name), field('فون', 'Phone', f.phone), field('کمپیوٹر کوڈ', 'Machine code', f.machine_code),
      field('قسم', 'Type', f.type), endField, field('رقم', 'Amount received', f.amount), field('نوٹ', 'Note', f.note)), h('br'),
    button('کی بنائیں · Make key', async () => {
      const sale = { shop_name: f.shop_name.value, phone: f.phone.value, machine_code: f.machine_code.value, type: f.type.value,
        expires_on: f.type.value === 'lifetime' ? '' : f.expires_on.value, amount: parseFloat(f.amount.value) || 0, note: f.note.value };
      const r = await call('issue', { sale });
      out.replaceChildren(h('div', { class: 'card' }, h('h2', null, 'کی تیار ہے ', h('small', null, 'Key ready')),
        h('div', { class: 'key' }, r.sale.key), h('br'),
        h('div', { class: 'row' }, button('کی کاپی کریں · Copy key', () => copy(r.sale.key), 'primary'), button('واٹس ایپ پیغام کاپی · Copy message', () => copy(r.message))),
        h('pre', { class: 'msg' }, r.message)));
      toast('کی بن گئی اور فروخت کی فہرست میں درج ہو گئی');
    }, 'primary')), out);
}

async function sales(box) {
  const list = await call('sales');
  box.append(h('div', { class: 'card' }, h('div', { class: 'row', style: 'justify-content:space-between' }, h('h2', null, 'فروخت کی فہرست ', h('small', null, list.length + ' keys')),
    button('ایکسل (CSV) میں محفوظ کریں · Save CSV', async () => { if (await call('exportCSV')) toast('محفوظ ہو گیا'); })),
  list.length ? h('table', null, h('tr', null, ['تاریخ', 'دکان', 'فون', 'کمپیوٹر کوڈ', 'قسم', 'ختم', 'رقم', ''].map((x) => h('th', null, x))),
    list.map((s) => h('tr', null, h('td', null, s.at), h('td', null, s.shop_name), h('td', { class: 'ltr' }, s.phone), h('td', { class: 'ltr' }, s.machine_code),
      h('td', null, TYPES[s.type] || s.type), h('td', null, s.expires_on || '—'), h('td', null, s.amount || ''),
      h('td', null, button('پیغام کاپی', async () => copy(await call('message', { sale: s }))))))) : h('p', { class: 'hint' }, 'ابھی کوئی کی نہیں بنی')));
}

function prepare(box) {
  box.append(h('div', { class: 'card' }, h('h2', null, 'دکان والی ایپ تیار کریں ', h('small', null, 'Prepare the shop app')),
    h('p', null, 'نئی CoachproTailor.exe پر ایک بار یہ کریں: آپ کی سیلر کی کا پبلک حصہ ایپ میں لکھ دیا جاتا ہے تاکہ ایپ صرف آپ کی بنائی ہوئی کی قبول کرے۔ پرائیویٹ کی ایپ میں نہیں جاتی۔'),
    h('p', { class: 'hint' }, 'تیار شدہ ایپ ہی دکانوں کو دیں (یا اسی سے انسٹالر بنائیں)۔ تیار نہ کی گئی ایپ میں صرف 14 دن کی آزمائش چلتی ہے اور کوئی کی قبول نہیں ہوتی۔'),
    h('p', null, 'آپ کی سیلر کی کی پہچان: ', h('span', { class: 'fp' }, st.fingerprint)),
    button('CoachproTailor.exe منتخب کریں · Choose exe', async () => {
      const r = await call('prepareApp');
      if (r) toast('ایپ تیار ہو گئی · App prepared (' + r.fingerprint + ')');
    }, 'primary')));
}

function check(box) {
  const k = h('textarea', { rows: 3, class: 'ltr', placeholder: 'CPT-…' }); const out = h('div');
  box.append(h('div', { class: 'card' }, h('h2', null, 'کی جانچیں ', h('small', null, 'Check a key')),
    h('p', { class: 'hint' }, 'کسی دکان کی کی میں کیا لکھا ہے، یہ دیکھنے کے لیے۔'), k, h('br'), h('br'),
    button('جانچیں · Check', async () => {
      const l = await call('checkKey', { key: k.value });
      out.replaceChildren(h('table', null, [['دکان', l.shop_name], ['کمپیوٹر کوڈ', l.machine_code], ['قسم', TYPES[l.type] || l.type], ['جاری', l.issued_on], ['ختم', l.expires_on || 'کبھی نہیں']]
        .map(([a, b]) => h('tr', null, h('th', null, a), h('td', null, b)))));
    }, 'primary'), out));
}

function safety(box) {
  box.append(h('div', { class: 'card' }, h('h2', null, 'سیلر کی کی کاپی ', h('small', null, 'Back up the seller key')),
    h('div', { class: 'warn' }, 'یہ کاپی USB یا کسی محفوظ جگہ رکھیں۔ کمپیوٹر خراب ہو تو اسی سے نئے کمپیوٹر پر ٹول چلے گا۔ فائل پاس ورڈ کے بغیر نہیں کھلتی، پھر بھی کسی کو نہ دیں۔'),
    button('کاپی محفوظ کریں · Save a copy', async () => { if (await call('backupKey')) toast('کاپی محفوظ ہو گئی'); }, 'primary')),
  h('div', { class: 'card' }, h('h2', null, 'بند کریں ', h('small', null, 'Lock')), h('p', { class: 'hint' }, 'کام ختم ہو تو سیلر کی بند کر دیں۔ فائلیں: ' + st.dir),
    button('بند کریں · Lock', async () => { await call('lock'); render(); })));
}

render().catch((e) => toast(msg(e), true));
