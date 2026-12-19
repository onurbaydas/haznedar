<script lang="ts">
  import { untrack } from 'svelte'
  import { api, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from './Dialog.svelte'
  let { share, pools, people, onclose, onsaved }: { share: any; pools: any[]; people: { users: any[]; groups: any[] }; onclose: () => void; onsaved: () => void } = $props()

  // The editor works on a copy taken when it opens.
  const isNew = untrack(() => !share)
  const s = $state<any>(untrack(() => structuredClone($state.snapshot(share) ?? {
    name: '', pool: pools[0]?.name || '', comment: '', users: {}, groups: {},
    smb: { enabled: true }, nfs: { enabled: false, clients: [] },
  })))
  s.users ??= {}; s.groups ??= {}; s.smb ??= { enabled: false }; s.nfs ??= { enabled: false }; s.nfs.clients ??= []
  let quotaGB = $state(s.quotaBytes ? Math.round(s.quotaBytes / 1e9) : 0)
  let extra = $state(Object.entries(s.smb.extra || {}).map(([k, v]) => `${k} = ${v}`).join('\n'))
  let problem = $state(''), busy = $state(false)

  const humans = $derived(people.users.filter(u => !u.system))
  const groups = $derived(people.groups.filter(g => g.managed || g.gid >= 1000 || ['users', 'staff'].includes(g.name)))

  function setAccess(kind: 'users' | 'groups', name: string, v: string) {
    if (v) s[kind][name] = v
    else delete s[kind][name]
  }
  function addClient() { s.nfs.clients.push({ host: '', access: 'rw', squash: 'root' }) }

  async function save() {
    problem = ''
    const body = $state.snapshot(s) as any
    body.quotaBytes = quotaGB > 0 ? Math.round(quotaGB * 1e9) : 0
    body.smb.extra = {}
    for (const line of extra.split('\n')) {
      const i = line.indexOf('=')
      if (line.trim() && i < 0) { problem = t('Each extra option needs the form "name = value".'); return }
      if (i > 0) body.smb.extra[line.slice(0, i).trim()] = line.slice(i + 1).trim()
    }
    if (!body.smb.enabled && !body.nfs.enabled) { problem = t('Turn on SMB, NFS or both, or the folder is not shared at all.'); return }
    busy = true
    try { await follow(api('PUT', '/shares/' + encodeURIComponent(body.name), body), onsaved) } catch (e) { problem = errorText(e) } finally { busy = false }
  }
</script>

<Dialog title={isNew ? t('New share') : t('Share {name}', { name: s.name })} {onclose} wide>
  <div class="grid cols-2">
    <label>{t('Name')}<input bind:value={s.name} disabled={!isNew} placeholder={t('e.g. family, media, backup')} /></label>
    <label>{t('Pool')}<select bind:value={s.pool} disabled={!isNew}>{#each pools as p}<option value={p.name}>{p.name}</option>{/each}</select></label>
    <label>{t('Description')} <span class="muted">({t('optional')})</span><input bind:value={s.comment} /></label>
    <label>{t('Size limit in GB')} <span class="muted">({t('0 = no limit')})</span><input type="number" min="0" bind:value={quotaGB} /></label>
  </div>

  <h3>{t('Who can use it')}</h3>
  {#if !humans.length && !groups.length}<div class="notice info">{t('There are no users yet.')} <a href="#/users">{t('Add users')}</a></div>{/if}
  <table class="access">
    <tbody>
      {#each humans as u}
        <tr><td>☺ {u.name}{#if u.fullName} <span class="muted">{u.fullName}</span>{/if}{#if !u.smb && s.smb.enabled}<div class="muted small">{t('has no SMB password yet')}</div>{/if}</td>
          <td><select aria-label={t('Access for {name}', { name: u.name })} value={s.users[u.name] || ''} onchange={(e) => setAccess('users', u.name, (e.target as HTMLSelectElement).value)}>
            <option value="">{t('No access')}</option><option value="ro">{t('Read only')}</option><option value="rw">{t('Read and write')}</option></select></td></tr>
      {/each}
      {#each groups as g}
        <tr><td>👥 {g.name} <span class="muted">{t('group')}</span></td>
          <td><select aria-label={t('Access for {name}', { name: g.name })} value={s.groups[g.name] || ''} onchange={(e) => setAccess('groups', g.name, (e.target as HTMLSelectElement).value)}>
            <option value="">{t('No access')}</option><option value="ro">{t('Read only')}</option><option value="rw">{t('Read and write')}</option></select></td></tr>
      {/each}
    </tbody>
  </table>

  <h3>{t('Windows, macOS and phones (SMB)')}</h3>
  <label class="check"><input type="checkbox" bind:checked={s.smb.enabled} /> {t('Share over SMB')}</label>
  {#if s.smb.enabled}
    <div class="opts">
      <label>{t('Guests (no password)')}<select bind:value={s.smb.guest}><option value="">{t('Not allowed')}</option><option value="ro">{t('Can read')}</option><option value="rw">{t('Can read and write')}</option></select></label>
      <label class="check"><input type="checkbox" bind:checked={s.smb.timeMachine} /> {t('Use as a Time Machine backup target for Macs')}</label>
      {#if s.smb.timeMachine}<label>{t('Time Machine size limit in GB')} <span class="muted">({t('0 = no limit')})</span><input type="number" min="0" bind:value={s.smb.timeMachineMaxGB} /></label>{/if}
      <label class="check"><input type="checkbox" bind:checked={s.smb.recycleBin} /> {t('Keep deleted files in a .recycle folder')}</label>
      <label class="check"><input type="checkbox" bind:checked={s.smb.previousVersions} /> {t('Show snapshots as "Previous Versions" in Windows')}</label>
      <details><summary>{t('Advanced')}</summary>
        <label class="check"><input type="checkbox" checked={s.smb.browseable !== false} onchange={(e) => (s.smb.browseable = (e.target as HTMLInputElement).checked ? undefined : false)} /> {t('Visible when browsing the network')}</label>
        <label class="check"><input type="checkbox" bind:checked={s.smb.encrypt} /> {t('Require encryption (SMB3)')}</label>
        <label class="check"><input type="checkbox" bind:checked={s.smb.hideUnreadable} /> {t('Hide files a user cannot read')}</label>
        <label>{t('More smb.conf options, one per line')} <span class="muted">({t('name = value')})</span><textarea class="mono" rows="3" bind:value={extra}></textarea></label>
      </details>
    </div>
  {/if}

  <h3>{t('Linux and Unix (NFS)')}</h3>
  <label class="check"><input type="checkbox" bind:checked={s.nfs.enabled} /> {t('Share over NFS')}</label>
  {#if s.nfs.enabled}
    <p class="muted small">{t('NFS trusts the client computer: allow only addresses you trust.')}</p>
    {#each s.nfs.clients as c, i}
      <div class="client">
        <label>{t('Computers')}<input bind:value={c.host} placeholder="192.168.1.0/24" /></label>
        <label>{t('Access')}<select bind:value={c.access}><option value="rw">{t('Read and write')}</option><option value="ro">{t('Read only')}</option></select></label>
        <label>{t('Root on the client')}<select bind:value={c.squash}>
          <option value="root">{t('is treated as nobody (safe)')}</option><option value="all">{t('everyone is mapped to one user')}</option><option value="none">{t('stays root (trusted hosts only)')}</option></select></label>
        {#if c.squash === 'all'}<label>{t('Map to user')}<select bind:value={c.mapTo}><option value="">nobody</option>{#each humans as u}<option value={u.name}>{u.name}</option>{/each}</select></label>{/if}
        <details><summary>{t('Advanced')}</summary>
          <label>{t('Security')}<select bind:value={c.security}><option value="">sys</option><option>krb5</option><option>krb5i</option><option>krb5p</option></select></label>
          <label class="check"><input type="checkbox" checked={c.sync !== false} onchange={(e) => (c.sync = (e.target as HTMLInputElement).checked ? undefined : false)} /> {t('Write data to disk before answering (sync, recommended)')}</label>
          <label>{t('More export options')}<input class="mono" bind:value={c.extra} placeholder="no_subtree_check" /></label>
        </details>
        <button class="link" onclick={() => s.nfs.clients.splice(i, 1)}>{t('Remove')}</button>
      </div>
    {/each}
    <button onclick={addClient}>{t('Add computers')}</button>
  {/if}

  {#if problem}<div class="notice bad">{problem}</div>{/if}
  <div class="row end"><button onclick={onclose}>{t('Cancel')}</button><button class="primary" disabled={busy || !s.name || !s.pool} onclick={save}>{isNew ? t('Create share') : t('Save')}</button></div>
</Dialog>

<style>
  h3 { margin: 18px 0 6px; } .small { font-size: 12px; }
  .access td { padding: 4px 6px; } .access select { width: auto; }
  .opts { padding-left: 26px; }
  .client { border: 1px solid var(--line); border-radius: var(--radius-sm); padding: 8px 12px; margin: 8px 0; display: grid; gap: 0 12px; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); align-items: end; }
  .end { justify-content: flex-end; margin-top: 16px; }
</style>
