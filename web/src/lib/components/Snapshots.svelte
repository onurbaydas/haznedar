<script lang="ts">
  import { api, list, bytes, when, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from './Dialog.svelte'
  let { share, onclose }: { share: any; onclose: () => void } = $props()

  let view = $state<any>(null), error = $state(''), saved = $state(''), busy = $state(false)
  let keep = $state<Record<string, number>>({ hourly: 0, daily: 0, weekly: 0, monthly: 0 })
  let note = $state(''), confirmRestore = $state<any>(null), confirmDelete = $state<any>(null)
  const schedules = ['hourly', 'daily', 'weekly', 'monthly']
  const scheduleName: Record<string, string> = { hourly: 'Hourly', daily: 'Daily', weekly: 'Weekly', monthly: 'Monthly' }
  const recommended = { hourly: 24, daily: 14, weekly: 8, monthly: 12 }

  async function load() {
    try {
      view = await api('GET', `/shares/${encodeURIComponent(share.name)}/snapshots`)
      keep = { hourly: 0, daily: 0, weekly: 0, monthly: 0, ...(view.policy?.keep || {}) }
      error = ''
    } catch (e) { error = errorText(e) }
  }
  load()

  async function act(f: () => Promise<any>, msg = '') {
    busy = true; error = ''; saved = ''
    try { await f(); saved = msg; await load() } catch (e) { error = errorText(e) } finally { busy = false }
  }
  const take = () => act(async () => { await api('POST', `/shares/${encodeURIComponent(share.name)}/snapshots`, { note }); note = '' }, t('Snapshot taken.'))
  const savePolicy = () => act(() => api('PUT', `/shares/${encodeURIComponent(share.name)}/snapshot-policy`, { keep }), t('Schedule saved. The first snapshots are taken within a minute.'))
  const del = (s: any) => act(() => api('DELETE', `/shares/${encodeURIComponent(share.name)}/snapshots/${encodeURIComponent(s.name)}`))
  async function restore(s: any) {
    confirmRestore = null
    try { await follow(api('POST', `/shares/${encodeURIComponent(share.name)}/snapshots/${encodeURIComponent(s.name)}/restore`), load) } catch (e) { error = errorText(e) }
  }
  const on = $derived(schedules.some(s => keep[s] > 0))
</script>

<Dialog title={t('Snapshots of {name}', { name: share.name })} {onclose} wide>
  {#if !view}<p class="muted">…</p>
  {:else if !view.supported}
    <div class="notice info">{t(view.reason)}</div>
  {:else}
    <p class="muted">{t('A snapshot keeps the share\'s files exactly as they were at that moment, and takes almost no space until files change. Snapshots are on the same disks: they protect against mistakes and ransomware, not against losing the pool. Keep backups too.')}</p>

    <h3>{t('Automatic snapshots')}</h3>
    <div class="sched">
      {#each schedules as s}
        <label>{t(scheduleName[s])} <span class="muted">({t('how many to keep')})</span><input type="number" min="0" max="1000" bind:value={keep[s]} /></label>
      {/each}
    </div>
    <div class="row top">
      <button onclick={() => (keep = { ...recommended })}>{t('Use the recommended schedule')}</button>
      <button onclick={() => (keep = { hourly: 0, daily: 0, weekly: 0, monthly: 0 })}>{t('Turn off')}</button>
      <span class="spacer"></span>
      <button class="primary" disabled={busy} onclick={savePolicy}>{t('Save schedule')}</button>
    </div>
    <p class="muted small">{on ? t('Older snapshots are deleted automatically once more than the number to keep exist. Snapshots you take yourself are never deleted automatically.') : t('Automatic snapshots are off. Turning a schedule off keeps the snapshots it already took.')}</p>

    <h3>{t('Take a snapshot now')}</h3>
    <div class="row"><input style="max-width: 420px" aria-label={t('Note for the snapshot')} bind:value={note} placeholder={t('Note (optional), e.g. before the big reorganisation')} />
      <button disabled={busy} onclick={take}>{t('Take snapshot')}</button></div>

    {#if error}<div class="notice bad">{error}</div>{/if}
    {#if saved}<div class="notice ok">{saved}</div>{/if}

    <h3>{t('Snapshots ({n})', { n: list(view.snapshots).length })}</h3>
    {#if share.smb?.previousVersions}<p class="muted small">{t('Windows users see these in a folder\'s Properties → Previous Versions.')}</p>{/if}
    <table>
      <thead><tr><th>{t('Taken')}</th><th>{t('Kind')}</th><th>{t('Holds')}</th><th></th></tr></thead>
      <tbody>
        {#each list<any>(view.snapshots) as s}
          <tr>
            <td>{when(s.time)}<div class="mono muted small">{s.name}</div>{#if s.note}<div class="muted small">{s.note}</div>{/if}</td>
            <td>{#if s.manual}<span class="badge b-info">{t('taken by hand')}</span>{/if}
              {#each s.schedules || [] as sc}<span class="badge b-muted">{t(scheduleName[sc] || sc)}</span> {/each}
              {#if s.foreign}<span class="badge b-muted">{t('not made by Haznedar')}</span>{/if}</td>
            <td>{s.used ? bytes(s.used) : '—'}</td>
            <td class="actions"><button onclick={() => (confirmRestore = s)}>{t('Restore…')}</button>
              <button class="danger" onclick={() => (confirmDelete = s)}>{t('Delete')}</button></td>
          </tr>
        {:else}<tr><td colspan="4" class="muted">{t('No snapshots yet.')}</td></tr>{/each}
      </tbody>
    </table>
    <details><summary>{t('Where to find the files of a snapshot')}</summary>
      <p class="muted small">{t('On the server every snapshot is a read-only folder:')}</p>
      <pre class="mono">{share.dataset ? share.path + '/.zfs/snapshot/<name>' : share.path + '/.snapshots/<name>'}</pre></details>
  {/if}
</Dialog>

{#if confirmRestore}
  <Dialog title={t('Restore the share to {when}?', { when: when(confirmRestore.time) })} onclose={() => (confirmRestore = null)}>
    <p>{t('Every file in the share becomes as it was in this snapshot: changed files come back, deleted files return and files made since are removed.')}</p>
    <div class="notice info">{t('A snapshot of the files as they are now is taken first, so you can go back.')}</div>
    <div class="row end"><button onclick={() => (confirmRestore = null)}>{t('Cancel')}</button><button class="primary" onclick={() => restore(confirmRestore)}>{t('Restore')}</button></div>
  </Dialog>
{/if}

{#if confirmDelete}
  <Dialog title={t('Delete snapshot?')} onclose={() => (confirmDelete = null)}>
    <p>{t('The snapshot from {when} is deleted for good. The share\'s current files are not affected.', { when: when(confirmDelete.time) })}</p>
    <div class="row end"><button onclick={() => (confirmDelete = null)}>{t('Cancel')}</button>
      <button class="danger solid" onclick={() => { const s = confirmDelete; confirmDelete = null; del(s) }}>{t('Delete')}</button></div>
  </Dialog>
{/if}

<style>
  h3 { margin: 16px 0 6px; } .small { font-size: 12px; } .top { margin-top: 8px; } .end { justify-content: flex-end; margin-top: 14px; }
  .sched { display: grid; gap: 0 12px; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); }
  .actions { white-space: nowrap; text-align: right; } .actions button { margin-left: 4px; }
  pre { background: var(--panel-2); padding: 8px; border-radius: var(--radius-sm); }
</style>
