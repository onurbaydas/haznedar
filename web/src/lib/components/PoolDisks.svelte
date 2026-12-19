<script lang="ts">
  // Change the disks of a pool: add capacity, add a mirror or a spare, replace or remove a disk.
  import { api, list, bytes, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from './Dialog.svelte'
  let { pool, disks, onclose, ondone }: { pool: any; disks: any[]; onclose: () => void; ondone: () => void } = $props()

  const zfs = $derived(pool.type === 'zfs')
  const actions = $derived([
    { id: 'add', label: zfs ? 'Add capacity (a new group of disks)' : 'Add disks for more space', zfs: true, other: true },
    { id: 'attach', label: zfs ? 'Add a disk to a mirror or RAID-Z group' : '', zfs: true, other: false },
    { id: 'spare', label: 'Add a hot spare', zfs: true, other: pool.type === 'mdraid' },
    { id: 'cache', label: 'Add a read cache (L2ARC)', zfs: true, other: false },
    { id: 'log', label: 'Add a write log (SLOG)', zfs: true, other: false },
    { id: 'special', label: 'Add a special (metadata) device', zfs: true, other: false },
    { id: 'replace', label: 'Replace a disk', zfs: true, other: true },
    { id: 'remove', label: 'Remove a disk', zfs: true, other: true },
  ].filter(a => (zfs ? a.zfs : a.other) && a.label))

  let action = $state('add'), chosen = $state<string[]>([]), member = $state(''), erase = $state<string[]>([]), passphrase = $state(''), convert = $state('')
  let what = $state(''), error = $state(''), checking = $state(false)

  const free = $derived(disks.filter(d => !d.pool && (d.state === 'free' || d.state === 'data')))
  const needsDisks = $derived(action !== 'remove')
  const needsMember = $derived(['replace', 'remove', 'attach'].includes(action))
  const single = $derived(['replace', 'attach'].includes(action))
  const members = $derived.by(() => {
    if (action === 'attach') return [...new Set(list<any>(pool.members).filter(m => (m.class || 'data') === 'data').map(m => m.group || m.path))]
    return list<any>(pool.members).map(m => m.path)
  })
  const hasData = $derived(chosen.filter(n => disks.find(d => d.name === n)?.state === 'data'))
  const needPass = $derived(pool.encrypted && !zfs && needsDisks)

  function pick(n: string) {
    chosen = single ? [n] : chosen.includes(n) ? chosen.filter(x => x !== n) : [...chosen, n]
    what = ''
  }
  function body() {
    return { action, disks: needsDisks ? chosen : [], member: needsMember ? member : '', eraseConfirm: erase.filter(e => chosen.includes(e)), passphrase, convert }
  }
  async function check() {
    error = ''; what = ''; checking = true
    try { what = (await api('POST', `/pools/${pool.name}/disks/check`, body())).what } catch (e) { error = errorText(e) } finally { checking = false }
  }
  async function apply() {
    try { const b = body(); onclose(); await follow(api('POST', `/pools/${pool.name}/disks`, b), ondone) } catch (e) { error = errorText(e) }
  }
  $effect(() => { action; chosen = []; member = ''; what = ''; error = '' })
</script>

<Dialog title={t('Disks of pool {name}', { name: pool.name })} {onclose} wide>
  <label>{t('What to do')}<select bind:value={action}>{#each actions as a}<option value={a.id}>{t(a.label)}</option>{/each}</select></label>

  {#if needsMember}
    <label>{action === 'attach' ? t('Group to extend') : action === 'replace' ? t('Disk to replace') : t('Disk to remove')}
      <select bind:value={member} onchange={() => (what = '')}><option value="">—</option>{#each members as m}<option value={m}>{m}</option>{/each}</select></label>
  {/if}

  {#if needsDisks}
    <p>{single ? t('New disk') : t('New disks')}</p>
    {#if !free.length}<div class="notice info">{t('No free disks. Connect a disk first; disks that hold data are offered too, after a confirmation.')}</div>{/if}
    <table><tbody>
      {#each free as d}
        <tr><td style="width:1%"><input type={single ? 'radio' : 'checkbox'} name="nd" aria-label={d.name} checked={chosen.includes(d.name)} onchange={() => pick(d.name)} /></td>
          <td><strong>{d.name}</strong> <span class="muted">{d.model || ''}</span></td><td>{bytes(d.size)}</td>
          <td>{#if d.state === 'data'}<span class="badge b-warn">{t('Has data')}</span> <span class="muted small">{d.reason}</span>{/if}</td></tr>
      {/each}
    </tbody></table>
    {#each hasData as n}
      <label class="check"><input type="checkbox" checked={erase.includes(n)} onchange={() => (erase = erase.includes(n) ? erase.filter(x => x !== n) : [...erase, n])} />
        {t('Erase everything on {disk}', { disk: n })}</label>
    {/each}
  {/if}

  {#if pool.type === 'btrfs' && action === 'add'}
    <label>{t('Then change the protection to')}<select bind:value={convert}><option value="">{t('keep as it is')}</option><option value="raid1">RAID1</option><option value="raid1c3">RAID1C3</option><option value="raid10">RAID10</option><option value="single">{t('single (no protection)')}</option></select></label>
  {/if}
  {#if needPass}<label>{t('Pool passphrase (new disks are encrypted with it too)')}<input type="password" bind:value={passphrase} autocomplete="off" /></label>{/if}

  {#if error}<div class="notice bad">{error}</div>{/if}
  {#if what}<div class="notice info">{what}</div>{/if}
  <div class="row end"><button onclick={onclose}>{t('Cancel')}</button>
    {#if !what}<button class="primary" disabled={checking || (needsDisks && !chosen.length) || (needsMember && !member)} onclick={check}>{t('Check')}</button>
    {:else}<button class="primary" onclick={apply}>{t('Do it')}</button>{/if}</div>
</Dialog>

<style>
  .end { justify-content: flex-end; margin-top: 14px; } .small { font-size: 12px; }
</style>
