<script lang="ts">
  // The Haznedar mark: two pillars and three stacked slabs — an H, and the shelves of a treasury
  // (haznedar: keeper of the treasury). Square, like the rest of the interface.
  let { size = 28, mono = false }: { size?: number; mono?: boolean } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 64 64" role="img" aria-label="Haznedar" class:mono>
  <rect width="64" height="64" class="bg" />
  <rect x="13" y="12" width="9" height="40" class="g" />
  <rect x="42" y="12" width="9" height="40" class="g" />
  <rect x="25" y="17" width="14" height="6" class="g dim" />
  <rect x="25" y="29" width="14" height="6" class="g" />
  <rect x="25" y="41" width="14" height="6" class="g dim" />
</svg>

<style>
  svg { display: block; flex: none; }
  .bg { fill: var(--logo-bg, #22272a); }
  .g { fill: var(--logo-fg, #34c17f); }
  .dim { opacity: .42; }
  .mono .bg { fill: transparent; }
</style>
