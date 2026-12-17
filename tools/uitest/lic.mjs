import { JSDOM } from 'jsdom'; import fs from 'node:fs'; import path from 'node:path'; import { pathToFileURL } from 'node:url';
const STATIC = process.argv[2], BASE = 'http://127.0.0.1:8765';
const dom = new JSDOM(fs.readFileSync(path.join(STATIC, 'index.html'), 'utf8').replace(/<script[^>]*><\/script>/, ''), { url: BASE + '/', pretendToBeVisual: true });
const { window } = dom;
for (const k of Object.getOwnPropertyNames(window)) { if (!(k in globalThis)) { try { globalThis[k] = window[k]; } catch {} } }
globalThis.window = window; globalThis.document = window.document; globalThis.location = window.location;
window.cpCall = async (m, p) => (await fetch(BASE + '/api/' + m, { method: 'POST', body: p })).text();
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
await import(pathToFileURL(path.join(STATIC, 'js/main.js')).href);
await sleep(600);
const f = document.querySelector('form.login');
if (f) {
  const ins = f.querySelectorAll('input'); ins[0].value = 'admin'; ins[1].value = 'secret1';
  f.dispatchEvent(new window.Event('submit', { cancelable: true })); await sleep(700);
}
console.log('APP:', document.getElementById('app').textContent.replace(/\s+/g, ' ').slice(0, 300));
const m = document.querySelector('.modal'); console.log('MODAL:', m ? m.textContent.replace(/\s+/g, ' ') : '-');
const r = JSON.parse(await window.cpCall('orders.create', JSON.stringify({ customer_id: 1, items: [] }))); console.log('write attempt ->', r.error);
process.exit(0);
