<script lang="ts">
  import { untrack } from 'svelte'
  import { api, bytes, errorText, APIError } from '../api'
  import { t } from '../i18n.svelte'
  // lsblk reports PCI vendor ids (0x1af4) for virtual disks: not a name anyone knows.
  const vendorOf = (d: any) => (d.vendor && !/^0x[0-9a-f]+$/i.test(d.vendor) ? d.vendor : '')
  import { follow } from '../jobs.svelte'
  import Dialog from './Dialog.svelte'
  let { disks, caps, taken = [], onclose, oncreated }: { disks: any[]; caps: any; taken?: string[]; onclose: () => void; oncreated: () => void } = $props()

  const usable = $derived(disks.filter(d => d.state === 'free' || d.state === 'data'))
  let chosen = $state<string[]>(untrack(() => disks.filter(d => d.state === 'free').map(d => d.name)))
  let erase = $state<Record<string, string>>({})
  // The first of tank, tank2, tank3… that no pool uses yet.
  let name = $state(untrack(() => { let n = 1; while (taken.includes(n === 1 ? 'tank' : 'tank' + n)) n++; return n === 1 ? 'tank' : 'tank' + n }))
  let custom = $state(false)
  let type = $state(''), layout = $state(''), fs = $state('ext4')
  let encrypt = $state(false), passphrase = $state(''), passphrase2 = $state(''), autoUnlock = $state(true)
  let compression = $state('lz4'), ashift = $state(0), mountpoint = $state('')
  let preview = $state<any>(null), problem = $state(''), busy = $state(false), showSteps = $state(false)

  const typeName: Record<string, string> = { zfs: 'ZFS', btrfs: 'Btrfs', mdraid: 'Linux RAID (mdadm)', lvm: 'LVM', single: 'Single disk' }
  const typeHelp: Record<string, string> = {
    zfs: 'Checksums every block and repairs damage itself; snapshots, compression. The best choice when available.',
    btrfs: 'Checksums, snapshots and compression, built into Linux.',
    mdraid: 'Classic Linux software RAID with ext4 or XFS on top: simple and fast, no checksums.',
    lvm: 'A volume group for block volumes (iSCSI) and file systems.',
    single: 'One disk, one file system: no protection.',
  }
  const types = $derived(['zfs', 'btrfs', 'mdraid', 'lvm', 'single'].filter(x => caps?.[x === 'single' ? 'mdraid' : x] !== false))
  const needsErase = $derived(chosen.filter(n => disks.find(d => d.name === n)?.state === 'data'))
  const eraseOK = $derived(needsErase.every(n => erase[n] === n))

  function request() {
    const r: any = { name, disks: chosen, eraseConfirm: needsErase.filter(n => erase[n] === n) }
    if (custom) {
      if (type) r.type = type
      if (type && layout) r.layout = layout
      if (type === 'mdraid' || type === 'single') r.fs = fs
      if (type === 'zfs') { r.compression = compression; if (ashift) r.ashift = ashift }
      if (mountpoint) r.mountpoint = mountpoint
    }
    if (encrypt) { r.encrypt = true; r.passphrase = passphrase; r.autoUnlock = autoUnlock }
    return r
  }

  let timer: any
  $effect(() => {
    const body = request() // read every input so the preview follows them
    clearTimeout(timer)
    timer = setTimeout(async () => {
      if (!body.disks.length) { preview = null; problem = t('Choose at least one disk.'); return }
      try { preview = await api('POST', '/pools/plan', body); problem = '' }
      catch (e) { problem = errorText(e); if (e instanceof APIError && e.body?.request) preview = { request: e.body.request } }
    }, 300)
  })
  // When the recommendation decides the type and layout, show them in the custom fields.
  $effect(() => {
    const r = preview?.request
    if (r && !custom) { type = r.type; layout = r.layout; if (r.fs) fs = r.fs }
    else if (r && custom && !layout && r.type === type) layout = r.layout
  })

  function toggle(n: string) { chosen = chosen.includes(n) ? chosen.filter(x => x !== n) : [...chosen, n] }
  const passOK = $derived(!encrypt || (passphrase.length >= 12 && passphrase === passphrase2))

  async function create() {
    busy = true
    try { await follow(api('POST', '/pools', request()), oncreated) } catch (e) { problem = errorText(e) } finally { busy = false }
  }
</script>

<Dialog title={t('New pool')} {onclose} wide>
  <h3>{t('1. Disks')}</h3>
  {#if !usable.length}<div class="notice info">{t('There are no unused disks. Disks with the system or in use are never offered.')}</div>{/if}
  <div class="disks">
    {#each usable as d}
      <label class="disk" class:on={chosen.includes(d.name)}>
        <input type="checkbox" checked={chosen.includes(d.name)} onchange={() => toggle(d.name)} />
        <span><strong>{d.name}</strong> · {bytes(d.size)} · {t(d.kind)}<br /><span class="muted">{vendorOf(d)} {d.model || ""} {d.serial}</span>
          {#if d.state === 'data'}<br /><span class="badge b-warn">{t('Has data')}</span> <span class="muted">{d.reason}</span>{/if}</span>
      </label>
    {/each}
  </div>
  {#each needsErase as n}
    <div class="notice warn">
      <strong>{t('Disk {name} is not empty. Everything on it will be erased.', { name: n })}</strong>
      <label>{t('Type {name} to allow erasing it', { name: n })}<input bind:value={erase[n]} autocomplete="off" /></label>
    </div>
  {/each}

  <h3>{t('2. Name')}</h3>
  <input bind:value={name} aria-label={t('Pool name')} />
  <p class="muted small">{t('Lower-case letters, digits and _. The pool appears at {path}.', { path: '/srv/haznedar/' + name })}</p>

  <h3>{t('3. How the disks are combined')}</h3>
  <label class="check"><input type="radio" checked={!custom} onchange={() => (custom = false)} /> <span><strong>{t('Recommended')}</strong> — {t('Haznedar chooses the safest layout for these disks.')}</span></label>
  <label class="check"><input type="radio" checked={custom} onchange={() => (custom = true)} /> <span><strong>{t('Choose myself')}</strong></span></label>
  {#if custom}
    <div class="grid cols-2">
      <label>{t('Type')}<select bind:value={type} onchange={() => (layout = '')}>{#each types as x}<option value={x}>{typeName[x]}</option>{/each}</select>
        <span class="muted small">{t(typeHelp[type] || '')}</span>
        {#if type === 'zfs' && caps?.zfsBuild}<span class="notice warn small">{t('On this system the ZFS module is compiled for the running kernel during setup, which takes several minutes. After a kernel update it must be rebuilt before the pool can be used again.')}</span>{/if}</label>
      <label>{t('Layout')}<select bind:value={layout}>
        {#each Object.entries(preview?.layouts || {}) as [l, min]}<option value={l} disabled={chosen.length < (min as number)}>{l} ({t('{n}+ disks', { n: min as number })})</option>{/each}
      </select></label>
      {#if type === 'mdraid' || type === 'single'}
        <label>{t('File system')}<select bind:value={fs}><option value="ext4">ext4</option><option value="xfs">XFS</option><option value="btrfs">Btrfs</option></select></label>
      {/if}
      {#if type === 'zfs'}
        <label>{t('Compression')}<select bind:value={compression}><option value="lz4">lz4 ({t('recommended')})</option><option value="zstd">zstd</option><option value="off">{t('off')}</option></select></label>
        <label>ashift <span class="muted">({t('0 = detect')})</span><input type="number" min="0" max="16" bind:value={ashift} /></label>
      {/if}
      <label>{t('Mount point')} <span class="muted">({t('optional')})</span><input bind:value={mountpoint} placeholder={'/srv/haznedar/' + name} /></label>
    </div>
  {/if}

  <h3>{t('4. Encryption')}</h3>
  <label class="check"><input type="checkbox" bind:checked={encrypt} /> <span>{t('Encrypt the disks (LUKS2)')}<br /><span class="muted">{t('Protects the data when a disk is stolen or sent for repair.')}</span></span></label>
  {#if encrypt}
    <div class="grid cols-2">
      <label>{t('Passphrase (12+ characters)')}<input type="password" autocomplete="new-password" bind:value={passphrase} /></label>
      <label>{t('Passphrase again')}<input type="password" autocomplete="new-password" bind:value={passphrase2} /></label>
    </div>
    <label class="check"><input type="checkbox" bind:checked={autoUnlock} /> <span>{t('Unlock automatically at boot')}<br /><span class="muted">{t('A key file is kept on the system disk. Turn this off to type the passphrase after every restart: safer if the whole server is stolen.')}</span></span></label>
    <div class="notice warn">{t('Write the passphrase down somewhere safe. Without it the data cannot be recovered.')}</div>
  {/if}

  <h3>{t('Summary')}</h3>
  {#if problem}<div class="notice bad">{problem}</div>{/if}
  {#if preview?.steps}
    <div class="notice ok">
      <strong>{typeName[preview.request.type]} · {preview.request.layout}{preview.request.fs ? ' · ' + preview.request.fs : ''}</strong> —
      {t('about {size} usable', { size: bytes(preview.usable) })}<br />{t(preview.explain)}
    </div>
    <button class="link" onclick={() => (showSteps = !showSteps)}>{showSteps ? t('Hide the steps') : t('What exactly will happen?')}</button>
    {#if showSteps}<ol class="steps">{#each preview.steps as s}<li>{t(s.title)}<div class="mono muted">{s.detail}</div></li>{/each}</ol>{/if}
  {/if}
  <div class="row end">
    <button onclick={onclose}>{t('Cancel')}</button>
    <button class="primary" disabled={busy || !preview?.steps || !!problem || !eraseOK || !passOK} onclick={create}>{t('Create pool')}</button>
  </div>
</Dialog>

<style>
  h3 { margin: 16px 0 6px; } h3:first-child { margin-top: 0; }
  .disks { display: grid; gap: 6px; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); }
  .disk { border: 1px solid var(--line); border-radius: var(--radius-sm); padding: 8px; margin: 0; font-weight: 400; display: flex; gap: 8px; cursor: pointer; }
  .disk.on { border-color: var(--accent); background: var(--panel-2); }
  .small { font-size: 12px; } .steps li { margin: 4px 0; }
  .end { justify-content: flex-end; margin-top: 16px; }
</style>
