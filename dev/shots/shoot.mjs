// Screenshots of the web interface for design review: signs in through the API, then captures
// each page with headless Chrome over the DevTools protocol (no extra packages).
//   node dev/shots/shoot.mjs https://IP:8421 user password outdir [light|dark] [lang]
import { spawn } from 'node:child_process'
import { mkdirSync, writeFileSync } from 'node:fs'
const [base, user, pass, out, theme = 'light', lang = 'en'] = process.argv.slice(2)
mkdirSync(out, { recursive: true })
process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0'
const port = 9333 + Math.floor(Math.random() * 500)
const chrome = spawn('google-chrome', ['--headless=new', `--remote-debugging-port=${port}`, '--ignore-certificate-errors', '--no-first-run',
  '--user-data-dir=' + out + '/.profile', '--window-size=1440,900', 'about:blank'], { stdio: 'ignore' })
const sleep = ms => new Promise(r => setTimeout(r, ms))
let target
for (let i = 0; i < 50 && !target; i++) { await sleep(200); try { target = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find(t => t.type === 'page') } catch {} }
const ws = new WebSocket(target.webSocketDebuggerUrl)
await new Promise(r => ws.onopen = r)
let id = 0; const pending = new Map()
ws.onmessage = e => { const m = JSON.parse(e.data); if (m.id && pending.has(m.id)) { pending.get(m.id)(m.result); pending.delete(m.id) } }
const cdp = (method, params = {}) => new Promise(r => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })) })
await cdp('Page.enable'); await cdp('Runtime.enable')
await cdp('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false })
const go = async (hash, wait = 1500) => { await cdp('Page.navigate', { url: base + '/?v=' + (++id) + hash }); await sleep(wait) }
const shot = async name => { const r = await cdp('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false }); writeFileSync(`${out}/${name}.png`, Buffer.from(r.data, 'base64')); console.log(name) }
const js = expr => cdp('Runtime.evaluate', { expression: expr, awaitPromise: true })
await go('')
await js(`localStorage.setItem('hz-theme','${theme}'); localStorage.setItem('hz-lang','${lang}')`)
await go('', 1200); await shot('login')
await js(`fetch('/api/v1/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({user:${JSON.stringify(user)},password:${JSON.stringify(pass)}})}).then(r=>r.status)`)
for (const [h, n] of [['#/', 'overview'], ['#/storage', 'storage'], ['#/shares', 'shares'], ['#/users', 'users'], ['#/protection', 'protection'], ['#/services', 'services'], ['#/monitoring', 'monitoring'], ['#/activity', 'activity'], ['#/settings', 'settings']]) { await go(h, 1800); await shot(n) }
await go('#/storage', 1800)
await js(`[...document.querySelectorAll('button')].find(b=>/New pool|Yeni havuz/.test(b.textContent))?.click()`); await sleep(1500); await shot('pool-wizard')
await go('#/shares', 1800)
await js(`[...document.querySelectorAll('button')].filter(b=>/^(Snapshots|Anlık görüntüler)$/.test(b.textContent.trim())).pop()?.click()`); await sleep(1800); await shot('snapshots')
ws.close(); chrome.kill()
