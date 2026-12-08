<script lang="ts">
  import { api, list, bytes, errorText, serverHost } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from '../components/Dialog.svelte'
  import ShareEditor from '../components/ShareEditor.svelte'
  import Snapshots from '../components/Snapshots.svelte'

  let shares = $state<any[]>([]), pools = $state<any[]>([]), people = $state<{ users: any[]; groups: any[] }>({ users: [], groups: [] })
  let snapsOf = $state<any>(null)
  let error = $state(''), editing = $state<any>(null), deleting = $state<any>(null), deleteData = $state(false), confirm = $state('')

  async function load() {
    try {
      const [s, p, u] = await Promise.all([api('GET', '/shares'), api('GET', '/pools'), api('GET', '/users')])
      shares = list(s); pools = list(p); people = { users: list(u.users), groups: list(u.groups) }; error = ''
    } catch (e) { error = errorText(e) }
  }
  load()

  async function remove() {
    const s = deleting; deleting = null
    const q = deleteData ? `?deleteData=1&confirm=${encodeURIComponent(confirm)}` : ''
    try { await follow(api('DELETE', '/shares/' + s.name + q), load) } catch (e) { error = errorText(e) }
  }
  function who(s: any): string {
    const parts = [...Object.entries(s.users || {}).map(([n, a]) => `${n} (${a})`), ...Object.entries(s.groups || {}).map(([n, a]) => `@${n} (${a})`)]
    if (s.smb?.guest) parts.push(t('guests') + ` (${s.smb.guest})`)
    return parts.join(', ') || t('nobody yet')
  }
  const host = serverHost
</script>

<div class="page">
  <div class="page-head"><h1>{t('Shares')}</h1><span class="spacer"></span>
    <button class="primary" disabled={!pools.length} onclick={() => (editing = { isNew: true })}>{t('New share')}</button></div>
  {#if error}<div class="notice bad">{error}</div>{/if}
  {#if !pools.length}<div class="notice info">{t('Create a storage pool first; shares live on a pool.')} <a href="#/storage">{t('Storage')}</a></div>{/if}

  <section class="panel">
    {#if shares.length}
      <table>
        <thead><tr><th>{t('Name')}</th><th>{t('Where')}</th><th>{t('Access')}</th><th>{t('Shared over')}</th><th></th></tr></thead>
        <tbody>
          {#each shares as s}
            <tr>
              <td><strong>{s.name}</strong>{#if s.comment}<div class="muted">{s.comment}</div>{/if}</td>
              <td><span class="mono">{s.path}</span><div class="muted">{t('pool {name}', { name: s.pool })}{#if s.quotaBytes} · {t('limit {size}', { size: bytes(s.quotaBytes) })}{/if}</div></td>
              <td>{who(s)}</td>
              <td>
                {#if s.smb?.enabled}<div><span class="badge b-info">SMB</span> <span class="mono small">\\{host}\{s.name}</span></div>{/if}
                {#if s.nfs?.enabled}<div><span class="badge b-info">NFS</span> <span class="mono small">{host}:{s.path}</span></div>{/if}
                {#if s.smb?.timeMachine}<span class="badge b-muted">Time Machine</span>{/if}
              </td>
              <td class="actions"><button onclick={() => (editing = s)}>{t('Edit')}</button>
                {#if s.dataset || s.subvolume}<button onclick={() => (snapsOf = s)}>{t('Snapshots')}</button>{/if}
                <button class="danger" onclick={() => { deleting = s; deleteData = false; confirm = '' }}>{t('Delete…')}</button></td>
            </tr>
          {/each}
        </tbody>
      </table>
    {:else}
      <p class="muted">{t('No shares yet. A share is a folder that people reach over the network from Windows, macOS, Linux or a phone.')}</p>
    {/if}
  </section>
</div>

{#if editing}
  <ShareEditor share={editing.isNew ? null : editing} {pools} {people} onclose={() => (editing = null)} onsaved={() => { editing = null; load() }} />
{/if}

{#if snapsOf}<Snapshots share={snapsOf} onclose={() => (snapsOf = null)} />{/if}

{#if deleting}
  <Dialog title={t('Delete share {name}', { name: deleting.name })} onclose={() => (deleting = null)}>
    <label class="check"><input type="radio" name="d" checked={!deleteData} onchange={() => (deleteData = false)} />
      <span><strong>{t('Stop sharing, keep the files')}</strong><br /><span class="muted">{t('The folder {path} and everything in it stays on the pool.', { path: deleting.path })}</span></span></label>
    <label class="check"><input type="radio" name="d" checked={deleteData} onchange={() => (deleteData = true)} />
      <span><strong>{t('Delete the files too')}</strong><br /><span class="muted">{t('The folder and every file in it are deleted for good.')}</span></span></label>
    {#if deleteData}<label>{t('Type {name} to confirm', { name: deleting.name })}<input bind:value={confirm} autocomplete="off" /></label>{/if}
    <div class="row end"><button onclick={() => (deleting = null)}>{t('Cancel')}</button>
      <button class={deleteData ? 'danger solid' : 'primary'} disabled={deleteData && confirm !== deleting.name} onclick={remove}>{t('Delete')}</button></div>
  </Dialog>
{/if}

<style>
  .actions { white-space: nowrap; text-align: right; } .small { font-size: 12px; } .end { justify-content: flex-end; margin-top: 14px; }
</style>
