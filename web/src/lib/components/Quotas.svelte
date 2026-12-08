<script lang="ts">
  // Per-user and per-group space limits on shares (ZFS) and pools (ext4, XFS).
  import { api, list, bytes, errorText } from '../api'
  import { t } from '../i18n.svelte'
  import { follow } from '../jobs.svelte'
  import Dialog from './Dialog.svelte'
  let { onclose }: { onclose: () => void } = $props()

  let targets = $state<any[]>([]), error = $state(''), people = $state<{ users: any[]; groups: any[] }>({ users: [], groups: [] })
  let sel = $state(''), kind = $state('user'), who = $state(''), gb = $state<number | string>(10)
  async function load() {
    try {
      const [q, u] = await Promise.all([api('GET', '/quotas'), api('GET', '/users')])
      targets = list(q); people = { users: list(u.users), groups: list(u.groups) }
      if (!sel && targets.length) sel = targets[0].id
      error = ''
    } catch (e) { error = errorText(e) }
  }
  load()
  const cur = $derived(targets.find(x => x.id === sel))
  async function set(k: string, n: string, limit: number) {
    error = ''
    try { targets = list(await api('PUT', '/quotas', { target: sel, kind: k, name: n, limit })) } catch (e) { error = errorText(e) }
  }
  async function enable() {
    try { await follow(api('POST', `/pools/${sel.replace(/^pool:/, '')}/quotas`), load) } catch (e) { error = errorText(e) }
  }
</script>

<Dialog title={t('Quotas')} {onclose} wide>
  <p class="muted">{t('Limit how much space a user or a group may fill. On ZFS each share has its own limits; on ext4 and XFS the limits count for the whole pool.')}</p>
  {#if error}<div class="notice bad">{error}</div>{/if}
  <label>{t('Where')}<select bind:value={sel}>{#each targets as x}<option value={x.id}>{x.label}</option>{/each}</select></label>
  {#if cur}
    {#if !cur.available}<div class="notice info">{cur.reason}</div>
    {:else if !cur.enabled}
      <div class="notice info">{t('Quotas are off on this pool. Turning them on unmounts the pool for a moment: shares on it are unreachable for that time.')}</div>
      <button class="primary" onclick={enable}>{t('Turn quotas on')}</button>
    {:else}
      <table><thead><tr><th>{t('Who')}</th><th>{t('Used')}</th><th>{t('Limit')}</th><th></th></tr></thead><tbody>
        {#each list<any>(cur.quotas) as q}
          <tr><td>{q.kind === 'group' ? '@' : ''}{q.name}</td><td>{bytes(q.used)}</td><td>{q.limit ? bytes(q.limit) : t('none')}</td>
            <td class="actions">{#if q.limit}<button class="link" onclick={() => set(q.kind, q.name, 0)}>{t('Remove limit')}</button>{/if}</td></tr>
        {:else}<tr><td class="muted">{t('No one has written here yet.')}</td></tr>{/each}
      </tbody></table>
      <div class="row">
        <select bind:value={kind}><option value="user">{t('User')}</option><option value="group">{t('Group')}</option></select>
        <select bind:value={who}><option value="">—</option>{#each kind === 'user' ? people.users : people.groups as p}<option value={p.name}>{p.name}</option>{/each}</select>
        <input type="number" min="0.1" step="0.1" bind:value={gb} style="width:90px" /> GB
        <button class="primary" disabled={!who} onclick={() => set(kind, who, Math.round(Number(gb) * 1e9))}>{t('Set limit')}</button>
      </div>
    {/if}
  {/if}
</Dialog>

<style> .actions { text-align: right; } </style>
