<script lang="ts">
  // Take over pools and file systems that exist already: data on them is not touched.
  import { api, list, bytes, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from './Dialog.svelte'
  let { onclose, ondone }: { onclose: () => void; ondone: () => void } = $props()

  let found = $state<any[] | null>(null), error = $state(''), chosen = $state<any>(null), name = $state(''), force = $state(false), passphrase = $state('')
  api('GET', '/adoptable').then(r => (found = list(r))).catch(e => (error = errorText(e)))
  const kindName: Record<string, string> = { zfs: 'ZFS pool', mdraid: 'Linux RAID array', btrfs: 'Btrfs file system', filesystem: 'File system' }
  function pick(f: any) { chosen = f; name = f.kind === 'zfs' ? f.id : (f.label || '').toLowerCase().replace(/[^a-z0-9_-]/g, '') ; force = false; passphrase = '' }
  async function adopt() {
    const c = chosen
    try { onclose(); await follow(api('POST', '/pools/adopt', { kind: c.kind, id: c.id, name, force, passphrase }), ondone) } catch (e) { error = errorText(e) }
  }
</script>

<Dialog title={t('Adopt existing storage')} {onclose} wide>
  <p class="muted">{t('Pools, RAID arrays and file systems already on this server or on connected disks. Adopting one mounts it under Haznedar and makes it usable for shares; nothing on it is changed or erased. Removing it later leaves the data where it is.')}</p>
  {#if error}<div class="notice bad">{error}</div>{/if}
  {#if !found}<p class="muted">…</p>
  {:else}
    <table><tbody>
      {#each found as f}
        <tr class:sel={chosen === f}>
          <td style="width:1%"><input type="radio" name="ad" aria-label={f.label || f.id} disabled={!f.usable} checked={chosen === f} onchange={() => pick(f)} /></td>
          <td><strong>{f.label || f.id}</strong> <span class="badge b-muted">{t(kindName[f.kind] || f.kind)}{f.fs ? ' · ' + f.fs : ''}</span>
            {#if f.encrypted}<span class="badge b-info">🔒</span>{/if}{#if f.state}<span class="badge b-muted">{f.state}</span>{/if}
            <div class="muted small mono">{list(f.devices).join(', ')}{f.mountpoint ? ' · ' + f.mountpoint : ''}</div>
            {#if f.note}<div class="small {f.usable ? 'muted' : 'warnt'}">{f.note}</div>{/if}</td>
          <td>{f.size ? bytes(f.size) : ''}</td>
        </tr>
      {:else}<tr><td class="muted">{t('Nothing to adopt was found.')}</td></tr>{/each}
    </tbody></table>
  {/if}
  {#if chosen}
    <label>{t('Pool name in Haznedar')}<input bind:value={name} disabled={chosen.kind === 'zfs'} /></label>
    {#if chosen.kind === 'zfs' && chosen.encrypted}<label>{t('Passphrase')}<input type="password" bind:value={passphrase} autocomplete="off" /></label>{/if}
    {#if chosen.kind === 'zfs' && !chosen.imported}<label class="check"><input type="checkbox" bind:checked={force} /> {t('Import even if another system used it last (only when that system is gone for good)')}</label>{/if}
  {/if}
  <div class="row end"><button onclick={onclose}>{t('Cancel')}</button><button class="primary" disabled={!chosen || !name} onclick={adopt}>{t('Adopt')}</button></div>
</Dialog>

<style>
  .end { justify-content: flex-end; margin-top: 14px; } .small { font-size: 12px; } .warnt { color: var(--warn, #a66a00); }
</style>
