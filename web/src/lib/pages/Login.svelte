<script lang="ts">
  import { api, setCSRF, errorText, APIError } from '../api'
  import { t } from '../i18n.svelte'
  let { onsignedin }: { onsignedin: () => void } = $props()
  let user = $state(''), password = $state(''), code = $state('')
  let needsCode = $state(false), busy = $state(false), error = $state('')

  async function submit(e: Event) {
    e.preventDefault()
    busy = true; error = ''
    try {
      const r = await api('POST', '/auth/login', { user, password, code })
      setCSRF(r.csrf)
      onsignedin()
    } catch (err) {
      if (err instanceof APIError && err.body?.needsCode) { needsCode = true; error = code ? errorText(err) : '' }
      else error = errorText(err)
    } finally { busy = false }
  }
</script>

<div class="wrap">
  <form class="panel" onsubmit={submit}>
    <div class="brand"><img src="/favicon.svg" alt="" width="40" height="40" /><h1>Haznedar</h1></div>
    <p class="muted">{t('Sign in with an administrator account of this server.')}</p>
    <label>{t('User name')}<input autocomplete="username" bind:value={user} required /></label>
    <label>{t('Password')}<input type="password" autocomplete="current-password" bind:value={password} required /></label>
    {#if needsCode}
      <label>{t('Code from your authenticator app')}<input inputmode="numeric" autocomplete="one-time-code" bind:value={code} required pattern="[0-9]{'{6}'}" /></label>
    {/if}
    {#if error}<div class="notice bad" role="alert">{error}</div>{/if}
    <button class="primary" disabled={busy}>{busy ? '…' : t('Sign in')}</button>
  </form>
</div>

<style>
  .wrap { min-height: 100vh; display: grid; place-items: center; padding: 20px; }
  form { width: min(380px, 100%); display: grid; gap: 12px; }
  .brand { display: flex; align-items: center; gap: 10px; } .brand h1 { margin: 0; }
  label { display: grid; gap: 4px; }
</style>
