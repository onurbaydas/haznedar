// The online demo (npm run build:demo): the UI talks to this instead of a daemon. GET answers
// were recorded from a real Haznedar and made anonymous (dev/demo/capture.py); changes "work"
// as jobs that finish at once, and nothing is kept: a reload shows the recorded state again.
import recorded from './demo/data.json'

const data = recorded as Record<string, any>
const clone = <T>(v: T): T => (v === undefined ? v : JSON.parse(JSON.stringify(v)))
const sleep = (ms: number) => new Promise(r => setTimeout(r, ms))

// Two empty disks, so the new-pool wizard has something to offer.
const freeDisks = [
  { name: 'sde', path: '/dev/sde', byId: '/dev/disk/by-id/ata-ST8000VN004-3CP101_ZR14A7QK', size: 8001563222016, model: 'ST8000VN004-3CP101',
    serial: 'ZR14A7QK', vendor: 'ATA', transport: 'sata', rotational: true, removable: false, readOnly: false, state: 'free', usage: [], kind: 'hdd',
    health: { available: true, passed: true, status: 'good', temperature: 31, powerOnHours: 112 } },
  { name: 'sdf', path: '/dev/sdf', byId: '/dev/disk/by-id/ata-ST8000VN004-3CP101_ZR14A7QM', size: 8001563222016, model: 'ST8000VN004-3CP101',
    serial: 'ZR14A7QM', vendor: 'ATA', transport: 'sata', rotational: true, removable: false, readOnly: false, state: 'free', usage: [], kind: 'hdd',
    health: { available: true, passed: true, status: 'good', temperature: 32, powerOnHours: 112 } },
]

const note = 'This is the online demo: nothing was changed. On a real system this job makes the change, and undoes all of it if any step fails.'
const jobs = new Map<string, any>()
let n = 0

function job(method: string, path: string): any {
  const id = 'demo-' + (++n)
  const now = new Date().toISOString()
  const title = (method === 'DELETE' ? 'Remove ' : method === 'PUT' ? 'Change ' : 'Run ') + path.replace(/^\//, '').split('/').map(decodeURIComponent).join(' ')
  const steps = [{ title: 'Check the request', detail: method + ' ' + path }, { title: 'Make the change', detail: 'skipped in the demo' }]
  const done = { id, title, status: 'done', steps, user: 'admin', start: now, end: now,
    events: steps.map((s, i) => ({ step: i + 1, total: steps.length, title: s.title, status: 'done' })), result: { ok: true, notes: [note] } }
  jobs.set(id, done)
  return { ...done, status: 'running', events: [], result: undefined, end: undefined }
}

function plan(body: any): any {
  const disks: string[] = body?.disks || []
  const size = disks.length * 8001563222016
  const type = body?.type || 'btrfs'
  const layout = body?.layout || (disks.length > 1 ? 'raid1' : 'single')
  const usable = layout === 'raid1' || layout === 'mirror' ? size / 2 : size
  return {
    request: { ...body, type, layout, name: body?.name || 'tank' },
    usable,
    explain: disks.length > 1 ? 'Two copies of everything: one disk can fail without losing data.' : 'One disk: no copy. Add a second disk later for safety.',
    steps: [
      { title: 'Install the storage tools', detail: 'packages for ' + type },
      { title: 'Check that the kernel supports it', detail: 'modprobe ' + type },
      { title: 'Check the disks once more', detail: 'refuse system disks, mounted disks and pool members; data only with confirmation' },
      { title: 'Erase old signatures on the chosen disks', detail: 'wipefs --all on each disk (only free or confirmed disks reach this step)' },
      { title: 'Create the pool', detail: type + ' ' + layout + ' on ' + disks.join(', ') },
      { title: 'Mount it at /srv/haznedar/' + (body?.name || 'tank'), detail: 'a systemd mount unit, enabled at boot (nofail)' },
      { title: 'Check the pool', detail: 'the pool is online and its mount point is writable' },
    ],
  }
}

export async function demoAPI(method: string, path: string, body?: any): Promise<any> {
  await sleep(120) // a little like a network
  const bare = path.split('?')[0]
  if (method === 'GET') {
    if (bare === '/disks') return [...clone(data['/disks']), ...clone(freeDisks)]
    if (bare.startsWith('/jobs/')) return clone(jobs.get(bare.slice(6))) ?? { id: bare.slice(6), status: 'done', steps: [], events: [], result: { ok: true } }
    if (bare in data) return clone(data[bare])
    if (bare.startsWith('/disks/')) return clone(freeDisks.find(d => bare === '/disks/' + d.name + '/smart')?.health) ?? { available: false, status: 'unknown' }
    if (/^\/shares\/[^/]+\/snapshots$/.test(bare)) return { supported: true, snapshots: [] }
    if (/^\/tasks\/[^/]+\/runs\//.test(bare)) return { log: 'The demo keeps the logs of the recorded runs only.' }
    return null
  }
  switch (bare) {
    case '/auth/login': return { user: 'admin', csrf: 'demo' }
    case '/auth/logout': return { ok: true }
    case '/pools/plan': return plan(body)
    case '/monitor/check': return clone(data['/monitor'])
    case '/monitor/notify/test': return { ok: true }
    case '/auth/totp': throw demoRefusal('Two-step sign-in')
    case '/auth/tokens': throw demoRefusal('API tokens')
    case '/config/import': throw demoRefusal('Importing settings')
    case '/ssh/scan': throw demoRefusal('Connecting to another server')
    case '/tasks/test-replication': return { ok: true, message: 'In the demo every server answers. On a real system Haznedar connects and checks that the destination can receive.' }
  }
  if (/^\/pools\/[^/]+\/disks\/check$/.test(bare)) return { what: 'In the demo every change is allowed; a real system explains here what the change would do, before anything is changed.' }
  if (/^\/pools\/[^/]+\/grow$/.test(bare)) return { grew: false }
  if (/^\/pools\/[^/]+\/mount-degraded$/.test(bare)) return { mounted: true }
  if (/^\/cloud\/[^/]+\/test$/.test(bare)) return { ok: true }
  if (/^\/tasks\/[^/]+\/backups\/[^/]+\/restore$/.test(bare)) return { target: '/srv/haznedar/tank/family/restored-demo' }
  if (method === 'PUT' && bare === '/monitor/notify') return clone(data['/monitor'])
  return job(method, bare)
}

class DemoError extends Error {
  status = 403
  body: any
  constructor(m: string) { super(m); this.body = { error: m } }
}

function demoRefusal(what: string) {
  return new DemoError(what + ' is not part of the online demo. Install Haznedar on a test machine to try it.')
}
