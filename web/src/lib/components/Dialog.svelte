<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '../i18n.svelte'
  let { title, onclose, children, wide = false }: { title: string; onclose: () => void; children: Snippet; wide?: boolean } = $props()
  let el: HTMLDialogElement
  $effect(() => { el.showModal(); return () => el.close() })
</script>

<dialog bind:this={el} class:wide onclose={onclose} aria-label={title}>
  <header><h2>{title}</h2><button class="link" onclick={onclose} aria-label={t('Close')}>✕</button></header>
  <div class="body">{@render children()}</div>
</dialog>

<style>
  dialog { border: 1px solid var(--line); padding: 0; width: min(580px, 94vw); background: var(--panel); color: var(--text); box-shadow: var(--shadow-pop); }
  dialog[open] { animation: rise .18s cubic-bezier(.2, .8, .2, 1); }
  @keyframes rise { from { opacity: 0; transform: translateY(8px) scale(.99); } }
  dialog.wide { width: min(900px, 96vw); }
  dialog::backdrop { background: rgba(18, 21, 23, .45); backdrop-filter: blur(3px); }
  header { display: flex; justify-content: space-between; align-items: center; padding: 16px 22px; border-bottom: 1px solid var(--line); }
  header h2 { margin: 0; font-size: 17px; }
  header button { width: 30px; height: 30px; justify-content: center; color: var(--muted); font-size: 15px; }
  .body { padding: 18px 22px 22px; max-height: 80vh; overflow: auto; }
</style>
