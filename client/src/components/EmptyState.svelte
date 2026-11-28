<script lang="ts">
  import { copy } from '../lib/i18n';

  let {
    title,
    hint = '',
    onretry,
  }: { title: string; hint?: string; onretry?: () => void } = $props();
</script>

<div class="grid place-items-center rounded-xl border border-dashed border-border bg-surface/50 p-8 text-center">
  <div>
    <div class="text-sm font-medium text-text">{title}</div>
    {#if hint}
      <div class="mt-1 max-w-md text-xs text-muted">{hint}</div>
    {/if}
    {#if onretry}
      <button
        type="button"
        class="mt-3 rounded-lg border border-border bg-surface px-3 py-1.5 text-xs font-medium text-text transition hover:bg-surface-2"
        onclick={onretry}
      >
        {copy.common.retry}
      </button>
    {/if}
  </div>
</div>
