<script lang="ts">
  let { title, hint = '' }: { title: string; hint?: string } = $props();
</script>

<div class="grid place-items-center rounded-xl border border-dashed border-border bg-surface/50 p-8 text-center">
  <div>
    <div class="text-sm font-medium text-text">{title}</div>
    {#if hint}
      <div class="mt-1 max-w-md text-xs text-muted">{hint}</div>
    {/if}
  </div>
</div>
