<script lang="ts">
  import { api, list, bytes, when, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from '../components/Dialog.svelte'

  let tasks = $state<any[]>([]), shares = $state<any[]>([]), cloud = $state<any>({ accounts: [], types: {} }), sshKey = $state('')
  let error = $state(''), msg = $state(''), busy = $state(false)
  let editing = $state<any>(null), account = $state<any>(null), log = $state<any>(null), backups = $state<any>(null), trust = $state<any>(null)

  async function load() {
    try {
      const [ts, s, c] = await Promise.all([api('GET', '/tasks'), api('GET', '/shares'), api('GET', '/cloud')])
      tasks = list(ts); shares = list(s); cloud = { accounts: list(c.accounts), types: c.types || {} }; error = ''
    } catch (e) { error = errorText(e) }
  }
  load()
  // Running tasks report their progress: refresh while any runs.
  $effect(() => {
    if (!tasks.some(x => x.running)) return
    const id = setInterval(load, 3000)
    return () => clearInterval(id)
  })

  async function act(f: () => Promise<any>, ok = '') {
    error = ''; msg = ''; busy = true
    try { await f(); msg = ok; await load() } catch (e) { error = errorText(e) } finally { busy = false }
  }

  const kinds: Record<string, string> = { replicate: 'Replication', backup: 'Backup', sync: 'Cloud sync' }
  const everyName: Record<string, string> = { manual: 'By hand only', hourly: 'Every hour', daily: 'Every day', weekly: 'Every week' }
  const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
  function schedText(s: any): string {
    if (!s || s.every === 'manual') return t('By hand only')
    const hm = String(s.hour).padStart(2, '0') + ':' + String(s.minute).padStart(2, '0')
    if (s.every === 'hourly') return t('Every hour at minute {m}', { m: s.minute })
    if (s.every === 'daily') return t('Every day at {time}', { time: hm })
    return t('Every {day} at {time}', { day: t(days[s.weekday || 0]), time: hm })
  }
  function target(x: any): string {
    if (x.replicate) return (x.replicate.remote.host ? (x.replicate.remote.user || 'root') + '@' + x.replicate.remote.host + ':' : '') + x.replicate.target
    if (x.backup) return x.backup.repository
    if (x.sync) return (x.sync.direction === 'pull' ? '← ' : '→ ') + x.sync.remote + ':' + x.sync.path
    return ''
  }

  // --- task editor
  function newTask(kind: string) {
    const base = { id: '', name: '', kind, share: shares[0]?.name || '', enabled: true, schedule: { every: 'daily', hour: 2, minute: 0, weekday: 0 } }
    if (kind === 'replicate') editing = { ...base, replicate: { remote: { host: '', port: 22, user: 'root' }, target: '', keepRemote: 30 } }
    if (kind === 'backup') editing = { ...base, backup: { repository: '', password: '', env: {}, keep: { daily: 7, weekly: 4, monthly: 12 }, exclude: [] }, envText: '', excludeText: '' }
    if (kind === 'sync') editing = { ...base, sync: { remote: cloud.accounts[0]?.name || '', path: '', direction: 'push', mode: 'copy', bandwidthKB: 0 } }
    testMsg = ''
  }
  function edit(x: any) {
    const e = structuredClone($state.snapshot(x))
    delete e.runs; delete e.running; delete e.trusted; delete e.secretsSet
    if (e.backup) { e.envText = Object.entries(e.backup.env || {}).map(([k, v]) => k + '=' + v).join('\n'); e.excludeText = list(e.backup.exclude).join('\n'); e.passwordSet = (x.secretsSet || []).includes('password') }
    editing = e; testMsg = ''
  }
  const num = (v: any) => Number(v) || 0
  async function saveTask() {
    const e = $state.snapshot(editing) as any
    const out: any = { id: e.id, name: e.name, kind: e.kind, share: e.share, enabled: e.enabled, created: e.created,
      schedule: { every: e.schedule.every, hour: num(e.schedule.hour), minute: num(e.schedule.minute), weekday: num(e.schedule.weekday) } }
    if (e.replicate) out.replicate = { ...e.replicate, keepRemote: num(e.replicate.keepRemote), remote: { ...e.replicate.remote, port: num(e.replicate.remote.port) } }
    if (e.backup) {
      const env: Record<string, string> = {}
      for (const line of String(e.envText || '').split('\n')) { const i = line.indexOf('='); if (i > 0) env[line.slice(0, i).trim()] = line.slice(i + 1).trim() }
      const k = e.backup.keep
      out.backup = { ...e.backup, env, exclude: String(e.excludeText || '').split('\n').map((s: string) => s.trim()).filter(Boolean),
        keep: { last: num(k.last), hourly: num(k.hourly), daily: num(k.daily), weekly: num(k.weekly), monthly: num(k.monthly), yearly: num(k.yearly) } }
    }
    if (e.sync) out.sync = { ...e.sync, bandwidthKB: num(e.sync.bandwidthKB) }
    error = ''; busy = true
    try {
      const r = await api('PUT', '/tasks', out)
      editing = null
      if (r && r.id && r.status) await follow(Promise.resolve(r), load); else await load()
    } catch (err) { error = errorText(err) } finally { busy = false }
  }
  let testMsg = $state('')
  async function testRepl() {
    testMsg = ''
    try { const r = await api('POST', '/tasks/test-replication', { share: editing.share, replicate: { ...editing.replicate, remote: { ...editing.replicate.remote, port: num(editing.replicate.remote.port) } } }); testMsg = r.message }
    catch (e) { testMsg = errorText(e) }
  }

  // --- SSH trust for replication and SFTP backup targets
  async function openTrust(remote: any) {
    trust = { remote: { host: remote.host, port: num(remote.port) || 22, user: remote.user || 'root' }, loading: true }
    try {
      const [k, s] = await Promise.all([api('GET', '/ssh'), api('POST', '/ssh/scan', trust.remote)])
      sshKey = k.publicKey
      trust = { ...trust, loading: false, ...s }
    } catch (e) { trust = { ...trust, loading: false, error: errorText(e) } }
  }
  async function doTrust() {
    try { await api('POST', '/ssh/trust', { ...trust.remote, keys: trust.keys }); trust = null; msg = t('The server is trusted now.'); await load() }
    catch (e) { trust = { ...trust, error: errorText(e) } }
  }

  // --- runs and backups
  async function openLog(x: any, r: any) {
    try { log = { task: x, run: await api('GET', `/tasks/${x.id}/runs/${encodeURIComponent(r.start)}`) } } catch (e) { error = errorText(e) }
  }
  async function openBackups(x: any) {
    backups = { task: x, loading: true }
    try { backups = { task: x, list: list(await api('GET', `/tasks/${x.id}/backups`)) } } catch (e) { backups = { task: x, error: errorText(e) } }
  }
  async function restore(id: string) {
    try { const r = await api('POST', `/tasks/${backups.task.id}/backups/${id}/restore`); backups = { ...backups, restored: r.target } }
    catch (e) { backups = { ...backups, error: errorText(e) } }
  }

  // --- cloud accounts
  function newAccount() { account = { isNew: true, name: '', type: 's3', settings: {}, secretsSet: [] } }
  function editAccount(a: any) { account = structuredClone($state.snapshot(a)) }
  async function saveAccount() {
    const a = $state.snapshot(account) as any
    const opts = cloud.types[a.type]?.options || []
    const settings: Record<string, string> = {}
    for (const o of opts) if (a.settings[o] !== undefined && a.settings[o] !== '') settings[o] = String(a.settings[o])
    error = ''; busy = true
    try { await api('PUT', '/cloud', { name: a.name, type: a.type, settings }); account = null; msg = t('Saved and checked: the account works.'); await load() }
    catch (e) { error = errorText(e) } finally { busy = false }
  }
</script>

<div class="page">
  <div class="page-head"><h1>{t('Data protection')}</h1><span class="spacer"></span>
    <button disabled={!shares.length} onclick={() => newTask('replicate')}>{t('New replication')}</button>
    <button disabled={!shares.length} onclick={() => newTask('backup')}>{t('New backup')}</button>
    <button class="primary" disabled={!shares.length} onclick={() => newTask('sync')}>{t('New cloud sync')}</button></div>
  {#if error}<div class="notice bad">{error}</div>{/if}
  {#if msg}<div class="notice ok">{msg}</div>{/if}
  {#if !shares.length}<div class="notice info">{t('Create a share first; tasks copy a share somewhere else.')} <a href="#/shares">{t('Shares')}</a></div>{/if}

  <section class="panel">
    <h2>{t('Tasks')}</h2>
    <p class="muted small">{t('Replication copies a share’s snapshots to another pool or server (ZFS or Btrfs). A backup keeps encrypted, deduplicated history with restic. A cloud sync copies files to or from a cloud account with rclone.')}</p>
    {#each tasks as x}
      {@const last = list<any>(x.runs)[0]}
      <article class="task">
        <div class="row">
          <h3>{x.name || x.id}</h3><span class="badge b-muted">{t(kinds[x.kind])}</span>
          {#if !x.enabled}<span class="badge b-muted">{t('Paused')}</span>{/if}
          {#if x.running}<span class="badge b-info">{t('Running')}</span>
          {:else if last}<span class="badge {last.ok ? 'b-ok' : 'b-bad'}">{last.ok ? t('Last run worked') : t('Last run failed')}</span>{/if}
          <span class="spacer"></span>
          {#if x.running}<button onclick={() => act(() => api('POST', `/tasks/${x.id}/stop`))}>{t('Stop')}</button>
          {:else}<button class="primary" disabled={busy} onclick={() => act(() => api('POST', `/tasks/${x.id}/run`), t('Started.'))}>{t('Run now')}</button>{/if}
          {#if x.kind === 'backup'}<button onclick={() => openBackups(x)}>{t('Restore…')}</button>{/if}
          <button onclick={() => edit(x)}>{t('Edit')}</button>
          <button class="danger" disabled={x.running} onclick={() => confirm(t('Delete task {name}? What it already copied stays where it is.', { name: x.name || x.id })) && act(() => api('DELETE', '/tasks/' + x.id))}>{t('Delete')}</button>
        </div>
        <div class="row muted small">
          <span>{t('share {name}', { name: x.share })}</span><span>·</span><span class="mono">{target(x)}</span><span>·</span><span>{schedText(x.schedule)}</span>
          {#if x.replicate?.remote?.host && !x.trusted}<button class="link" onclick={() => openTrust(x.replicate.remote)}>⚠ {t('Trust the server first')}</button>{/if}
        </div>
        {#if last && !last.ok && last.error}<div class="notice warn">{last.error}</div>{/if}
        {#if list(x.runs).length}
          <details><summary>{t('Recent runs')}</summary>
            <table><tbody>{#each list<any>(x.runs) as r}
              <tr><td class="nowrap">{when(r.start)}</td><td><span class="badge {r.running ? 'b-info' : r.ok ? 'b-ok' : 'b-bad'}">{r.running ? t('Running') : r.ok ? t('Worked') : t('Failed')}</span>{#if r.manual} <span class="muted small">{t('by hand')}</span>{/if}</td>
                <td>{r.summary || r.error || ''}{#if r.bytes} <span class="muted">({bytes(r.bytes)})</span>{/if}</td>
                <td><button class="link" onclick={() => openLog(x, r)}>{t('Log')}</button></td></tr>
            {/each}</tbody></table>
          </details>
        {/if}
      </article>
    {:else}<p class="muted">{t('No tasks yet. A snapshot on the same disks does not protect against losing the server: copy important shares somewhere else as well.')}</p>{/each}
  </section>

  <section class="panel">
    <div class="row"><h2>{t('Cloud accounts')}</h2><span class="spacer"></span><button onclick={newAccount}>{t('Add account')}</button></div>
    <table><tbody>
      {#each cloud.accounts as a}
        <tr><td><strong>{a.name}</strong></td><td>{cloud.types[a.type]?.label || a.type}</td>
          <td class="actions"><button onclick={() => act(() => api('POST', `/cloud/${a.name}/test`), t('The account works.'))}>{t('Test')}</button>
            <button onclick={() => editAccount(a)}>{t('Edit')}</button>
            <button class="danger" onclick={() => confirm(t('Delete account {name}?', { name: a.name })) && act(() => api('DELETE', '/cloud/' + a.name))}>{t('Delete')}</button></td></tr>
      {:else}<tr><td class="muted">{t('No cloud accounts. Add one to sync shares with S3, Backblaze B2, Google Drive, OneDrive, Dropbox, Azure, Swift, WebDAV or SFTP.')}</td></tr>{/each}
    </tbody></table>
  </section>
</div>

{#if editing}
  <Dialog title={editing.id ? t('Edit task') : t('New {kind} task', { kind: t(kinds[editing.kind]).toLowerCase() })} onclose={() => (editing = null)} wide>
    <div class="grid2">
      <label>{t('Name')}<input bind:value={editing.name} placeholder={t('e.g. Photos to the backup server')} /></label>
      <label>{t('Share')}<select bind:value={editing.share} disabled={!!editing.id}>{#each shares as s}<option value={s.name}>{s.name}</option>{/each}</select></label>
    </div>

    {#if editing.replicate}
      <h3>{t('Where to')}</h3>
      <div class="grid3">
        <label>{t('Server')}<input bind:value={editing.replicate.remote.host} placeholder={t('empty = this server')} /></label>
        <label>{t('SSH user')}<input bind:value={editing.replicate.remote.user} disabled={!editing.replicate.remote.host} /></label>
        <label>{t('SSH port')}<input type="number" bind:value={editing.replicate.remote.port} disabled={!editing.replicate.remote.host} /></label>
      </div>
      <label>{t('Target')}<input class="mono" bind:value={editing.replicate.target} placeholder="backup/photos  ·  /mnt/backup/photos" />
        <span class="muted small">{t('ZFS: a dataset name on the target pool. Btrfs: a folder on a Btrfs file system. It must not exist yet, or hold an earlier copy of this share.')}</span></label>
      <label>{t('Snapshots to keep at the target')}<input type="number" min="1" bind:value={editing.replicate.keepRemote} /></label>
      {#if editing.replicate.remote.host}
        <div class="row"><button onclick={() => openTrust(editing.replicate.remote)}>{t('Trust this server…')}</button><button onclick={testRepl}>{t('Test the connection')}</button></div>
      {:else}<div class="row"><button onclick={testRepl}>{t('Check the target')}</button></div>{/if}
      {#if testMsg}<div class="notice info">{testMsg}</div>{/if}
    {/if}

    {#if editing.backup}
      <h3>{t('Repository')}</h3>
      <label>{t('Where backups go')}<input class="mono" bind:value={editing.backup.repository} placeholder="/mnt/usb/backup · sftp:user@host:/backup · s3:s3.amazonaws.com/bucket · b2:bucket:path · rest:https://…" />
        <span class="muted small">{t('A restic repository. It is created when it does not exist yet.')}</span></label>
      <label>{t('Encryption password')}<input type="password" bind:value={editing.backup.password} autocomplete="new-password" placeholder={editing.passwordSet ? t('saved; leave empty to keep it') : ''} />
        <span class="muted small">{t('Without it the backups cannot be read, by anyone. Keep a copy somewhere other than this server.')}</span></label>
      <label>{t('Access keys (one NAME=value per line)')}<textarea class="mono" rows="3" bind:value={editing.envText} placeholder="AWS_ACCESS_KEY_ID=…&#10;AWS_SECRET_ACCESS_KEY=…"></textarea></label>
      <h3>{t('History to keep')}</h3>
      <div class="grid6">
        <label>{t('Last')}<input type="number" min="0" bind:value={editing.backup.keep.last} /></label>
        <label>{t('Hourly')}<input type="number" min="0" bind:value={editing.backup.keep.hourly} /></label>
        <label>{t('Daily')}<input type="number" min="0" bind:value={editing.backup.keep.daily} /></label>
        <label>{t('Weekly')}<input type="number" min="0" bind:value={editing.backup.keep.weekly} /></label>
        <label>{t('Monthly')}<input type="number" min="0" bind:value={editing.backup.keep.monthly} /></label>
        <label>{t('Yearly')}<input type="number" min="0" bind:value={editing.backup.keep.yearly} /></label>
      </div>
      <label>{t('Leave out (one pattern per line)')}<textarea class="mono" rows="2" bind:value={editing.excludeText} placeholder="*.tmp&#10;cache/"></textarea></label>
    {/if}

    {#if editing.sync}
      <h3>{t('Cloud')}</h3>
      {#if !cloud.accounts.length}<div class="notice warn">{t('Add a cloud account first (below the task list).')}</div>{/if}
      <div class="grid2">
        <label>{t('Account')}<select bind:value={editing.sync.remote}>{#each cloud.accounts as a}<option value={a.name}>{a.name}</option>{/each}</select></label>
        <label>{t('Bucket / folder')}<input class="mono" bind:value={editing.sync.path} placeholder="my-bucket/photos" /></label>
        <label>{t('Direction')}<select bind:value={editing.sync.direction}><option value="push">{t('From the share to the cloud')}</option><option value="pull">{t('From the cloud to the share')}</option></select></label>
        <label>{t('How')}<select bind:value={editing.sync.mode}><option value="copy">{t('Copy: add and update, never delete')}</option><option value="mirror">{t('Mirror: also delete what is gone at the source')}</option></select></label>
        <label>{t('Bandwidth limit (KB/s, 0 = none)')}<input type="number" min="0" bind:value={editing.sync.bandwidthKB} /></label>
      </div>
      {#if editing.sync.mode === 'mirror'}<div class="notice warn">{t('Mirror deletes files at the destination that are not at the source. A mistake at the source is copied too; keep a backup as well.')}</div>{/if}
    {/if}

    <h3>{t('When')}</h3>
    <div class="grid4">
      <label>{t('Runs')}<select bind:value={editing.schedule.every}>{#each Object.entries(everyName) as [k, v]}<option value={k}>{t(v)}</option>{/each}</select></label>
      {#if editing.schedule.every === 'weekly'}<label>{t('Day')}<select bind:value={editing.schedule.weekday}>{#each days as d, i}<option value={i}>{t(d)}</option>{/each}</select></label>{/if}
      {#if editing.schedule.every === 'daily' || editing.schedule.every === 'weekly'}<label>{t('Hour')}<input type="number" min="0" max="23" bind:value={editing.schedule.hour} /></label>{/if}
      {#if editing.schedule.every !== 'manual'}<label>{t('Minute')}<input type="number" min="0" max="59" bind:value={editing.schedule.minute} /></label>{/if}
    </div>
    <label class="check"><input type="checkbox" bind:checked={editing.enabled} /> {t('Run on schedule')}</label>
    <div class="row end"><button onclick={() => (editing = null)}>{t('Cancel')}</button><button class="primary" disabled={busy} onclick={saveTask}>{t('Save')}</button></div>
  </Dialog>
{/if}

{#if trust}
  <Dialog title={t('Trust {host}', { host: trust.remote.host })} onclose={() => (trust = null)} wide>
    {#if trust.loading}<p class="muted">…</p>{:else}
      {#if trust.error}<div class="notice bad">{trust.error}</div>{/if}
      <p>{t('1. Add this server’s key to the target server’s ~/.ssh/authorized_keys for user {user}:', { user: trust.remote.user })}</p>
      <pre class="mono detail">{sshKey}</pre>
      {#if trust.fingerprints}
        <p>{t('2. Check that these fingerprints are the target server’s own. On it, run: ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub')}</p>
        <pre class="mono detail">{list(trust.fingerprints).join('\n')}</pre>
        {#if trust.trusted}<div class="notice ok">{t('This server is trusted already.')}</div>{/if}
        <div class="row end"><button onclick={() => (trust = null)}>{t('Cancel')}</button><button class="primary" onclick={doTrust}>{t('The fingerprints match: trust it')}</button></div>
      {/if}
    {/if}
  </Dialog>
{/if}

{#if log}
  <Dialog title={t('Run of {when}', { when: when(log.run.start) })} onclose={() => (log = null)} wide>
    {#if log.run.error}<div class="notice bad">{log.run.error}</div>{/if}
    {#if log.run.summary}<p>{log.run.summary}</p>{/if}
    <pre class="mono detail">{log.run.log || t('No output.')}</pre>
  </Dialog>
{/if}

{#if backups}
  <Dialog title={t('Backups of {share}', { share: backups.task.share })} onclose={() => (backups = null)} wide>
    {#if backups.error}<div class="notice bad">{backups.error}</div>{/if}
    {#if backups.restored}<div class="notice ok">{t('Restoring into {path}. Nothing in the share is overwritten; move the files you need from there.', { path: backups.restored })}</div>{/if}
    {#if backups.loading}<p class="muted">…</p>
    {:else if backups.list}
      <table><tbody>
        {#each backups.list as b}<tr><td class="nowrap">{when(b.time)}</td><td class="mono">{b.short_id}</td><td class="actions"><button onclick={() => restore(b.id)}>{t('Restore')}</button></td></tr>
        {:else}<tr><td class="muted">{t('No backups yet.')}</td></tr>{/each}
      </tbody></table>
    {/if}
  </Dialog>
{/if}

{#if account}
  <Dialog title={account.isNew ? t('Add cloud account') : t('Cloud account {name}', { name: account.name })} onclose={() => (account = null)}>
    <label>{t('Name')}<input bind:value={account.name} disabled={!account.isNew} placeholder="b2-home" /></label>
    <label>{t('Type')}<select bind:value={account.type} disabled={!account.isNew}>{#each Object.entries(cloud.types) as [k, v]}<option value={k}>{(v as any).label}</option>{/each}</select></label>
    {#each list<string>(cloud.types[account.type]?.options) as o}
      {@const secret = list<string>(cloud.types[account.type]?.secret).includes(o)}
      {#if o === 'skip_tls_verify'}
        <label class="check"><input type="checkbox" checked={account.settings[o] === 'true'} onchange={(e) => (account.settings[o] = (e.target as HTMLInputElement).checked ? 'true' : '')} />
          {t('Accept a self-signed certificate (e.g. another Haznedar)')}</label>
      {:else}
      <label>{o}<input type={secret ? 'password' : 'text'} bind:value={account.settings[o]} autocomplete="off"
        placeholder={secret && list(account.secretsSet).includes(o) ? t('saved; leave empty to keep it') : ''} /></label>
      {/if}
    {/each}
    {#if ['drive', 'onedrive', 'dropbox'].includes(account.type)}
      <div class="notice info">{t('This service signs in through a browser. On a computer with a browser run: rclone authorize "{type}", then paste the token it prints here.', { type: account.type })}</div>
    {/if}
    <div class="row end"><button onclick={() => (account = null)}>{t('Cancel')}</button><button class="primary" disabled={busy || !account.name} onclick={saveAccount}>{t('Save and test')}</button></div>
  </Dialog>
{/if}

<style>
  .task { border-top: 1px solid var(--line); padding: 12px 0; } .task:first-of-type { border-top: 0; }
  .task h3 { margin: 0; font-size: 15px; }
  .small { font-size: 12px; } .nowrap { white-space: nowrap; } .actions { white-space: nowrap; text-align: right; }
  .end { justify-content: flex-end; margin-top: 14px; }
  .detail { white-space: pre-wrap; word-break: break-all; background: var(--panel-2); padding: 10px; max-height: 380px; overflow: auto; }
  .grid2, .grid3, .grid4, .grid6 { display: grid; gap: 0 12px; }
  .grid2 { grid-template-columns: 1fr 1fr; } .grid3 { grid-template-columns: 2fr 1fr 1fr; } .grid4 { grid-template-columns: repeat(4, 1fr); } .grid6 { grid-template-columns: repeat(6, 1fr); }
  h3 { font-size: 14px; margin: 16px 0 6px; }
  textarea { width: 100%; }
  @media (max-width: 700px) { .grid2, .grid3, .grid4, .grid6 { grid-template-columns: 1fr 1fr; } }
</style>
