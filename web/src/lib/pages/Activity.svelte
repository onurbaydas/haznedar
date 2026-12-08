<script lang="ts">
  import { api, list, when, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { watching } from '../jobs.svelte'
  import Health from '../components/Health.svelte'

  let tab = $state('jobs'), jobs = $state<any[]>([]), ledger = $state<any[]>([]), commands = $state<string[]>([]), audit = $state<any[]>([]), error = $state('')
  async function load() {
    try {
      if (tab === 'jobs') jobs = list(await api('GET', '/jobs'))
      if (tab === 'ledger') ledger = list(await api('GET', '/ledger'))
      if (tab === 'audit') audit = list(await api('GET', '/audit'))
      if (tab === 'commands') commands = list(await api('GET', '/commands'))
      error = ''
    } catch (e) { error = errorText(e) }
  }
  $effect(() => { void tab; load() })

  const owners = $derived(Object.entries(ledger.reduce((m: Record<string, any[]>, r) => { (m[r.owner] ||= []).push(r); return m }, {})))
  function status(j: any) { return j.status === 'running' ? 'running' : j.result?.ok ? 'done' : 'failed' }
</script>

<div class="page">
  <div class="page-head"><h1>{t('Activity')}</h1><span class="spacer"></span><button onclick={load}>{t('Refresh')}</button></div>
  <div class="tabs" role="tablist">
    <button role="tab" aria-selected={tab === 'jobs'} class:on={tab === 'jobs'} onclick={() => (tab = 'jobs')}>{t('What was done')}</button>
    <button role="tab" aria-selected={tab === 'ledger'} class:on={tab === 'ledger'} onclick={() => (tab = 'ledger')}>{t('Changes to the system')}</button>
    <button role="tab" aria-selected={tab === 'audit'} class:on={tab === 'audit'} onclick={() => (tab = 'audit')}>{t('Who did what')}</button>
    <button role="tab" aria-selected={tab === 'commands'} class:on={tab === 'commands'} onclick={() => (tab = 'commands')}>{t('Commands')}</button>
  </div>
  {#if error}<div class="notice bad">{error}</div>{/if}

  <section class="panel">
    {#if tab === 'jobs'}
      <table><thead><tr><th>{t('When')}</th><th>{t('What')}</th><th>{t('By')}</th><th>{t('Result')}</th></tr></thead>
        <tbody>{#each jobs as j}
          <tr><td>{when(j.start)}</td><td><button class="link" onclick={() => (watching.job = j)}>{t(j.title)}</button>
            {#if j.result?.error}<div class="muted small">{j.result.error}</div>{/if}</td><td>{j.user}</td><td><Health status={status(j)} /></td></tr>
        {:else}<tr><td colspan="4" class="muted">{t('Nothing yet.')}</td></tr>{/each}</tbody></table>
    {:else if tab === 'ledger'}
      <p class="muted">{t('Every change Haznedar has made to this server, grouped by what it belongs to. Uninstalling undoes all of them except your data.')}</p>
      {#each owners as [owner, recs]}
        <details><summary>{owner} <span class="muted">({recs.length})</span></summary>
          <table><tbody>{#each recs as r}
            <tr><td><span class="badge b-muted">{r.kind}</span></td><td>{r.title}{#if r.key} <span class="mono muted">{r.key}</span>{/if}</td>
              <td>{#if r.keep}<span class="badge b-info">{t('kept on uninstall')}</span>{/if}{#if r.pending}<span class="badge b-warn">{t('unfinished')}</span>{/if}</td><td class="muted small">{when(r.time)}</td></tr>
          {/each}</tbody></table>
        </details>
      {:else}<p class="muted">{t('Haznedar has not changed anything on this server yet.')}</p>{/each}
    {:else if tab === 'audit'}
      <div class="row"><p class="muted">{t('Sign-ins, refused sign-ins and every change made through the web interface, the API or the command line.')}</p><span class="spacer"></span>
        <a href="/api/v1/audit?format=csv" download>{t('Download as CSV')}</a></div>
      <table><thead><tr><th>{t('When')}</th><th>{t('Who')}</th><th>{t('From')}</th><th>{t('What')}</th><th>{t('Result')}</th></tr></thead>
        <tbody>{#each audit as a}
          <tr><td class="nowrap">{when(a.time)}</td><td>{a.user}</td><td class="muted small">{a.from}</td><td class="mono small">{a.action}{#if a.detail} <span class="muted">{a.detail}</span>{/if}</td>
            <td>{#if a.status}<span class="badge {a.status < 400 ? 'b-ok' : 'b-bad'}">{a.status}</span>{/if}</td></tr>
        {:else}<tr><td colspan="5" class="muted">{t('Nothing yet.')}</td></tr>{/each}</tbody></table>
    {:else}
      <p class="muted">{t('The latest commands Haznedar ran, newest last. Passwords are never shown.')}</p>
      <pre class="mono log">{commands.join('\n') || t('Nothing yet.')}</pre>
    {/if}
  </section>
</div>

<style>
  .tabs { display: flex; gap: 0; border-bottom: 1px solid var(--line); }
  .tabs button { border: 0; background: none; height: 38px; padding: 0 16px; color: var(--muted); position: relative; }
  .tabs button:hover:not(:disabled) { color: var(--text); }
  .tabs .on { color: var(--text); } .tabs .on::after { content: ''; position: absolute; left: 16px; right: 16px; bottom: -1px; height: 2px; background: var(--accent); }
  .small { font-size: 12px; } .nowrap { white-space: nowrap; } .log { white-space: pre-wrap; background: var(--panel-2); padding: 10px; border-radius: var(--radius-sm); max-height: 60vh; overflow: auto; margin: 0; }
</style>
