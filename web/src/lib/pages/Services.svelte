<script lang="ts">
  import { api, list, bytes, errorText, serverHost } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from '../components/Dialog.svelte'

  let svcs = $state<any[]>([]), shares = $state<any[]>([]), users = $state<any[]>([]), pools = $state<any[]>([]), vols = $state<any[]>([])
  let error = $state(''), editing = $state<any>(null), creating = $state<any>(null), removing = $state<any>(null)

  async function load() {
    try {
      const [s, sh, u, p, v] = await Promise.all([api('GET', '/services'), api('GET', '/shares'), api('GET', '/users'), api('GET', '/pools'), api('GET', '/iscsi')])
      svcs = list(s); shares = list(sh); users = list(u.users); pools = list(p); vols = list(v); error = ''
    } catch (e) { error = errorText(e) }
  }
  load()

  const about: Record<string, string> = {
    discovery: 'Makes this server appear by itself in Windows Network, the macOS Finder sidebar and Linux file managers.',
    ups: 'Watches a UPS (through USB or another server) and shuts this server down cleanly before the battery runs out.',
    dlna: 'Lets TVs, game consoles and media players browse and play the videos, music and pictures of chosen shares.',
    ftp: 'File transfer for old devices and scanners. Plain FTP sends passwords readably; prefer FTPS or SFTP.',
    sftp: 'Secure file transfer over SSH for chosen users. They see only the shares and cannot run commands.',
    webdav: 'Opens chosen shares over HTTPS, for phones, Windows "map network drive" and many apps. Uses the shares’ permissions.',
    s3: 'An S3-compatible endpoint (Versity Gateway): the folders of one share become buckets, for backup software and apps that speak S3.',
    directory: 'Join an Active Directory domain or an LDAP directory, so its users and groups can use the shares.',
  }
  const host = serverHost

  function open(s: any) {
    const st = structuredClone($state.snapshot(s.settings)) || {}
    if (s.id === 'dlna') { st.shares = list(st.shares); st.name = st.name || '' }
    if (['ftp', 'sftp'].includes(s.id)) st.users = list(st.users)
    if (s.id === 'webdav') st.shares = list(st.shares)
    editing = { svc: s, settings: st, enabled: s.enabled || true }
  }
  async function save(enabled: boolean) {
    const e = editing; editing = null
    const st = { ...$state.snapshot(e.settings) } as any
    for (const k of ['port', 'passiveFrom', 'passiveTo', 'shutdownPercent']) if (st[k] !== undefined) st[k] = Number(st[k]) || 0
    try { await follow(api('PUT', '/services/' + e.svc.id, { enabled, settings: st }), load) } catch (err) { error = errorText(err) }
  }
  function toggle(arr: string[], v: string): string[] { return arr.includes(v) ? arr.filter(x => x !== v) : [...arr, v] }
  function dlnaHas(n: string) { return editing.settings.shares.some((x: any) => x.share === n) }
  function dlnaToggle(n: string) {
    editing.settings.shares = dlnaHas(n) ? editing.settings.shares.filter((x: any) => x.share !== n) : [...editing.settings.shares, { share: n, kind: '' }]
  }
  function statusLine(s: any): string {
    const st = s.status
    if (!st || typeof st !== 'object') return ''
    if (st.error) return st.error
    return Object.entries(st).filter(([, v]) => v !== '' && v !== null && typeof v !== 'object').map(([k, v]) => `${k}: ${v}`).join(' · ')
  }

  // iSCSI
  function newVolume() { creating = { name: '', pool: pools[0]?.name || '', sizeGB: 100, thin: true, initiatorsText: '', chapUser: '', chapPassword: '' } }
  async function createVolume() {
    const c = creating; creating = null
    const v = { name: c.name, pool: c.pool, size: Math.round(Number(c.sizeGB) * 1e9), thin: c.thin,
      initiators: String(c.initiatorsText).split(/[\s,]+/).filter(Boolean), chapUser: c.chapUser, chapPassword: c.chapPassword }
    try { await follow(api('POST', '/iscsi', v), load) } catch (e) { error = errorText(e) }
  }
  async function deleteVolume() {
    const r = removing; removing = null
    const q = r.deleteData ? `?deleteData=1&confirm=${encodeURIComponent(r.confirm)}` : ''
    try { await follow(api('DELETE', '/iscsi/' + r.v.name + q), load) } catch (e) { error = errorText(e) }
  }
  const iscsiOK = $derived(svcs.length > 0)
</script>

<div class="page">
  <div class="page-head"><h1>{t('Services')}</h1></div>
  {#if error}<div class="notice bad">{error}</div>{/if}

  <section class="panel">
    <h2>{t('Network services')}</h2>
    <div class="cards">
      {#each svcs as s}
        <article class="card">
          <div class="row"><h3>{t(s.title.charAt(0).toUpperCase() + s.title.slice(1))}</h3><span class="spacer"></span>
            {#if !s.available}<span class="badge b-muted">{t('Not available')}</span>
            {:else if s.enabled}<span class="badge b-ok">{t('On')}</span>{:else}<span class="badge b-muted">{t('Off')}</span>{/if}</div>
          <p class="muted small">{t(about[s.id] || '')}</p>
          {#if !s.available}<p class="muted small">{s.reason}</p>{/if}
          {#if s.enabled && statusLine(s)}<p class="small mono">{statusLine(s)}</p>{/if}
          {#if s.enabled && s.id === 'webdav'}<p class="small mono">https://{host}:{s.settings.port || 8422}/</p>{/if}
          {#if s.enabled && s.id === 's3'}<p class="small mono">https://{host}:{s.settings.port || 9000} · {s.settings.accessKey}</p>{/if}
          <div class="row end">
            {#if s.enabled}<button class="danger" onclick={() => confirm(t('Turn off {name}? Its configuration is removed; files in the shares stay.', { name: s.title })) && follow(api('PUT', '/services/' + s.id, { enabled: false }), load).catch(e => (error = errorText(e)))}>{t('Turn off')}</button>{/if}
            <button class={s.enabled ? '' : 'primary'} disabled={!s.available} onclick={() => open(s)}>{s.enabled ? t('Settings') : t('Turn on…')}</button>
          </div>
        </article>
      {/each}
    </div>
  </section>

  <section class="panel">
    <div class="row"><h2>{t('iSCSI volumes')}</h2><span class="spacer"></span><button class="primary" disabled={!pools.length || !iscsiOK} onclick={newVolume}>{t('New volume')}</button></div>
    <p class="muted small">{t('A volume is a virtual disk that another computer (a hypervisor, a Windows or Linux server) connects to over iSCSI and formats itself. Only one computer may use a volume at a time unless it runs a cluster file system.')}</p>
    <table>
      {#if vols.length}<thead><tr><th>{t('Name')}</th><th>{t('Size')}</th><th>{t('Address (IQN)')}</th><th>{t('Who may connect')}</th><th>{t('Connected')}</th><th></th></tr></thead>{/if}
      <tbody>
        {#each vols as v}
          <tr><td><strong>{v.name}</strong><div class="muted small">{t('pool {name}', { name: v.pool })}{v.thin ? ' · ' + t('thin') : ''}</div></td><td>{bytes(v.size)}</td>
            <td class="mono small">{v.iqn}<div class="muted">{host}:3260</div></td>
            <td class="small">{list(v.initiators).join(', ') || (v.chapUser ? 'CHAP: ' + v.chapUser : '')}</td>
            <td class="small">{list<any>(v.sessions).map(x => x.initiator).join(', ') || '—'}</td>
            <td class="actions"><button class="danger" onclick={() => (removing = { v, deleteData: false, confirm: '' })}>{t('Delete…')}</button></td></tr>
        {:else}<tr><td class="muted">{t('No volumes.')}</td></tr>{/each}
      </tbody>
    </table>
  </section>
</div>

{#if editing}
  {@const s = editing.settings}
  <Dialog title={t(editing.svc.title.charAt(0).toUpperCase() + editing.svc.title.slice(1))} onclose={() => (editing = null)} wide>
    <p class="muted small">{t(about[editing.svc.id] || '')}</p>
    {#if editing.svc.id === 'discovery'}
      <label class="check"><input type="checkbox" bind:checked={s.wsd} /> {t('Windows (WS-Discovery)')}</label>
      <label class="check"><input type="checkbox" bind:checked={s.mdns} /> {t('macOS and Linux (mDNS / Bonjour), also Time Machine shares')}</label>
    {:else if editing.svc.id === 'ups'}
      <label>{t('The UPS is connected')}<select bind:value={s.mode}><option value="local">{t('to this server (USB or serial)')}</option><option value="client">{t('to another server running NUT')}</option></select></label>
      {#if s.mode === 'client'}
        <div class="grid2">
          <label>{t('Server')}<input bind:value={s.server} /></label><label>{t('UPS name there')}<input bind:value={s.serverUps} placeholder="ups" /></label>
          <label>{t('User')}<input bind:value={s.serverUser} /></label>
          <label>{t('Password')}<input type="password" bind:value={s.serverPass} placeholder={s.serverPassSet ? t('saved; leave empty to keep it') : ''} /></label>
        </div>
      {:else}
        <div class="grid2">
          <label>{t('Driver')}<input bind:value={s.driver} placeholder="usbhid-ups" /></label><label>{t('Port')}<input bind:value={s.port} placeholder="auto" /></label>
        </div>
        <label class="check"><input type="checkbox" bind:checked={s.serve} /> {t('Let other servers on the network watch this UPS too')}</label>
        {#if s.serve}<label>{t('Password for the other servers')}<input type="password" bind:value={s.clientPassword} placeholder={s.clientPasswordSet ? t('saved; leave empty to keep it') : ''} /></label>{/if}
      {/if}
      <label>{t('Shut down at battery charge (%; 0 = when the UPS says the battery is low)')}<input type="number" min="0" max="90" bind:value={s.shutdownPercent} /></label>
    {:else if editing.svc.id === 'dlna'}
      <label>{t('Name shown on TVs')}<input bind:value={s.name} placeholder={t('the server’s name')} /></label>
      <p>{t('Shares to show')}</p>
      {#each shares as sh}
        <div class="row"><label class="check"><input type="checkbox" checked={dlnaHas(sh.name)} onchange={() => dlnaToggle(sh.name)} /> {sh.name}</label>
          {#if dlnaHas(sh.name)}{@const d = s.shares.find((x: any) => x.share === sh.name)}
            <select aria-label={t('What to show from {name}', { name: sh.name })} bind:value={d.kind}><option value="">{t('Everything')}</option><option value="video">{t('Videos')}</option><option value="audio">{t('Music')}</option><option value="pictures">{t('Pictures')}</option></select>{/if}</div>
      {/each}
      <div class="notice info">{t('Everyone on the network can see these shares through DLNA, without a password.')}</div>
    {:else if editing.svc.id === 'ftp' || editing.svc.id === 'sftp'}
      <p>{t('Who may sign in')}</p>
      <div class="chips">{#each users as u}<label class="check"><input type="checkbox" checked={s.users.includes(u.name)} onchange={() => (s.users = toggle(s.users, u.name))} /> {u.name}</label>{/each}</div>
      {#if editing.svc.id === 'ftp'}
        <label>{t('Encryption')}<select bind:value={s.tls}><option value="required">{t('FTPS required')}</option><option value="optional">{t('FTPS optional')}</option><option value="off">{t('Off (passwords travel readably)')}</option></select></label>
        <div class="grid2"><label>{t('Passive ports from')}<input type="number" bind:value={s.passiveFrom} /></label><label>{t('to')}<input type="number" bind:value={s.passiveTo} /></label></div>
      {:else}
        <div class="notice info">{t('These users can use SFTP only: SSH sign-in for commands is closed for them. Other users of the server are not affected.')}</div>
      {/if}
    {:else if editing.svc.id === 'webdav'}
      <p>{t('Shares to open')}</p>
      <div class="chips">{#each shares as sh}<label class="check"><input type="checkbox" checked={s.shares.includes(sh.name)} onchange={() => (s.shares = toggle(s.shares, sh.name))} /> {sh.name}</label>{/each}</div>
      <label>{t('Port')}<input type="number" bind:value={s.port} placeholder="8422" /></label>
    {:else if editing.svc.id === 's3'}
      <label>{t('Share whose folders become buckets')}<select bind:value={s.share}>{#each shares as sh}<option value={sh.name}>{sh.name}</option>{/each}</select></label>
      <div class="grid2">
        <label>{t('Port')}<input type="number" bind:value={s.port} placeholder="9000" /></label>
        <label>{t('Access key')}<input class="mono" bind:value={s.accessKey} placeholder={t('created when empty')} /></label>
      </div>
      <label>{t('Secret key')}<input class="mono" bind:value={s.secretKey} placeholder={t('created when empty')} /></label>
      <div class="notice info">{t('The Versity Gateway (Apache-2.0) is downloaded from its GitHub release and checked against its published checksum.')}</div>
    {:else if editing.svc.id === 'directory'}
      <label>{t('Directory')}<select bind:value={s.kind}><option value="ad">Active Directory</option><option value="ldap">LDAP</option></select></label>
      {#if s.kind === 'ad'}
        <div class="grid2">
          <label>{t('Domain')}<input bind:value={s.domain} placeholder="corp.example.com" /></label>
          <label>{t('Computer name')}<input bind:value={s.computerName} placeholder={t('the server’s name')} /></label>
          <label>{t('Administrator user')}<input bind:value={s.adminUser} placeholder="Administrator" /></label>
          <label>{t('Password')}<input type="password" bind:value={s.adminPass} autocomplete="off" /></label>
        </div>
        <label>{t('Organizational unit (optional)')}<input bind:value={s.ou} placeholder="OU=Servers,DC=corp,DC=example,DC=com" /></label>
        <div class="notice info">{t('The administrator account is used once to join and is not stored. The server’s DNS must resolve the domain.')}</div>
      {:else}
        <label>{t('Server')}<input bind:value={s.uri} placeholder="ldaps://ldap.example.com" /></label>
        <label>{t('Base DN')}<input bind:value={s.baseDn} placeholder="dc=example,dc=com" /></label>
        <div class="grid2"><label>{t('Bind DN (optional)')}<input bind:value={s.bindDn} /></label>
          <label>{t('Bind password')}<input type="password" bind:value={s.bindPassword} placeholder={s.bindPasswordSet ? t('saved; leave empty to keep it') : ''} /></label></div>
        <label class="check"><input type="checkbox" bind:checked={s.startTls} /> StartTLS</label>
      {/if}
    {/if}
    <div class="row end"><button onclick={() => (editing = null)}>{t('Cancel')}</button><button class="primary" onclick={() => save(true)}>{editing.svc.enabled ? t('Apply') : t('Turn on')}</button></div>
  </Dialog>
{/if}

{#if creating}
  <Dialog title={t('New iSCSI volume')} onclose={() => (creating = null)}>
    <div class="grid2">
      <label>{t('Name')}<input bind:value={creating.name} placeholder="vm-store" /></label>
      <label>{t('Pool')}<select bind:value={creating.pool}>{#each pools as p}<option value={p.name}>{p.name} ({p.type})</option>{/each}</select></label>
      <label>{t('Size (GB)')}<input type="number" min="1" bind:value={creating.sizeGB} /></label>
      <label class="check"><input type="checkbox" bind:checked={creating.thin} /> {t('Thin: use space only as it is written')}</label>
    </div>
    <label>{t('Computers allowed to connect (initiator IQNs)')}<textarea class="mono" rows="2" bind:value={creating.initiatorsText} placeholder="iqn.1998-01.com.vmware:esx1"></textarea></label>
    <div class="grid2">
      <label>{t('CHAP user (optional)')}<input bind:value={creating.chapUser} /></label>
      <label>{t('CHAP password (12–16 characters)')}<input type="password" bind:value={creating.chapPassword} autocomplete="new-password" /></label>
    </div>
    {#if creating.thin}<div class="notice warn">{t('A thin volume can be given more space than the pool has. When the pool fills up, writes to the volume fail.')}</div>{/if}
    <div class="row end"><button onclick={() => (creating = null)}>{t('Cancel')}</button><button class="primary" disabled={!creating.name || !creating.pool} onclick={createVolume}>{t('Create')}</button></div>
  </Dialog>
{/if}

{#if removing}
  <Dialog title={t('Delete volume {name}', { name: removing.v.name })} onclose={() => (removing = null)}>
    <label class="check"><input type="radio" name="vd" checked={!removing.deleteData} onchange={() => (removing.deleteData = false)} />
      <span><strong>{t('Stop exporting it, keep the data')}</strong></span></label>
    <label class="check"><input type="radio" name="vd" checked={removing.deleteData} onchange={() => (removing.deleteData = true)} />
      <span><strong>{t('Delete the volume and its data')}</strong></span></label>
    {#if removing.deleteData}<label>{t('Type {name} to confirm', { name: removing.v.name })}<input bind:value={removing.confirm} autocomplete="off" /></label>{/if}
    <div class="row end"><button onclick={() => (removing = null)}>{t('Cancel')}</button>
      <button class="danger solid" disabled={removing.deleteData && removing.confirm !== removing.v.name} onclick={deleteVolume}>{t('Delete')}</button></div>
  </Dialog>
{/if}

<style>
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(290px, 1fr)); gap: 12px; }
  .card { border: 1px solid var(--line); padding: 14px; display: flex; flex-direction: column; }
  .card h3 { margin: 0; font-size: 15px; } .card .end { margin-top: auto; }
  .small { font-size: 12px; } .actions { white-space: nowrap; text-align: right; }
  .end { justify-content: flex-end; margin-top: 14px; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 12px; }
  .chips { display: flex; flex-wrap: wrap; gap: 4px 16px; }
  textarea { width: 100%; }
</style>
