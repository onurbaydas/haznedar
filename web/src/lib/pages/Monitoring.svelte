<script lang="ts">
  import { api, list, when, errorText, serverHostPort } from '../api'
  import { t } from '../i18n.svelte'

  let v = $state<any>(null), error = $state(''), saved = $state(''), busy = $state(false)
  let n = $state<any>(null), m = $state<any>(null), toText = $state(''), password = $state('')

  function take(r: any) {
    v = r
    n = structuredClone(r.notify); m = structuredClone(r.maintenance)
    toText = list(n.email.to).join(', '); password = ''
  }
  async function load() {
    try { take(await api('GET', '/monitor')); error = '' } catch (e) { error = errorText(e) }
  }
  load()

  async function act(f: () => Promise<any>, msg = '') {
    error = ''; saved = ''; busy = true
    try { const r = await f(); if (r && r.notify) take(r); saved = msg } catch (e) { error = errorText(e) } finally { busy = false }
  }
  const checkNow = () => act(() => api('POST', '/monitor/check'), t('Checked.'))
  const saveNotify = () => act(() => api('PUT', '/monitor/notify', {
    ...n, email: { ...n.email, password, to: toText.split(/[\s,;]+/).filter(Boolean), port: Number(n.email.port) || 0 }, remindHours: Number(n.remindHours) || 0,
  }), t('Saved.'))
  const test = () => act(async () => { await api('POST', '/monitor/notify/test') }, t('Test message sent. Check that it arrived.'))
  const saveMaint = () => act(() => api('PUT', '/monitor/maintenance', { ...m, hour: Number(m.hour) }), t('Saved.'))
  const scrub = (pool: string) => act(async () => { await api('POST', '/pools/' + encodeURIComponent(pool) + '/scrub'); await load() }, t('Scrub started. Its progress shows on the Storage page.'))

  function addHook() { n.webhooks = [...n.webhooks, { name: '', url: '', format: 'ntfy', token: '' }] }
  function setPort() { n.email.port = n.email.security === 'tls' ? 465 : n.email.security === 'starttls' ? 587 : 25 }

  const placeholders: Record<string, string> = { ntfy: 'https://ntfy.sh/my-nas-alerts', gotify: 'https://gotify.example.com/message', telegram: 'https://api.telegram.org', matrix: 'https://matrix.example.org', pushover: 'https://api.pushover.net/1/messages.json' }
  const tokenLabel: Record<string, string> = { ntfy: 'Access token', gotify: 'Application token', telegram: 'Bot token', matrix: 'Access token', pushover: 'Application token' }
  const targetLabel: Record<string, string> = { telegram: 'Chat ID', matrix: 'Room ID', pushover: 'User key' }
  const formats: Record<string, string> = { ntfy: 'ntfy', gotify: 'Gotify', telegram: 'Telegram', matrix: 'Matrix', pushover: 'Pushover', slack: 'Slack / Mattermost / Rocket.Chat', discord: 'Discord', json: 'JSON (own receiver)' }
  const kindName: Record<string, string> = { short: 'Short SMART test', long: 'Long SMART test', scrub: 'Scrub' }
  const tasks = $derived(list<any>(v?.tasks))
  const metricsURL = $derived(location.origin + '/metrics')
</script>

<div class="page">
  <div class="page-head"><h1>{t('Monitoring')}</h1><span class="spacer"></span>
    <button onclick={checkNow} disabled={busy}>{t('Check now')}</button></div>
  {#if error}<div class="notice bad">{error}</div>{/if}
  {#if saved}<div class="notice ok">{saved}</div>{/if}

  {#if v}
    <section class="panel">
      <h2>{t('Open problems')}</h2>
      <p class="muted small">{t('Pools are checked every 5 minutes, disk health every 30 minutes; sleeping disks are not woken up.')}
        {#if v.lastCheck && !v.lastCheck.startsWith('0001')}{t('Last check {when}.', { when: when(v.lastCheck) })}{/if}</p>
      {#if v.lastError}<div class="notice warn">{t('The last alert could not be delivered:')} {v.lastError}</div>{/if}
      <table><tbody>
        {#each list<any>(v.open) as o}
          <tr><td style="width:1%"><span class="badge {o.severity === 'critical' ? 'b-bad' : 'b-warn'}">{t(o.severity === 'critical' ? 'Critical' : 'Warning')}</span></td>
            <td><strong>{o.subject}</strong><div>{o.text}</div></td><td class="muted nowrap">{t('since {when}', { when: when(o.since) })}</td></tr>
        {:else}<tr><td class="muted">{t('No problems. Everything that is checked looks healthy.')}</td></tr>{/each}
      </tbody></table>
    </section>

    <section class="panel">
      <h2>{t('Notifications')}</h2>
      <p class="muted">{t('Get a message when a disk starts failing, a pool loses redundancy or fills up — and when it is fixed.')}</p>

      <h3>{t('E-mail')}</h3>
      <label class="check"><input type="checkbox" bind:checked={n.email.enabled} /> {t('Send alerts by e-mail')}</label>
      {#if n.email.enabled}
        <div class="fields">
          <label>{t('Mail server')}<input bind:value={n.email.host} placeholder="smtp.example.com" /></label>
          <label>{t('Security')}<select bind:value={n.email.security} onchange={setPort}>
            <option value="starttls">STARTTLS</option><option value="tls">TLS</option><option value="none">{t('none (local relay only)')}</option></select></label>
          <label>{t('Port')}<input type="number" bind:value={n.email.port} min="1" max="65535" /></label>
          <label>{t('User name')} <span class="muted">{t('(optional)')}</span><input bind:value={n.email.user} autocomplete="off" /></label>
          <label>{t('Password')}<input type="password" bind:value={password} autocomplete="new-password" placeholder={v.passwordSet ? t('saved — leave empty to keep') : ''} /></label>
          <label>{t('From')}<input bind:value={n.email.from} placeholder="NAS <nas@example.com>" /></label>
          <label class="wide">{t('To')} <span class="muted">{t('(several: separate with commas)')}</span><input bind:value={toText} placeholder="me@example.com" /></label>
        </div>
      {/if}

      <h3>{t('Push notifications and chat')}</h3>
      <p class="muted small">{t('ntfy, Gotify, Telegram, Matrix and Pushover send to your phone; Slack, Mattermost, Rocket.Chat and Discord post to a channel through an incoming webhook address.')}</p>
      {#each n.webhooks as w, i}
        <div class="fields hook">
          <label>{t('Name')}<input bind:value={w.name} placeholder={t('e.g. phone')} /></label>
          <label>{t('Service')}<select bind:value={w.format}>{#each Object.entries(formats) as [k, label]}<option value={k}>{label}</option>{/each}</select></label>
          <label class="wide">{t('Address')}<input bind:value={w.url} placeholder={placeholders[w.format] || 'https://…'} /></label>
          {#if targetLabel[w.format]}<label>{t(targetLabel[w.format])}<input bind:value={w.target} placeholder={w.format === 'matrix' ? '!abc123:example.org' : ''} /></label>{/if}
          {#if tokenLabel[w.format]}
            <label>{t(tokenLabel[w.format])} {#if w.format === 'ntfy'}<span class="muted">{t('(optional)')}</span>{/if}
              <input type="password" bind:value={w.token} autocomplete="off" placeholder={list(v.tokensSet).includes(w.name) ? t('saved — leave empty to keep') : ''} /></label>
          {/if}
          <div class="end"><button class="danger" onclick={() => (n.webhooks = n.webhooks.filter((_: any, j: number) => j !== i))}>{t('Remove')}</button></div>
        </div>
      {/each}
      <button onclick={addHook}>{t('Add a service')}</button>

      <h3>{t('When')}</h3>
      <div class="fields">
        <label>{t('Send')}<select bind:value={n.minSeverity}><option value="warning">{t('warnings and critical problems')}</option><option value="critical">{t('critical problems only')}</option></select></label>
        <label>{t('Remind about critical problems every')}<select bind:value={n.remindHours}>
          <option value={0}>{t('never')}</option><option value={6}>{t('{n} hours', { n: 6 })}</option><option value={12}>{t('{n} hours', { n: 12 })}</option>
          <option value={24}>{t('day')}</option><option value={168}>{t('week')}</option></select></label>
      </div>
      <label class="check"><input type="checkbox" bind:checked={n.resolved} /> {t('Also tell me when a problem is resolved')}</label>
      <div class="row top"><button class="primary" onclick={saveNotify} disabled={busy}>{t('Save')}</button>
        <button onclick={test} disabled={busy || !(v.notify.email.enabled || v.notify.webhooks.length)}>{t('Send a test message')}</button>
        {#if v.lastSent && !v.lastSent.startsWith('0001')}<span class="muted small">{t('last alert sent {when}', { when: when(v.lastSent) })}</span>{/if}</div>
    </section>

    <section class="panel">
      <h2>{t('Maintenance')}</h2>
      <p class="muted">{t('SMART self-tests let a disk check itself; a scrub reads every block of a pool and repairs what it can from the other copies. Both find failing disks before you need the data.')}</p>
      <div class="fields">
        <label>{t('Short SMART test')}<select bind:value={m.smartShort}><option value="daily">{t('daily')}</option><option value="weekly">{t('weekly')}</option><option value="off">{t('off')}</option></select></label>
        <label>{t('Long SMART test')}<select bind:value={m.smartLong}><option value="monthly">{t('monthly')}</option><option value="off">{t('off')}</option></select></label>
        <label>{t('Scrub')}<select bind:value={m.scrub}><option value="weekly">{t('weekly')}</option><option value="monthly">{t('monthly')}</option><option value="off">{t('off')}</option></select></label>
        <label>{t('Start at')}<select bind:value={m.hour}>{#each Array.from({ length: 24 }, (_, h) => h) as h}<option value={h}>{String(h).padStart(2, '0')}:00</option>{/each}</select></label>
      </div>
      <div class="row top"><button class="primary" onclick={saveMaint} disabled={busy}>{t('Save')}</button></div>
      {#if tasks.length}
        <table class="top"><thead><tr><th>{t('What')}</th><th>{t('Of')}</th><th>{t('Last started')}</th><th></th></tr></thead><tbody>
          {#each tasks as k}
            <tr><td>{t(kindName[k.kind])}</td><td><strong>{k.target}</strong></td>
              <td>{#if k.noSmart}<span class="muted">{t('no SMART: nothing to test')}</span>
                {:else if k.bySystem}<span class="muted">{t('scheduled by the system ({by})', { by: k.bySystem })}</span>
                {:else if k.last && !k.last.startsWith('0001')}{when(k.last)}{:else}<span class="muted">{t('not yet')}</span>{/if}</td>
              <td class="end">{#if k.kind === 'scrub'}<button onclick={() => scrub(k.target)} disabled={busy}>{t('Scrub now')}</button>{/if}</td></tr>
          {/each}</tbody></table>
      {/if}
    </section>

    <section class="panel">
      <h2>{t('Prometheus and Grafana')}</h2>
      <p class="muted">{t('Pool space and health, disk temperature, wear and errors, and open problems are published for Prometheus. Create an API token in Settings and add this to prometheus.yml:')}</p>
      <pre class="mono cmd">{`scrape_configs:
  - job_name: haznedar
    scheme: https
    tls_config: { insecure_skip_verify: true }  # self-signed certificate
    authorization: { credentials: <API token> }
    static_configs: [{ targets: ['${serverHostPort}'] }]`}</pre>
      <p class="muted small">{metricsURL}</p>
    </section>

    <section class="panel">
      <h2>{t('History')}</h2>
      <table><tbody>
        {#each list<any>(v.history) as e}
          <tr><td class="nowrap muted">{when(e.time)}</td>
            <td><span class="badge {e.kind === 'resolved' ? 'b-ok' : e.issue.severity === 'critical' ? 'b-bad' : 'b-warn'}">{t(e.kind === 'resolved' ? 'Resolved' : e.kind === 'changed' ? 'Worse' : 'New')}</span></td>
            <td><strong>{e.issue.subject}</strong> <span class="muted">{e.issue.text}</span></td></tr>
        {:else}<tr><td class="muted">{t('Nothing yet.')}</td></tr>{/each}
      </tbody></table>
    </section>
  {/if}
</div>

<style>
  .fields { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 0 16px; }
  .fields .wide { grid-column: 1 / -1; }
  .hook { border-left: 2px solid var(--line); padding-left: 14px; margin-bottom: 12px; }
  .end { display: flex; align-items: flex-end; justify-content: flex-end; text-align: right; }
  .top { margin-top: 12px; } h3 { margin-top: 20px; } .nowrap { white-space: nowrap; }
  .cmd { background: var(--panel-2); padding: 10px; white-space: pre; overflow-x: auto; user-select: all; }
</style>
