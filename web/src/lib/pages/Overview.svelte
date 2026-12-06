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
  const steps = $derived([
    { done: pools.length > 0, text: t('Create a storage pool from your disks'), href: '#/storage' },
    { done: users.length > 0, text: t('Add the people who will use the shares'), href: '#/users' },
    { done: shares.length > 0, text: t('Create a shared folder'), href: '#/shares' },
  ])
</script>

<div class="page">
<h1>{t('Overview')}</h1>
{#if loaded}
  {#if steps.some(s => !s.done)}
    <section class="panel">
      <h2>{t('Getting started')}</h2>
      <ol class="todo">{#each steps as s}<li class:done={s.done}>{s.done ? '✓' : '○'} <a href={s.href}>{s.text}</a></li>{/each}</ol>
    </section>
  {/if}

  <section class="panel">
    <h2>{t('Health')}</h2>
    {#if problems.length}{#each problems as p}<div class="notice warn">{p}</div>{/each}
    {:else}<div class="notice ok">✓ {t('Everything looks healthy.')}</div>{/if}
  </section>

  <div class="grid cols-3">
    <section class="panel">
      <h2>{t('Pools')}</h2>
      {#each pools as p}
        <div class="row"><strong>{p.name}</strong><Health status={p.health} /><span class="spacer"></span><span class="muted">{bytes(p.used)} / {bytes(p.size)}</span></div>
        <div class="bar" class:warn={p.size && p.used / p.size > 0.85} role="meter" aria-valuemin="0" aria-valuemax={p.size} aria-valuenow={p.used} aria-label={p.name}><i style="width:{p.size ? Math.min(100, p.used / p.size * 100) : 0}%"></i></div>
      {:else}<p class="muted">{t('No pools yet.')}</p>{/each}
    </section>
    <section class="panel">
      <h2>{t('Disks')}</h2>
      <p>{t('{n} disks, {free} free.', { n: disks.length, free: disks.filter(d => d.state === 'free').length })}</p>
      <h2>{t('Shares')}</h2>
      <p>{t('{n} shared folders.', { n: shares.length })}</p>
    </section>
    <section class="panel">
      <h2>{t('This server')}</h2>
      <dl>
        <dt>{t('Name')}</dt><dd>{system?.hostname}</dd>
        <dt>{t('System')}</dt><dd>{system?.host?.os?.pretty}</dd>
        <dt>{t('Kernel')}</dt><dd>{system?.host?.kernel}</dd>
        <dt>{t('Haznedar')}</dt><dd>{system?.version}</dd>
      </dl>
    </section>
  </div>
{/if}
</div>

<style>
  .todo { list-style: none; padding: 0; margin: 0; display: grid; gap: 6px; } .todo li.done { color: var(--muted); } .todo li.done a { color: inherit; text-decoration: line-through; }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 4px 14px; margin: 0; } dt { color: var(--muted); } dd { margin: 0; }
  .bar { margin: 4px 0 12px; }
</style>
