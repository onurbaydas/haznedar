<script lang="ts">
  import { t } from '../i18n.svelte'
  let { status }: { status: string } = $props()
  const cls: Record<string, string> = { online: 'b-ok', good: 'b-ok', free: 'b-ok', done: 'b-ok', degraded: 'b-warn', warning: 'b-warn', rebuilding: 'b-info',
    running: 'b-info', locked: 'b-info', data: 'b-warn', faulted: 'b-bad', failing: 'b-bad', unavailable: 'b-bad', failed: 'b-bad',
    'in-use': 'b-muted', member: 'b-muted', unknown: 'b-muted' }
  const words: Record<string, string> = { online: 'Online', good: 'Healthy', free: 'Free', done: 'Done', degraded: 'Degraded', warning: 'Warning',
    rebuilding: 'Rebuilding', running: 'Running', locked: 'Locked', data: 'Has data', faulted: 'Faulted', failing: 'Failing',
    unavailable: 'Unavailable', failed: 'Failed', 'in-use': 'In use', member: 'In a pool', unknown: 'Unknown' }
</script>

<span class="badge {cls[status] || 'b-muted'}">{t(words[status] || status)}</span>
