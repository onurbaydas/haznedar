<script lang="ts">
  import type { Snippet } from 'svelte'
  let { title, onclose, children, wide = false }: { title: string; onclose: () => void; children: Snippet; wide?: boolean } = $props()
  let el: HTMLDialogElement
  $effect(() => { el.showModal(); return () => el.close() })
</script>

<dialog bind:this={el} class:wide onclose={onclose} aria-label={title}>
  <header><h2>{title}</h2><button class="link" onclick={onclose} aria-label="Close">✕</button></header>
  <div class="body">{@render children()}</div>
</dialog>

<style>
  dialog { border: 1px solid var(--line); border-radius: var(--radius); padding: 0; width: min(560px, 94vw); background: var(--panel); color: var(--text); box-shadow: 0 10px 40px rgba(0,0,0,.25); }
  dialog.wide { width: min(860px, 96vw); }
  dialog::backdrop { background: rgba(0,0,0,.4); }
  header { display: flex; justify-content: space-between; align-items: center; padding: 14px 18px; border-bottom: 1px solid var(--line); }
  header h2 { margin: 0; }
  .body { padding: 16px 18px; max-height: 78vh; overflow: auto; }
</style>
