<script lang="ts">
  import { api, list, when, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import Dialog from '../components/Dialog.svelte'
  let { system }: { system: any } = $props()

  let me = $state<any>({}), tokens = $state<any[]>([]), settings = $state<any>({ adminGroups: [] }), error = $state(''), saved = $state('')
  let totp = $state<any>(null), code = $state(''), newToken = $state(''), secret = $state(''), groupsText = $state('')

  async function load() {
    try {
      me = await api('GET', '/auth/me'); tokens = list(await api('GET', '/auth/tokens'))
      settings = await api('GET', '/auth/settings'); groupsText = list(settings.adminGroups).join(', '); error = ''
    } catch (e) { error = errorText(e) }
  }
  load()

  async function act(f: () => Promise<any>, msg = '') {
    error = ''; saved = ''
    try { await f(); saved = msg; await load() } catch (e) { error = errorText(e) }
  }
  const beginTOTP = () => act(async () => { totp = await api('POST', '/auth/totp'); code = '' })
  const confirmTOTP = () => act(async () => { await api('PUT', '/auth/totp', { code }); totp = null }, t('Two-step sign-in is on.'))
  const offTOTP = () => act(() => api('DELETE', '/auth/totp'), t('Two-step sign-in is off.'))
  const addToken = () => act(async () => { const r = await api('POST', '/auth/tokens', { name: newToken }); secret = r.secret; newToken = '' })
  const delToken = (id: string) => act(() => api('DELETE', '/auth/tokens/' + id))
  const saveGroups = () => act(() => api('PUT', '/auth/settings', { adminGroups: groupsText.split(/[\s,]+/).filter(Boolean) }), t('Saved.'))

  let withSecrets = $state(false), importing = $state(false), report = $state<any[] | null>(null)
  async function importFile(e: Event) {
    const f = (e.target as HTMLInputElement).files?.[0]
    if (!f) return
    error = ''; report = null; importing = true
    try { report = list(await api('POST', '/config/import', JSON.parse(await f.text()))) }
    catch (err) { error = err instanceof SyntaxError ? t('This file is not a Haznedar settings file.') : errorText(err) }
    finally { importing = false; (e.target as HTMLInputElement).value = '' }
  }
  const featureName: Record<string, string> = {
    'pool-zfs': 'ZFS pools', 'pool-btrfs': 'Btrfs pools', 'pool-mdraid': 'Linux RAID pools', 'pool-lvm': 'LVM volumes', encryption: 'Disk encryption',
    smb: 'SMB shares', nfs: 'NFS shares', iscsi: 'iSCSI', ftp: 'FTP', backup: 'Backup (restic)', 'cloud-sync': 'Cloud sync (rclone)', ups: 'UPS',
    directory: 'Active Directory / LDAP', 'discovery-wsd': 'Windows network discovery', 'discovery-mdns': 'macOS/Linux discovery (mDNS)', dlna: 'Media server (DLNA)', smart: 'Disk health (SMART)',
    sftp: 'SFTP', quota: 'User and group quotas', webdav: 'WebDAV', s3: 'S3 object storage', replication: 'Replication',
  }
</script>

<div class="page">
  <h1>{t('Settings')}</h1>
  {#if error}<div class="notice bad">{error}</div>{/if}
  {#if saved}<div class="notice ok">{saved}</div>{/if}

  <div class="grid cols-2">
    <section class="panel">
      <h2>{t('Two-step sign-in')}</h2>
      <p class="muted">{t('Ask for a code from an authenticator app (Aegis, Google Authenticator, 1Password …) after the password.')}</p>
      {#if me.totp}<p><span class="badge b-ok">{t('On')}</span></p><button class="danger" onclick={offTOTP}>{t('Turn off')}</button>
      {:else}<button class="primary" onclick={beginTOTP}>{t('Turn on')}</button>{/if}
    </section>

    <section class="panel">
      <h2>{t('Who can manage this server')}</h2>
      <p class="muted">{t('Members of these system groups can sign in here. root can always sign in.')}</p>
      <input bind:value={groupsText} aria-label={t('Administrator groups')} />
      <div class="row top"><button onclick={saveGroups}>{t('Save')}</button></div>
      {#if settings.pam === false}<div class="notice warn">{t('This build has no PAM support: password sign-in is not available.')}</div>{/if}
    </section>
  </div>

  <section class="panel">
    <h2>{t('API tokens')}</h2>
    <p class="muted">{t('Scripts and other programs use a token instead of a password: send it as "Authorization: Bearer <token>". A token can do everything you can.')}</p>
    <table><tbody>
      {#each tokens as tk}<tr><td><strong>{tk.name}</strong></td><td class="muted">{tk.user}</td><td class="muted">{t('created {when}', { when: when(tk.created) })}</td>
        <td class="muted">{tk.used && !tk.used.startsWith('0001') ? t('last used {when}', { when: when(tk.used) }) : t('never used')}</td>
        <td><button class="danger" onclick={() => delToken(tk.id)}>{t('Revoke')}</button></td></tr>
      {:else}<tr><td class="muted">{t('No tokens.')}</td></tr>{/each}
    </tbody></table>
    <form class="row top" onsubmit={(e) => { e.preventDefault(); addToken() }}>
      <input style="max-width: 320px" aria-label={t('What the new token is for')} bind:value={newToken} placeholder={t('What will use it? e.g. backup script')} />
      <button disabled={!newToken}>{t('Create token')}</button></form>
  </section>

  <section class="panel">
    <h2>{t('Settings backup')}</h2>
    <p class="muted">{t('Shares, services, tasks, cloud accounts, alerts and schedules in one file, for a reinstall or another server. Your files are not in it: they stay on the pools. Pools themselves are adopted, never created from the file.')}</p>
    <div class="row top">
      <a class="button" href={'/api/v1/config/export' + (withSecrets ? '?secrets=1' : '')} download>{t('Download settings')}</a>
      <label class="check inline"><input type="checkbox" bind:checked={withSecrets} /> {t('Include passwords and keys')}</label>
    </div>
    {#if withSecrets}<div class="notice warn">{t('Anyone with this file can sign in to your cloud accounts and backups. Keep it as safe as the passwords themselves.')}</div>{/if}
    <label class="top">{t('Restore settings from a file')}<input type="file" accept=".json,application/json" disabled={importing} onchange={importFile} /></label>
    <p class="muted small">{t('Items that exist already are kept as they are; nothing is deleted. Passwords left out of the file are asked again where they are needed.')}</p>
    {#if importing}<p class="muted">{t('Applying…')}</p>{/if}
    {#if report}
      <table><tbody>{#each report as r}
        <tr><td>{r.what}</td><td><span class="badge {r.result === 'done' ? 'b-ok' : r.result === 'failed' ? 'b-bad' : 'b-muted'}">{t(r.result === 'done' ? 'Done' : r.result === 'failed' ? 'Failed' : 'Skipped')}</span></td><td class="muted">{r.message || ''}</td></tr>
      {:else}<tr><td class="muted">{t('The file holds nothing to apply.')}</td></tr>{/each}</tbody></table>
    {/if}
  </section>

  <section class="panel">
    <h2>{t('What this server can do')}</h2>
    <table><tbody>
      {#each list<any>(system?.features) as f}
        <tr><td>{t(featureName[f.id] || f.id)}</td><td>{#if f.available}<span class="badge b-ok">{t('Available')}</span>{:else}<span class="badge b-muted">{t('Not available')}</span>{/if}</td>
          <td class="muted">{f.reason}</td></tr>
      {/each}
    </tbody></table>
  </section>

  <section class="panel">
    <h2>{t('System')}</h2>
    <dl>
      <dt>{t('Operating system')}</dt><dd>{system?.host?.os?.pretty}</dd>
      <dt>{t('Kernel')}</dt><dd>{system?.host?.kernel} ({system?.host?.arch})</dd>
      <dt>{t('Package manager')}</dt><dd>{system?.host?.packageManager}</dd>
      <dt>{t('Service manager')}</dt><dd>{system?.host?.init}</dd>
      <dt>{t('Firewall')}</dt><dd>{system?.host?.firewall || t('none')}</dd>
      <dt>{t('Security modules')}</dt><dd>{[system?.host?.selinux && 'SELinux', system?.host?.apparmor && 'AppArmor'].filter(Boolean).join(', ') || t('none')}</dd>
      <dt>Haznedar</dt><dd>{system?.version}</dd>
    </dl>
    <h3>{t('Removing Haznedar')}</h3>
    <p class="muted">{t('Run this on the server. It undoes every change Haznedar made and leaves your pools, files and accounts\' data in place:')}</p>
    <pre class="mono cmd">sudo haznedar uninstall</pre>
  </section>
</div>

{#if totp}
  <Dialog title={t('Turn on two-step sign-in')} onclose={() => (totp = null)}>
    <p>{t('Add this account to your authenticator app with the key below (or open the link on your phone), then type the code it shows.')}</p>
    <pre class="mono cmd">{totp.secret}</pre>
    <p><a href={totp.uri}>{t('Open in authenticator app')}</a></p>
    <form onsubmit={(e) => { e.preventDefault(); confirmTOTP() }}>
      <label>{t('Code')}<input inputmode="numeric" autocomplete="one-time-code" bind:value={code} required /></label>
      <div class="row top"><button class="primary">{t('Turn on')}</button></div>
    </form>
  </Dialog>
{/if}

{#if secret}
  <Dialog title={t('Your new token')} onclose={() => (secret = '')}>
    <p>{t('Copy it now: it is shown only once.')}</p>
    <pre class="mono cmd">{secret}</pre>
    <div class="row top"><button onclick={() => navigator.clipboard?.writeText(secret)}>{t('Copy')}</button><button class="primary" onclick={() => (secret = '')}>{t('Done')}</button></div>
  </Dialog>
{/if}

<style>
  dl { display: grid; grid-template-columns: auto 1fr; gap: 4px 14px; } dt { color: var(--muted); } dd { margin: 0; }
  .cmd { background: var(--panel-2); padding: 10px; border-radius: var(--radius-sm); user-select: all; word-break: break-all; white-space: pre-wrap; }
  .top { margin-top: 10px; } .small { font-size: 12px; } .inline { margin: 0; }
  .button { display: inline-flex; align-items: center; height: 34px; padding: 0 14px; border: 1px solid var(--line); background: var(--panel); color: var(--text); text-decoration: none; }
  .button:hover { background: var(--panel-2); text-decoration: none; } h3 { margin-top: 16px; }
</style>
