<script lang="ts">
  import { copy } from '../lib/i18n';

  let {
    message,
    tone = 'warning',
    onretry = null,
  }: { message: string; tone?: 'warning' | 'danger'; onretry?: (() => void) | null } = $props();

  const toneClass = $derived(
    tone === 'danger' ? 'border-danger/40 bg-danger/10 text-danger' : 'border-warning/40 bg-warning/10 text-warning',
  );
  const buttonClass = $derived(
    tone === 'danger'
      ? 'border-danger/40 text-danger hover:bg-danger/10'
      : 'border-warning/40 text-warning hover:bg-warning/10',
  );
</script>

<div
  class={`flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs ${toneClass}`}
  role="alert"
>
  <span class="min-w-0">{message}</span>
  {#if onretry}
    <button
      type="button"
      class={`shrink-0 rounded-md border bg-surface px-2.5 py-1 text-[11px] font-medium transition ${buttonClass}`}
      onclick={onretry}
    >
      {copy.common.retry}
    </button>
  {/if}
</div>
