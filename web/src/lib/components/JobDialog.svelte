<script lang="ts">
  import Dialog from './Dialog.svelte'
  import { watching } from '../jobs.svelte'
  import { t } from '../i18n.svelte'

  const job = $derived(watching.job)
  function stepState(i: number): string {
    const evs = (job?.events || []).filter(e => e.step === i + 1)
    return evs.length ? evs[evs.length - 1].status : 'waiting'
  }
  function message(i: number): string {
    const evs = (job?.events || []).filter(e => e.step === i + 1 && e.message)
    return evs.length ? evs[evs.length - 1].message || '' : ''
  }
  const icon: Record<string, string> = { waiting: '○', running: '◌', done: '✓', failed: '✗', 'rolled-back': '↺' }
  let expert = $state(false)
</script>

{#if job}
  <Dialog title={job.title} onclose={() => { if (job.status !== 'running') watching.job = null }}>
    <ol class="steps">
      {#each job.steps as s, i}
        <li class={stepState(i)}>
          <span class="icon" aria-hidden="true">{icon[stepState(i)]}</span>
          <div>
            <div>{t(s.title)}</div>
            {#if expert && s.detail}<div class="mono muted">{s.detail}</div>{/if}
            {#if message(i)}<div class="msg">{message(i)}</div>{/if}
            {#if stepState(i) === 'rolled-back'}<div class="muted small">{t('undone')}</div>{/if}
          </div>
        </li>
      {/each}
    </ol>
    {#if job.status === 'running'}
      <p class="muted">{t('Working… you can close this window once it has finished.')}</p>
    {:else if job.result?.ok}
      <div class="notice ok">✓ {t('Done.')}</div>
      {#each job.result?.notes || [] as n}<div class="notice info">{n}</div>{/each}
    {:else}
      <div class="notice bad">
        <strong>{t('It did not work, and nothing was changed.')}</strong>
        <div>{job.result?.error}</div>
        {#if job.result?.rollbackErrors?.length}
          <p>{t('Some changes could not be undone; they stay recorded and are undone on the next try or on uninstall:')}</p>
          <ul>{#each job.result.rollbackErrors as e}<li>{e}</li>{/each}</ul>
        {/if}
      </div>
    {/if}
    <div class="row"><label class="check"><input type="checkbox" bind:checked={expert} /> {t('Show the exact commands and files')}</label>
      <span class="spacer"></span>
      <button class="primary" disabled={job.status === 'running'} onclick={() => (watching.job = null)}>{t('Close')}</button></div>
  </Dialog>
{/if}

<style>
  .steps { list-style: none; padding: 0; margin: 0 0 12px; }
  .steps li { display: flex; gap: 10px; padding: 6px 0; border-bottom: 1px dashed var(--line); }
  .icon { width: 18px; text-align: center; font-weight: 700; }
  li.done .icon { color: var(--ok); } li.failed .icon { color: var(--bad); } li.running .icon { color: var(--info); }
  li.waiting { color: var(--muted); } li.rolled-back .icon { color: var(--warn); }
  .msg { color: var(--bad); font-size: 13px; } .small { font-size: 12px; }
</style>
