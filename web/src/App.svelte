<script lang="ts">
  import { api, setCSRF } from './lib/api'
  import { route, go } from './lib/router.svelte'
  import { t, lang, setLang, languages } from './lib/i18n.svelte'
  import JobDialog from './lib/components/JobDialog.svelte'
  import Logo from './lib/components/Logo.svelte'
  import Login from './lib/pages/Login.svelte'
  import Overview from './lib/pages/Overview.svelte'
  import Storage from './lib/pages/Storage.svelte'
  import Shares from './lib/pages/Shares.svelte'
  import Users from './lib/pages/Users.svelte'
  import Activity from './lib/pages/Activity.svelte'
  import Monitoring from './lib/pages/Monitoring.svelte'
  import Protection from './lib/pages/Protection.svelte'
  import Services from './lib/pages/Services.svelte'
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
    dark = d.dataset.theme === 'dark'
    localStorage.setItem('hz-theme', d.dataset.theme)
  }
  const nav = [
    { path: '/', label: 'Overview' },
    { path: '/storage', label: 'Storage' },
    { path: '/shares', label: 'Shares' },
    { path: '/users', label: 'Users' },
    { path: '/protection', label: 'Data protection' },
    { path: '/services', label: 'Services' },
    { path: '/monitoring', label: 'Monitoring' },
    { path: '/activity', label: 'Activity' },
    { path: '/settings', label: 'Settings' },
  ]
  let menu = $state(false)
  let dark = $state(document.documentElement.dataset.theme === 'dark')
  const section = $derived('/' + (route.path.split('/')[1] || ''))
</script>

{#if !checked}
  <div class="loading"><Logo size={40} /></div>
{:else if !user}
  <Login onsignedin={whoami} />
{:else}
  <header class="topbar">
    <div class="inner">
      <a class="brand" href="#/" aria-label="Haznedar"><Logo size={26} /><span>Haznedar</span></a>
      <nav aria-label={t('Main')}>
        {#each nav as n}
          <a href={'#' + n.path} class:active={section === n.path} aria-current={section === n.path ? 'page' : undefined}>{t(n.label)}</a>
        {/each}
      </nav>
      <span class="spacer"></span>
      <div class="host" title={system?.host?.os?.pretty}><span class="dot" aria-hidden="true"></span>{system?.hostname}</div>
      <button class="icon" onclick={theme} aria-label={t('Light or dark')} title={t('Light or dark')}>
        {#if dark}
          <svg viewBox="0 0 20 20" width="16" height="16" aria-hidden="true"><circle cx="10" cy="10" r="3.6" fill="currentColor"/><g stroke="currentColor" stroke-width="1.6" stroke-linecap="square"><path d="M10 1.8v2.2M10 16v2.2M1.8 10h2.2M16 10h2.2M4.2 4.2l1.6 1.6M14.2 14.2l1.6 1.6M4.2 15.8l1.6-1.6M14.2 5.8l1.6-1.6"/></g></svg>
        {:else}
          <svg viewBox="0 0 20 20" width="16" height="16" aria-hidden="true"><path d="M15.5 12.6A6.5 6.5 0 0 1 7.4 4.5a6.5 6.5 0 1 0 8.1 8.1z" fill="currentColor"/></svg>
        {/if}
      </button>
      <div class="user">
        <button class="who" onclick={() => (menu = !menu)} aria-expanded={menu} aria-haspopup="menu">
          <span class="avatar" aria-hidden="true">{(user || '?').slice(0, 1).toUpperCase()}</span><span class="name">{user}</span>
        </button>
        {#if menu}
          <div class="menu" role="menu">
            <div class="menu-head"><strong>{user}</strong><span>{system?.host?.os?.pretty}</span></div>
            <label class="menu-row">{t('Language')}
              <select value={lang.id} onchange={(e) => setLang((e.target as HTMLSelectElement).value)}>
                {#each languages as l}<option value={l.id}>{l.name}</option>{/each}
              </select></label>
            <a role="menuitem" href="#/settings" onclick={() => (menu = false)}>{t('Settings')}</a>
            <button role="menuitem" class="menu-item" onclick={logout}>{t('Sign out')}</button>
          </div>
        {/if}
      </div>
    </div>
  </header>
  {#if __DEMO__}
    <div class="demo-note" role="note">{t('Online demo: the data is made up and nothing you change is saved.')} <a href="https://github.com/onurbaydas/haznedar#install">{t('Install Haznedar')}</a></div>
  {/if}
  <main onclick={() => (menu = false)} role="presentation">
    {#if section === '/'}<Overview {system} />
    {:else if section === '/storage'}<Storage {system} />
    {:else if section === '/shares'}<Shares />
    {:else if section === '/users'}<Users />
    {:else if section === '/protection'}<Protection />
    {:else if section === '/services'}<Services />
    {:else if section === '/monitoring'}<Monitoring />
    {:else if section === '/activity'}<Activity />
    {:else if section === '/settings'}<Settings {system} />
    {:else}<p>{t('Page not found.')} <button class="link" onclick={() => go('/')}>{t('Overview')}</button></p>{/if}
  </main>
  <footer><span>Haznedar {system?.version}</span><span>{system?.host?.os?.pretty} · {system?.host?.kernel}</span></footer>
  <JobDialog />
{/if}

<style>
  .loading { display: grid; place-items: center; height: 100vh; animation: pulse 1.4s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: .45; } }
  .topbar { position: sticky; top: 0; z-index: 20; background: color-mix(in srgb, var(--smoke) 94%, transparent);
    backdrop-filter: saturate(180%) blur(18px); -webkit-backdrop-filter: saturate(180%) blur(18px); border-bottom: 1px solid var(--smoke-line); color: var(--smoke-text); }
  .inner { max-width: 1320px; margin: 0 auto; height: 52px; padding: 0 24px; display: flex; align-items: center; gap: 22px; }
  .brand { display: flex; align-items: center; gap: 10px; color: #fff; font: 600 16px/1 var(--display); letter-spacing: -.015em; text-decoration: none; }
  .brand:hover { text-decoration: none; }
  nav { display: flex; height: 100%; gap: 2px; overflow-x: auto; scrollbar-width: none; }
  nav a { position: relative; display: flex; align-items: center; padding: 0 12px; color: var(--smoke-muted); font-size: 13.5px; font-weight: 500;
    text-decoration: none; transition: color var(--fast); white-space: nowrap; }
  nav a:hover { color: #fff; text-decoration: none; }
  nav a.active { color: #fff; }
  nav a.active::after { content: ""; position: absolute; left: 12px; right: 12px; bottom: 0; height: 2px; background: var(--accent-bright); }
  .spacer { flex: 1; }
  .host { display: flex; align-items: center; gap: 8px; color: var(--smoke-muted); font-size: 12.5px; white-space: nowrap; }
  .dot { width: 7px; height: 7px; background: var(--accent-bright); box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent-bright) 25%, transparent); }
  .icon, .who { background: transparent; border: 1px solid transparent; color: var(--smoke-text); height: 32px; }
  .icon { width: 32px; padding: 0; justify-content: center; }
  .icon:hover:not(:disabled), .who:hover:not(:disabled) { background: var(--smoke-2); border-color: var(--smoke-line); }
  .user { position: relative; }
  .who { padding: 0 8px 0 4px; gap: 8px; }
  .avatar { width: 24px; height: 24px; display: grid; place-items: center; background: var(--accent); color: #fff; font-weight: 600; font-size: 12px; }
  .menu { position: absolute; right: 0; top: 40px; width: 250px; background: var(--panel); color: var(--text); border: 1px solid var(--line);
    box-shadow: var(--shadow-pop); padding: 6px 0; animation: drop .14s ease-out; }
  @keyframes drop { from { opacity: 0; transform: translateY(-4px); } }
  .menu-head { display: grid; padding: 8px 14px 10px; border-bottom: 1px solid var(--line); margin-bottom: 4px; }
  .menu-head span { color: var(--muted); font-size: 12px; }
  .menu-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin: 0; padding: 6px 14px; font-weight: 400; font-size: 13.5px; }
  .menu-row select { width: 120px; height: 28px; }
  .menu a, .menu-item { display: flex; width: 100%; padding: 0 14px; height: 34px; align-items: center; color: var(--text); background: none; border: 0; font: 400 13.5px var(--sans); text-decoration: none; }
  .menu a:hover, .menu-item:hover:not(:disabled) { background: var(--panel-2); text-decoration: none; }
  .demo-note { background: var(--info-bg); color: var(--info); text-align: center; font-size: 13px; padding: 7px 14px; border-bottom: 1px solid var(--border, transparent); }
  .demo-note a { color: inherit; font-weight: 600; margin-left: 6px; }
  main { max-width: 1320px; margin: 0 auto; padding: 28px 24px 40px; min-height: calc(100vh - 52px - 48px); }
  footer { max-width: 1320px; margin: 0 auto; padding: 14px 24px; display: flex; justify-content: space-between; gap: 12px; color: var(--faint); font-size: 12px; border-top: 1px solid var(--line); }
  @media (max-width: 860px) { .host, .name { display: none; } .inner { gap: 12px; padding: 0 14px; } main { padding: 20px 14px; } }
  @media (max-width: 560px) { .brand span { display: none; } }
</style>
