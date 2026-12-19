<script lang="ts">
  import { api, list, bytes, errorText } from '../api'
  import { t } from '../i18n.svelte'
  // lsblk reports PCI vendor ids (0x1af4) for virtual disks: not a name anyone knows.
  const vendorOf = (d: any) => (d.vendor && !/^0x[0-9a-f]+$/i.test(d.vendor) ? d.vendor : '')
  import { follow } from '../jobs.svelte'
  import Health from '../components/Health.svelte'
  import Dialog from '../components/Dialog.svelte'
  import PoolWizard from '../components/PoolWizard.svelte'
  import PoolDisks from '../components/PoolDisks.svelte'
  import Adopt from '../components/Adopt.svelte'
  import Quotas from '../components/Quotas.svelte'
  let { system }: { system: any } = $props()

  let pools = $state<any[]>([]), disks = $state<any[]>([]), error = $state('')
  let changing = $state<any>(null), adopting = $state(false), quotas = $state(false), grewMsg = $state('')
  async function grow(p: any) {
    grewMsg = ''
    try { const r = await api('POST', `/pools/${p.name}/grow`); grewMsg = r.grew ? t('Pool {name} now uses all of its disks’ space.', { name: p.name }) : t('There was no unused space to add.'); load() }
    catch (e) { error = errorText(e) }
  }
  async function mountDegraded(p: any) {
    if (!window.confirm(t('Mount {name} with a disk missing? Replace the disk soon after: one more failure loses the data.', { name: p.name }))) return
    try { await api('POST', `/pools/${p.name}/mount-degraded`); load() }
    catch (e) { error = errorText(e) }
  }
  let wizard = $state(false), removing = $state<any>(null), smart = $state<any>(null)

  async function load() {
    try {
      const [p, d] = await Promise.all([api('GET', '/pools'), api('GET', '/disks')])
      pools = list(p); disks = list(d); error = ''
    } catch (e) { error = errorText(e) }
  }
  load()

  // Remove dialog
  let destroy = $state(false), confirm = $state('')
  function startRemove(p: any) { removing = p; destroy = false; confirm = '' }
  async function remove() {
    const p = removing; removing = null
    const q = destroy ? `?destroy=1&confirm=${encodeURIComponent(confirm)}` : ''
    try { await follow(api('DELETE', '/pools/' + p.name + q), load) } catch (e) { error = errorText(e) }
  }

  async function openSmart(d: any) {
    smart = { disk: d, loading: true }
    try { smart = { disk: d, health: await api('GET', `/disks/${d.name}/smart`) } } catch (e) { smart = { disk: d, error: errorText(e) } }
  }
  let testMsg = $state('')
  async function selfTest(kind: string) {
    testMsg = ''
    try { await api('POST', `/disks/${smart.disk.name}/selftest`, { kind }); testMsg = t('The test runs inside the disk; check back later for the result.') }
    catch (e) { testMsg = errorText(e) }
  }
  const typeName: Record<string, string> = { zfs: 'ZFS', btrfs: 'Btrfs', mdraid: 'Linux RAID', lvm: 'LVM', single: 'Single disk' }
</script>

<div class="page">
  <div class="page-head"><h1>{t('Storage')}</h1><span class="spacer"></span>
    <button onclick={() => (quotas = true)} disabled={!pools.length}>{t('Quotas')}</button>
    <button onclick={() => (adopting = true)}>{t('Adopt existing…')}</button>
    <button class="primary" onclick={() => (wizard = true)} disabled={!disks.some(d => d.state === 'free' || d.state === 'data')}>{t('New pool')}</button></div>
  {#if error}<div class="notice bad">{error}</div>{/if}
  {#if grewMsg}<div class="notice ok">{grewMsg}</div>{/if}

  <section class="panel">
    <h2>{t('Pools')}</h2>
    {#each pools as p}
      <article class="pool">
        <div class="row">
          <h3>{p.name}</h3><Health status={p.health} />
          <span class="badge b-muted">{typeName[p.type] || p.type} · {p.layout}{p.fs && p.fs !== p.type ? ' · ' + p.fs : ''}</span>
          {#if p.encrypted}<span class="badge b-info">🔒 {t('Encrypted')}</span>{/if}
          {#if p.adopted}<span class="badge b-muted">{t('Adopted')}</span>{/if}
          <span class="spacer"></span>
          {#if p.type !== 'single'}<button onclick={() => (changing = p)}>{t('Disks…')}</button>{/if}
          {#if p.type === 'btrfs' && p.health === 'unavailable' && (p.members || []).some((m: any) => m.state === 'missing')}<button class="danger" onclick={() => mountDegraded(p)}>{t('Mount degraded')}</button>{/if}
          <button onclick={() => grow(p)} title={t('Use space added to the disks, after they were replaced by bigger ones or grown')}>{t('Grow')}</button>
          <button class="danger" onclick={() => startRemove(p)}>{t('Remove…')}</button>
        </div>
        <div class="row muted"><span>{t('{used} used of {size}', { used: bytes(p.used), size: bytes(p.size) })}</span><span>·</span><span class="mono">{p.mountpoint}</span>
          {#if p.activity}<span class="badge b-info">{p.activity}</span>{/if}</div>
        <div class="bar" class:warn={p.size && p.used / p.size > 0.85} role="meter" aria-valuemin="0" aria-valuemax={p.size} aria-valuenow={p.used} aria-valuetext={t('{used} used of {size}', { used: bytes(p.used), size: bytes(p.size) })} aria-label={p.name}><i style="width:{p.size ? Math.min(100, p.used / p.size * 100) : 0}%"></i></div>
        {#each p.problems || [] as pr}<div class="notice warn">{pr}</div>{/each}
        <details><summary>{t('Disks and details')}</summary>
          <table><thead><tr><th>{t('Disk')}</th><th>{t('Role')}</th><th>{t('State')}</th></tr></thead>
            <tbody>{#each p.members || [] as m}<tr><td class="mono">{m.path}</td><td class="muted">{m.group || ''} {m.class && m.class !== 'data' ? t(m.class) : ''}</td><td><Health status={m.state} /></td></tr>{/each}</tbody></table>
          {#if p.detail}<pre class="mono detail">{p.detail}</pre>{/if}
        </details>
      </article>
    {:else}
      <p class="muted">{t('No pools yet. A pool joins one or more disks into one storage space, with protection against disk failure when there are two or more.')}</p>
    {/each}
  </section>

  <section class="panel">
    <h2>{t('Disks')}</h2>
    <div class="scroll"><table>
      <thead><tr><th>{t('Disk')}</th><th>{t('Model')}</th><th>{t('Size')}</th><th>{t('Type')}</th><th>{t('Use')}</th><th>{t('Health')}</th><th></th></tr></thead>
      <tbody>
        {#each disks as d}
          <tr>
            <td><strong>{d.name}</strong><div class="muted mono small">{d.serial}</div></td>
            <td>{vendorOf(d)} {d.model || ""}</td><td>{bytes(d.size)}</td><td>{t(d.kind)}{d.transport ? ' · ' + d.transport : ''}</td>
            <td>{#if d.pool}<span class="badge">{t('In pool {name}', { name: d.pool })}</span>{:else}<Health status={d.state} />{/if}{#if !d.pool && d.reason}<div class="muted small">{d.reason}</div>{/if}</td>
            <td>{#if d.health?.available}<Health status={d.health.status} />{#if d.health.temperature} <span class="muted">{d.health.temperature} °C</span>{/if}{:else}<span class="muted small">{t('no SMART')}</span>{/if}</td>
            <td><button class="link" onclick={() => openSmart(d)}>{t('Details')}</button></td>
          </tr>
        {/each}
      </tbody>
    </table></div>
  </section>
</div>

{#if wizard}
  <PoolWizard {disks} caps={system?.pools} taken={pools.map(p => p.name)} onclose={() => (wizard = false)} oncreated={() => { wizard = false; load() }} />
{/if}

{#if changing}<PoolDisks pool={changing} {disks} onclose={() => (changing = null)} ondone={load} />{/if}
{#if adopting}<Adopt onclose={() => (adopting = false)} ondone={load} />{/if}
{#if quotas}<Quotas onclose={() => (quotas = false)} />{/if}

{#if removing}
  <Dialog title={t('Remove pool {name}', { name: removing.name })} onclose={() => (removing = null)}>
    <label class="check"><input type="radio" name="how" checked={!destroy} onchange={() => (destroy = false)} />
      <span><strong>{t('Stop using it, keep the data')}</strong><br /><span class="muted">{t('The pool is unmounted and Haznedar forgets it. The disks keep everything; the pool can be adopted again later.')}</span></span></label>
    <label class="check"><input type="radio" name="how" checked={destroy} disabled={removing.adopted} onchange={() => (destroy = true)} />
      <span><strong>{t('Destroy it and erase the data')}</strong><br /><span class="muted">{t('Everything on the pool is lost for good. The disks become free.')}</span></span></label>
    {#if destroy}
      <label>{t('Type {name} to confirm', { name: removing.name })}<input bind:value={confirm} autocomplete="off" /></label>
    {/if}
    <div class="row end"><button onclick={() => (removing = null)}>{t('Cancel')}</button>
      <button class={destroy ? 'danger solid' : 'primary'} disabled={destroy && confirm !== removing.name} onclick={remove}>{destroy ? t('Destroy') : t('Remove')}</button></div>
  </Dialog>
{/if}

{#if smart}
  <Dialog title={t('Disk {name}', { name: smart.disk.name })} onclose={() => { smart = null; testMsg = '' }} wide>
    <dl>
      <dt>{t('Model')}</dt><dd>{vendorOf(smart.disk)} {smart.disk.model || ""}</dd>
      <dt>{t('Serial')}</dt><dd class="mono">{smart.disk.serial}</dd>
      <dt>{t('Size')}</dt><dd>{bytes(smart.disk.size)}</dd>
      <dt>{t('Stable path')}</dt><dd class="mono">{smart.disk.byId || smart.disk.path}</dd>
    </dl>
    {#if smart.loading}<p class="muted">…</p>
    {:else if smart.error}<div class="notice bad">{smart.error}</div>
    {:else if !smart.health.available}<div class="notice info">{t('This disk does not report SMART health (virtual disks and some USB adapters do not).')}</div>
    {:else}
      <h3>{t('Health')} <Health status={smart.health.status} /></h3>
      {#each smart.health.problems || [] as pr}<div class="notice warn">{pr}</div>{/each}
      <dl>
        {#if smart.health.temperature}<dt>{t('Temperature')}</dt><dd>{smart.health.temperature} °C</dd>{/if}
        {#if smart.health.powerOnHours}<dt>{t('Powered on')}</dt><dd>{t('{n} hours', { n: smart.health.powerOnHours })}</dd>{/if}
        {#if smart.health.wearPercent}<dt>{t('Wear')}</dt><dd>{smart.health.wearPercent}%</dd>{/if}
        <dt>{t('Reallocated sectors')}</dt><dd>{smart.health.reallocated || 0}</dd>
        <dt>{t('Pending sectors')}</dt><dd>{smart.health.pending || 0}</dd>
      </dl>
      <div class="row"><button onclick={() => selfTest('short')}>{t('Run a short test')}</button><button onclick={() => selfTest('long')}>{t('Run a long test')}</button></div>
      {#if testMsg}<div class="notice info">{testMsg}</div>{/if}
      {#if smart.health.raw}<details><summary>{t('Everything the disk reports')}</summary><pre class="mono detail">{JSON.stringify(smart.health.raw, null, 2)}</pre></details>{/if}
    {/if}
  </Dialog>
{/if}

<style>
  .pool { border-top: 1px solid var(--line); padding: 12px 0; } .pool:first-of-type { border-top: 0; padding-top: 0; }
  .pool h3 { margin: 0; font-size: 16px; } .bar { margin: 6px 0; }
  .detail { white-space: pre-wrap; background: var(--panel-2); padding: 10px; border-radius: var(--radius-sm); max-height: 320px; overflow: auto; }
  .scroll { overflow-x: auto; } .small { font-size: 12px; }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 4px 14px; } dt { color: var(--muted); } dd { margin: 0; }
  .end { justify-content: flex-end; margin-top: 14px; }
</style>
