// Automated accessibility checks of the web interface, run on the demo build (no daemon) in
// headless Chrome over the DevTools protocol, with no extra packages. Every page and the
// dialogs that open from a button are checked for what a program can see:
//   - form fields without a label (visible <label>, aria-label or aria-labelledby);
//   - buttons and links without a name;
//   - images without alt text;
//   - ids used twice;
//   - bars and meters that do not tell their value (role meter/progressbar with aria-valuenow);
//   - the page's lang, and headings that skip a level.
// It does not replace people using a screen reader or only a keyboard (see ACCESSIBILITY.md).
//   cd web && npm run build:demo && node ../dev/shots/a11y.mjs dist-demo
import { spawn } from 'node:child_process'
import { createServer } from 'node:http'
import { readFileSync, existsSync, mkdtempSync } from 'node:fs'
import { join, extname, resolve } from 'node:path'
import { tmpdir } from 'node:os'

const root = resolve(process.argv[2] || 'dist-demo')
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.json': 'application/json' }
const server = createServer((req, res) => {
  let p = decodeURIComponent(new URL(req.url, 'http://x').pathname)
  if (p.endsWith('/')) p += 'index.html'
  const f = join(root, p)
  if (!f.startsWith(root) || !existsSync(f)) { res.writeHead(404); res.end(); return }
  res.writeHead(200, { 'Content-Type': types[extname(f)] || 'application/octet-stream' })
  res.end(readFileSync(f))
}).listen(0, '127.0.0.1')
await new Promise(r => server.on('listening', r))
const base = `http://127.0.0.1:${server.address().port}/`

const port = 9333 + Math.floor(Math.random() * 500)
const bin = process.env.CHROME || 'google-chrome'
const chrome = spawn(bin, ['--headless=new', `--remote-debugging-port=${port}`, '--no-first-run', '--no-sandbox',
  '--user-data-dir=' + mkdtempSync(join(tmpdir(), 'hz-a11y-')), '--window-size=1280,900', 'about:blank'], { stdio: 'ignore' })
const sleep = ms => new Promise(r => setTimeout(r, ms))
let target
for (let i = 0; i < 100 && !target; i++) { await sleep(200); try { target = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find(t => t.type === 'page') } catch {} }
if (!target) { console.error('Chrome did not start (set CHROME to its path)'); process.exit(2) }
const ws = new WebSocket(target.webSocketDebuggerUrl)
await new Promise(r => ws.onopen = r)
let id = 0; const pending = new Map()
ws.onmessage = e => { const m = JSON.parse(e.data); if (m.id && pending.has(m.id)) { pending.get(m.id)(m.result); pending.delete(m.id) } }
const cdp = (method, params = {}) => new Promise(r => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })) })
const js = async expr => (await cdp('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true })).result?.value
await cdp('Page.enable'); await cdp('Runtime.enable')

// The audit, run inside the page: a list of "what: where" strings.
const audit = `(() => {
  const out = []
  const visible = el => el.checkVisibility ? el.checkVisibility({ visibilityProperty: true }) : el.getClientRects().length > 0
  const where = el => (el.outerHTML.replace(/\\s+/g, ' ').slice(0, 110))
  const named = el => {
    if ((el.getAttribute('aria-label') || '').trim()) return true
    const lb = el.getAttribute('aria-labelledby')
    if (lb && lb.split(/\\s+/).some(i => (document.getElementById(i)?.textContent || '').trim())) return true
    return false
  }
  if (!document.documentElement.lang) out.push('page has no lang')
  for (const el of document.querySelectorAll('input, select, textarea')) {
    if (!visible(el) || el.type === 'hidden') continue
    if (named(el) || (el.labels && [...el.labels].some(l => l.textContent.trim())) || (el.title || '').trim()) continue
    out.push('field without a label: ' + where(el))
  }
  for (const el of document.querySelectorAll('button, a[href], [role=button]')) {
    if (!visible(el)) continue
    const text = (el.innerText || '').trim() || [...el.querySelectorAll('img[alt], svg title')].map(x => x.getAttribute('alt') || x.textContent).join('').trim()
    if (!text && !named(el) && !(el.title || '').trim()) out.push('button or link without a name: ' + where(el))
  }
  for (const el of document.querySelectorAll('img')) if (!el.hasAttribute('alt')) out.push('image without alt: ' + where(el))
  const ids = {}
  for (const el of document.querySelectorAll('[id]')) ids[el.id] = (ids[el.id] || 0) + 1
  for (const [k, n] of Object.entries(ids)) if (n > 1) out.push('id used ' + n + ' times: ' + k)
  for (const el of document.querySelectorAll('.bar')) {
    if (!visible(el)) continue
    const r = el.getAttribute('role')
    if ((r !== 'meter' && r !== 'progressbar') || !el.hasAttribute('aria-valuenow') || !named(el)) out.push('bar that does not tell its value: ' + where(el))
  }
  let last = 0
  for (const h of document.querySelectorAll('h1, h2, h3, h4, h5, h6')) {
    if (!visible(h)) continue
    const n = +h.tagName[1]
    if (last && n > last + 1) out.push('heading skips a level (h' + last + ' to h' + n + '): ' + where(h))
    last = n
  }
  return out
})()`

const pages = ['#/', '#/storage', '#/shares', '#/users', '#/protection', '#/services', '#/monitoring', '#/activity', '#/settings']
const found = new Map()
const check = async label => {
  for (const p of (await js(audit)) || []) {
    if (!found.has(p)) found.set(p, label)
  }
}
await cdp('Page.navigate', { url: base + 'index.html' }); await sleep(1500)
await check('first page')
for (const p of pages) {
  await cdp('Page.navigate', { url: base + 'index.html?v=' + (++id) + p }); await sleep(1500)
  await check(p)
  // Dialogs and forms that open from a button: open each once, check, close.
  const n = await js(`[...document.querySelectorAll('main button')].filter(b => !b.disabled && !b.classList.contains('danger')).length`)
  for (let i = 0; i < Math.min(n, 25); i++) {
    await js(`[...document.querySelectorAll('main button')].filter(b => !b.disabled && !b.classList.contains('danger'))[${i}]?.click()`)
    await sleep(500)
    await check(p + ' after button ' + (i + 1))
    await js(`document.querySelectorAll('dialog[open]').forEach(d => d.close())`)
    await cdp('Page.navigate', { url: base + 'index.html?v=' + (++id) + p }); await sleep(900)
  }
}
ws.close(); chrome.kill(); server.close()
for (const [p, where] of found) console.log(`${where}: ${p}`)
console.log(found.size ? `${found.size} problems` : 'no problems found')
process.exit(found.size ? 1 : 0)
