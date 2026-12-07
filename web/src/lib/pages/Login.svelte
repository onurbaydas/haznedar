<script lang="ts">
  import { api, setCSRF, errorText, APIError } from '../api'
  import { t } from '../i18n.svelte'
  import Logo from '../components/Logo.svelte'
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
  <aside>
    <div class="mark"><Logo size={56} /></div>
    <h1>Haznedar</h1>
    <p>{t('Storage for the Linux you already run.')}</p>
    <ul>
      <li>{t('Disks, pools and shares in one place')}</li>
      <li>{t('Every change recorded, every change undoable')}</li>
      <li>{t('Your data is never touched by an uninstall')}</li>
    </ul>
  </aside>
  <form onsubmit={submit}>
    <h2>{t('Sign in')}</h2>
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
  .wrap { min-height: 100vh; display: grid; grid-template-columns: minmax(320px, 5fr) 7fr; }
  aside { background: var(--smoke); color: var(--smoke-text); padding: 64px 56px; display: flex; flex-direction: column; justify-content: center; gap: 14px;
    background-image: linear-gradient(90deg, rgba(255,255,255,.035) 1px, transparent 1px), linear-gradient(rgba(255,255,255,.035) 1px, transparent 1px); background-size: 32px 32px; }
  aside h1 { color: #fff; font-size: 40px; letter-spacing: -.03em; }
  aside p { color: var(--smoke-muted); font-size: 17px; max-width: 26ch; }
  aside ul { list-style: none; padding: 0; margin: 18px 0 0; display: grid; gap: 10px; color: var(--smoke-text); }
  aside li { display: flex; gap: 10px; align-items: baseline; font-size: 14px; }
  aside li::before { content: ""; width: 6px; height: 6px; background: var(--accent-bright); flex: none; transform: translateY(-2px); }
  .mark { --logo-bg: #2c3236; margin-bottom: 8px; }
  form { align-self: center; justify-self: center; width: min(380px, 100% - 48px); display: grid; gap: 2px; padding: 40px 0; }
  form h2 { font-size: 24px; letter-spacing: -.02em; margin: 0 0 2px; }
  form button { margin-top: 18px; height: 38px; justify-content: center; font-size: 14px; }
  form input { height: 38px; }
  @media (max-width: 820px) { .wrap { grid-template-columns: 1fr; } aside { padding: 36px 28px; } aside ul { display: none; } }
</style>
