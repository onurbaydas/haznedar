<script lang="ts">
  import { api, list, bytes } from '../api'
  import { t } from '../i18n.svelte'
  import Health from '../components/Health.svelte'
  let { system }: { system: any } = $props()
  let pools = $state<any[]>([]), disks = $state<any[]>([]), shares = $state<any[]>([]), users = $state<any[]>([])
  let loaded = $state(false)

  async function load() {
    const [p, d, s, u] = await Promise.allSettled([api('GET', '/pools'), api('GET', '/disks'), api('GET', '/shares'), api('GET', '/users')])
    if (p.status === 'fulfilled') pools = list(p.value)
    if (d.status === 'fulfilled') disks = list(d.value)
    if (s.status === 'fulfilled') shares = list(s.value)
    if (u.status === 'fulfilled') users = list(u.value.users).filter((x: any) => !x.system)
    loaded = true
  }
  load()

  const problems = $derived([
    ...pools.filter(p => p.health !== 'online').map(p => t('Pool {name} is {state}.', { name: p.name, state: t(p.health) })),
    ...disks.filter(d => d.health?.status === 'warning' || d.health?.status === 'failing')
      .map(d => t('Disk {name} ({model}): {problem}', { name: d.name, model: d.model || '', problem: (d.health.problems || []).join(' ') })),
    ...pools.filter(p => p.size > 0 && p.used / p.size > 0.85).map(p => t('Pool {name} is {pct}% full.', { name: p.name, pct: Math.round(p.used / p.size * 100) })),
  ])
  const total = $derived(pools.reduce((n, p) => n + (p.size || 0), 0))
  const used = $derived(pools.reduce((n, p) => n + (p.used || 0), 0))
  const steps = $derived([
    { done: pools.length > 0, text: t('Create a storage pool from your disks'), href: '#/storage' },
    { done: users.length > 0, text: t('Add the people who will use the shares'), href: '#/users' },
    { done: shares.length > 0, text: t('Create a shared folder'), href: '#/shares' },
  ])
</script>

<div class="page">
  <div class="page-head"><div><h1>{t('Overview')}</h1><p>{system?.hostname} · {system?.host?.os?.pretty}</p></div></div>
  {#if loaded}
    <section class="tiles">
      <div class="tile"><span class="k">{t('Capacity')}</span><span class="v">{bytes(total)}</span>
        <div class="bar" class:warn={total && used / total > 0.85} role="meter" aria-valuemin="0" aria-valuemax={total} aria-valuenow={used} aria-valuetext={t('{used} used of {size}', { used: bytes(used), size: bytes(total) })} aria-label={t('Capacity')}><i style="width:{total ? Math.min(100, used / total * 100) : 0}%"></i></div>
        <span class="s">{t('{used} used', { used: bytes(used) })}</span></div>
      <div class="tile"><span class="k">{t('Pools')}</span><span class="v">{pools.length}</span><span class="s">{pools.filter(p => p.health === 'online').length} {t('healthy')}</span></div>
      <div class="tile"><span class="k">{t('Disks')}</span><span class="v">{disks.length}</span><span class="s">{t('{n} free', { n: disks.filter(d => d.state === 'free').length })}</span></div>
      <div class="tile"><span class="k">{t('Shares')}</span><span class="v">{shares.length}</span><span class="s">{t('{n} users', { n: users.length })}</span></div>
    </section>

    {#if steps.some(s => !s.done)}
      <section class="panel start">
        <h2>{t('Getting started')}</h2>
        <ol>{#each steps as s, i}<li class:done={s.done}><span class="num">{s.done ? '✓' : i + 1}</span><a href={s.href}>{s.text}</a></li>{/each}</ol>
      </section>
    {/if}

    <div class="grid cols-2">
      <section class="panel">
        <h2>{t('Health')}</h2>
        {#if problems.length}{#each problems as p}<div class="notice warn">{p}</div>{/each}<p class="small"><a href="#/monitoring">{t('Alerts and maintenance')}</a></p>
        {:else}<div class="healthy"><span class="ring" aria-hidden="true"></span><div><strong>{t('Everything looks healthy.')}</strong><div class="muted">{t('Pools, disks and capacity are also checked every few minutes in the background.')} <a href="#/monitoring">{t('Alerts and maintenance')}</a></div></div></div>{/if}
      </section>
      <section class="panel">
        <h2>{t('Pools')}</h2>
        {#each pools as p}
          <div class="pool">
            <div class="row"><strong>{p.name}</strong><Health status={p.health} /><span class="spacer"></span><span class="muted tnum">{bytes(p.used)} / {bytes(p.size)}</span></div>
            <div class="bar" class:warn={p.size && p.used / p.size > 0.85} role="meter" aria-valuemin="0" aria-valuemax={p.size} aria-valuenow={p.used} aria-label={p.name}><i style="width:{p.size ? Math.min(100, p.used / p.size * 100) : 0}%"></i></div>
          </div>
        {:else}<p class="muted">{t('No pools yet.')} <a href="#/storage">{t('Create a storage pool from your disks')}</a></p>{/each}
      </section>
    </div>

    <section class="panel">
      <h2>{t('This server')}</h2>
      <dl>
        <dt>{t('Name')}</dt><dd>{system?.hostname}</dd>
        <dt>{t('System')}</dt><dd>{system?.host?.os?.pretty}</dd>
        <dt>{t('Kernel')}</dt><dd class="mono">{system?.host?.kernel}</dd>
        <dt>Haznedar</dt><dd>{system?.version}</dd>
      </dl>
    </section>
  {/if}
</div>

<style>
  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(210px, 1fr)); gap: 1px; background: var(--line); border: 1px solid var(--line); }
  .tile { background: var(--panel); padding: 18px 20px; display: grid; gap: 6px; align-content: start; }
  .k { font-size: 12px; color: var(--muted); text-transform: uppercase; letter-spacing: .05em; font-weight: 600; }
  .v { font: 600 30px/1.1 var(--display); letter-spacing: -.02em; font-variant-numeric: tabular-nums; }
  .s { font-size: 12.5px; color: var(--muted); }
  .start ol { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 10px; }
  .start li { display: flex; gap: 12px; align-items: center; padding: 12px 14px; border: 1px solid var(--line); }
  .start li.done { color: var(--muted); } .start li.done a { color: inherit; }
  .num { width: 24px; height: 24px; display: grid; place-items: center; background: var(--accent); color: var(--accent-ink); font-weight: 600; font-size: 12px; flex: none; }
  li.done .num { background: var(--panel-2); color: var(--ok); }
  .healthy { display: flex; gap: 14px; align-items: center; }
  .ring { width: 14px; height: 14px; background: var(--ok); box-shadow: 0 0 0 5px var(--ok-bg); flex: none; margin: 0 4px; }
  .pool { padding: 8px 0 12px; } .pool .bar { margin-top: 8px; } .tnum { font-variant-numeric: tabular-nums; }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: 8px 24px; margin: 0; } dt { color: var(--muted); } dd { margin: 0; }
</style>
