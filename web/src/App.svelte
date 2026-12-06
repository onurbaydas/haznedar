<script lang="ts">
  import { api, setCSRF } from './lib/api'
  import { route, go } from './lib/router.svelte'
  import { t, lang, setLang, languages } from './lib/i18n.svelte'
  import JobDialog from './lib/components/JobDialog.svelte'
  import Login from './lib/pages/Login.svelte'
  import Overview from './lib/pages/Overview.svelte'
  import Storage from './lib/pages/Storage.svelte'
  import Shares from './lib/pages/Shares.svelte'
  import Users from './lib/pages/Users.svelte'
  import Activity from './lib/pages/Activity.svelte'
  import Settings from './lib/pages/Settings.svelte'

  let user = $state<string | null>(null)
  let checked = $state(false)
  let system = $state<any>(null)

  async function whoami() {
    try {
      const me = await api('GET', '/auth/me')
      user = me.user
      if (me.csrf) setCSRF(me.csrf)
      system = await api('GET', '/system')
    } catch { user = null }
    checked = true
  }
  whoami()
  window.addEventListener('hz-signed-out', () => { user = null })

  async function logout() { await api('POST', '/auth/logout'); user = null }
  function theme() {
    const d = document.documentElement
    d.dataset.theme = d.dataset.theme === 'dark' ? 'light' : 'dark'
    localStorage.setItem('hz-theme', d.dataset.theme)
  }
  const nav = [
    { path: '/', label: 'Overview', icon: '◉' },
    { path: '/storage', label: 'Storage', icon: '▤' },
    { path: '/shares', label: 'Shares', icon: '⇄' },
    { path: '/users', label: 'Users', icon: '☺' },
    { path: '/activity', label: 'Activity', icon: '≡' },
    { path: '/settings', label: 'Settings', icon: '⚙' },
  ]
  const section = $derived('/' + (route.path.split('/')[1] || ''))
</script>

{#if !checked}
  <div class="loading">…</div>
{:else if !user}
  <Login onsignedin={whoami} />
{:else}
  <div class="shell">
    <nav aria-label={t('Main')}>
      <div class="brand"><img src="/favicon.svg" alt="" width="28" height="28" /> <strong>Haznedar</strong></div>
      {#each nav as n}
        <a href={'#' + n.path} class:active={section === n.path} aria-current={section === n.path ? 'page' : undefined}><span aria-hidden="true">{n.icon}</span> {t(n.label)}</a>
      {/each}
      <div class="spacer"></div>
      <div class="foot">
        <div class="muted">{system?.hostname}</div>
        <div class="muted small">{system?.host?.os?.pretty}</div>
        <div class="row small">
          <select aria-label={t('Language')} value={lang.id} onchange={(e) => setLang((e.target as HTMLSelectElement).value)}>
            {#each languages as l}<option value={l.id}>{l.name}</option>{/each}
          </select>
          <button onclick={theme} aria-label={t('Light or dark')}>◐</button>
        </div>
        <div class="row small"><span>{user}</span><span class="spacer"></span><button class="link" onclick={logout}>{t('Sign out')}</button></div>
      </div>
    </nav>
    <main>
      {#if section === '/'}<Overview {system} />
      {:else if section === '/storage'}<Storage {system} />
      {:else if section === '/shares'}<Shares />
      {:else if section === '/users'}<Users />
      {:else if section === '/activity'}<Activity />
      {:else if section === '/settings'}<Settings {system} />
      {:else}<p>{t('Page not found.')} <button class="link" onclick={() => go('/')}>{t('Overview')}</button></p>{/if}
    </main>
  </div>
  <JobDialog />
{/if}

<style>
  .loading { display: grid; place-items: center; height: 100vh; color: var(--muted); }
  .shell { display: grid; grid-template-columns: 220px 1fr; min-height: 100vh; }
  nav { background: var(--panel); border-right: 1px solid var(--line); padding: 14px 10px; display: flex; flex-direction: column; gap: 2px; position: sticky; top: 0; height: 100vh; }
  .brand { display: flex; align-items: center; gap: 8px; font-size: 17px; padding: 4px 8px 14px; }
  nav a { padding: 8px 10px; border-radius: var(--radius-sm); color: var(--text); text-decoration: none; display: flex; gap: 10px; }
  nav a:hover { background: var(--panel-2); } nav a.active { background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .spacer { flex: 1; } .foot { display: grid; gap: 6px; padding: 8px; border-top: 1px solid var(--line); }
  .small { font-size: 12px; } .foot select { padding: 3px 6px; width: auto; } .foot button { padding: 3px 8px; }
  main { padding: 22px 26px; max-width: 1280px; width: 100%; }
  @media (max-width: 760px) { .shell { grid-template-columns: 1fr; } nav { position: static; height: auto; flex-direction: row; flex-wrap: wrap; } .foot, .brand { display: none; } }
</style>
