<script lang="ts">
  import { api, list, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from '../components/Dialog.svelte'

  let users = $state<any[]>([]), groups = $state<any[]>([]), error = $state(''), showSystem = $state(false)
  let dialog = $state<null | { kind: string; target?: any }>(null)
  let f = $state<any>({})
  let problem = $state('')

  async function load() {
    try { const r = await api('GET', '/users'); users = list(r.users); groups = list(r.groups); error = '' } catch (e) { error = errorText(e) }
  }
  load()

  const shownUsers = $derived(users.filter(u => showSystem || !u.system))
  const shownGroups = $derived(groups.filter(g => showSystem || g.managed || g.gid >= 1000 || ['users', 'staff'].includes(g.name)))
  const pickGroups = $derived(groups.filter(g => g.managed || g.gid >= 1000 || ['users', 'staff'].includes(g.name)))
  const humans = $derived(users.filter(u => !u.system))

  function open(kind: string, target?: any) {
    problem = ''
    dialog = { kind, target }
    f = { name: '', fullName: '', password: '', password2: '', groups: target?.groups ? [...target.groups] : [], members: target?.members ? [...target.members] : [], confirm: '' }
  }
  async function run(p: Promise<any>) {
    try { const d = dialog; dialog = null; await follow(p, load); void d } catch (e) { error = errorText(e) }
  }
  function submit() {
    const d = dialog!
    if ((d.kind === 'new' || d.kind === 'password') && f.password !== f.password2) { problem = t('The two passwords are different.'); return }
    if ((d.kind === 'new' || d.kind === 'password') && f.password.length < 8) { problem = t('Use at least 8 characters.'); return }
    switch (d.kind) {
      case 'new': return run(api('POST', '/users', { name: f.name, fullName: f.fullName, password: f.password, groups: f.groups }))
      case 'password': return run(api('PUT', `/users/${d.target.name}/password`, { password: f.password }))
      case 'groups': return run(api('PUT', `/users/${d.target.name}/groups`, { groups: f.groups }))
      case 'delete': return run(api('DELETE', `/users/${d.target.name}`))
      case 'newgroup': return run(api('POST', '/groups', { name: f.name, members: f.members }))
      case 'members': return run(api('PUT', `/groups/${d.target.name}/members`, { members: f.members }))
      case 'delgroup': return run(api('DELETE', `/groups/${d.target.name}`))
    }
  }
  function toggle(arr: string[], v: string) { const i = arr.indexOf(v); if (i >= 0) arr.splice(i, 1); else arr.push(v) }
  const titles: Record<string, string> = { new: 'New user', password: 'Change password of {name}', groups: 'Groups of {name}', delete: 'Delete user {name}',
    newgroup: 'New group', members: 'Members of {name}', delgroup: 'Delete group {name}' }
</script>

<div class="page">
  <div class="page-head"><h1>{t('Users')}</h1><span class="spacer"></span>
    <label class="check"><input type="checkbox" bind:checked={showSystem} /> {t('Show system accounts')}</label>
    <button onclick={() => open('newgroup')}>{t('New group')}</button>
    <button class="primary" onclick={() => open('new')}>{t('New user')}</button></div>
  {#if error}<div class="notice bad">{error}</div>{/if}
  <p class="muted">{t('These are the accounts of this server. People use them to sign in to shares; they cannot log in to the server itself.')}</p>

  <section class="panel">
    <h2>{t('People')}</h2>
    <table>
      <thead><tr><th>{t('Name')}</th><th>{t('Groups')}</th><th>{t('SMB')}</th><th></th></tr></thead>
      <tbody>
        {#each shownUsers as u}
          <tr>
            <td><strong>{u.name}</strong>{#if u.fullName} <span class="muted">{u.fullName}</span>{/if}
              {#if u.system}<span class="badge b-muted">{t('system')}</span>{:else if !u.managed}<span class="badge b-muted">{t('existing account')}</span>{/if}</td>
            <td>{(u.groups || []).join(', ')}</td>
            <td>{#if u.smb}<span class="badge b-ok">{t('ready')}</span>{:else}<span class="badge b-muted">{t('no password')}</span>{/if}</td>
            <td class="actions">{#if !u.system}
              <button onclick={() => open('password', u)}>{u.smb ? t('Password') : t('Set password')}</button>
              <button onclick={() => open('groups', u)}>{t('Groups')}</button>
              {#if u.managed}<button class="danger" onclick={() => open('delete', u)}>{t('Delete')}</button>{/if}
            {/if}</td>
          </tr>
        {:else}<tr><td colspan="4" class="muted">{t('No users yet.')}</td></tr>{/each}
      </tbody>
    </table>
  </section>

  <section class="panel">
    <h2>{t('Groups')}</h2>
    <table>
      <thead><tr><th>{t('Name')}</th><th>{t('Members')}</th><th></th></tr></thead>
      <tbody>
        {#each shownGroups as g}
          <tr><td><strong>{g.name}</strong></td><td>{(g.members || []).join(', ')}</td>
            <td class="actions"><button onclick={() => open('members', g)}>{t('Members')}</button>
              {#if g.managed}<button class="danger" onclick={() => open('delgroup', g)}>{t('Delete')}</button>{/if}</td></tr>
        {:else}<tr><td colspan="3" class="muted">{t('No groups yet. Groups make it easy to give many people the same access.')}</td></tr>{/each}
      </tbody>
    </table>
  </section>
</div>

{#if dialog}
  <Dialog title={t(titles[dialog.kind], { name: dialog.target?.name || '' })} onclose={() => (dialog = null)}>
    <form onsubmit={(e) => { e.preventDefault(); submit() }}>
      {#if dialog.kind === 'new' || dialog.kind === 'newgroup'}
        <label>{t('Name')} <span class="muted">({t('lower-case letters and digits')})</span><input bind:value={f.name} required autocomplete="off" /></label>
      {/if}
      {#if dialog.kind === 'new'}<label>{t('Full name')} <span class="muted">({t('optional')})</span><input bind:value={f.fullName} /></label>{/if}
      {#if dialog.kind === 'new' || dialog.kind === 'password'}
        <label>{t('Password')}<input type="password" autocomplete="new-password" bind:value={f.password} required /></label>
        <label>{t('Password again')}<input type="password" autocomplete="new-password" bind:value={f.password2} required /></label>
      {/if}
      {#if dialog.kind === 'new' || dialog.kind === 'groups'}
        <h3>{t('Groups')}</h3>
        {#each pickGroups as g}<label class="check"><input type="checkbox" checked={f.groups.includes(g.name)} onchange={() => toggle(f.groups, g.name)} /> {g.name}</label>
        {:else}<p class="muted">{t('No groups yet.')}</p>{/each}
      {/if}
      {#if dialog.kind === 'newgroup' || dialog.kind === 'members'}
        <h3>{t('Members')}</h3>
        {#each humans as u}<label class="check"><input type="checkbox" checked={f.members.includes(u.name)} onchange={() => toggle(f.members, u.name)} /> {u.name}</label>{/each}
      {/if}
      {#if dialog.kind === 'delete'}<p>{t('The account is deleted. Files it owns stay where they are.')}</p>{/if}
      {#if dialog.kind === 'delgroup'}<p>{t('The group is deleted; its members keep their accounts.')}</p>{/if}
      {#if problem}<div class="notice bad">{problem}</div>{/if}
      <div class="row end"><button type="button" onclick={() => (dialog = null)}>{t('Cancel')}</button>
        <button class={dialog.kind.startsWith('del') ? 'danger solid' : 'primary'}>{dialog.kind.startsWith('del') ? t('Delete') : t('Save')}</button></div>
    </form>
  </Dialog>
{/if}

<style>
  .actions { white-space: nowrap; text-align: right; } .actions button { margin-left: 4px; }
  .page-head .check { margin: 0; } h3 { margin: 14px 0 4px; } .end { justify-content: flex-end; margin-top: 14px; }
</style>
